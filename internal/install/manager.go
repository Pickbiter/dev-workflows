package install

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

const (
	baseDir      = ".dev-workflows"
	statePath    = baseDir + "/state.json"
	pendingPath  = baseDir + "/pending.json"
	previousPath = baseDir + "/previous.json"
)

// The first hash per platform is the original release ZIP executable.
// The two others are clean Go 1.25.4 -trimpath -buildvcs=false builds
// with CGO_ENABLED=0 and 1. Never restore a binary on local metadata alone.
//
//go:embed managers013.json
var managerPins013 []byte

//go:embed managers014.json
var managerPins014 []byte

//go:embed managers015.json
var managerPins015 []byte

//go:embed managers016.json
var managerPins016 []byte

//go:embed managers017.json
var managerPins017 []byte

func previousManager(hash string) bool {
	return pinnedManager("0.1.3", hash) || pinnedManager("0.1.4", hash) || pinnedManager("0.1.5", hash) || pinnedManager("0.1.6", hash) || pinnedManager("0.1.7", hash)
}

func pinnedManager(version, hash string) bool {
	data := map[string][]byte{"0.1.3": managerPins013, "0.1.4": managerPins014, "0.1.5": managerPins015, "0.1.6": managerPins016, "0.1.7": managerPins017}[version]
	var pins map[string][]string
	return json.Unmarshal(data, &pins) == nil && slices.Contains(pins[runtime.GOOS+"-"+runtime.GOARCH], hash)
}

type CommandEntry struct {
	Mode   string `json:"mode"`
	Path   string `json:"path,omitempty"`
	Action string `json:"action,omitempty"`
}

type Manager struct {
	// Conflict is a reason, never a copy of the user's PATH or profile.
	Conflict    string             `json:"commandConflict,omitempty"`
	EntryState  string             `json:"entryState,omitempty"`
	Entries     []CommandEntry     `json:"entries,omitempty"`
	Notices     []string           `json:"notices,omitempty"`
	Path        string             `json:"path"`
	Status      string             `json:"status"`
	Version     string             `json:"version,omitempty"`
	OnPath      bool               `json:"onPath"`
	Shadowed    bool               `json:"shadowed,omitempty"`
	Entry       string             `json:"entry,omitempty"`
	Mode        string             `json:"commandMode,omitempty"`
	Hint        string             `json:"hint,omitempty"`
	Activation  string             `json:"activation,omitempty"`
	EntryAction string             `json:"entryAction,omitempty"`
	Resolved    string             `json:"resolved,omitempty"`
	Candidates  []CommandCandidate `json:"candidates,omitempty"`
}

// The index records only what we own. In particular it never stores the
// contents of existing settings, shell profiles or other instructions.
type state struct {
	Version  string            `json:"version"`
	Manager  string            `json:"managerSHA256"`
	Guidance map[Tool]string   `json:"guidance"`
	Packs    map[Tool][]string `json:"packs"`
	Dirs     []string          `json:"createdDirectories,omitempty"`
	// Keep omitempty at the end to round-trip the signed-off 0.1.3 format.
	CommandMode   string     `json:"commandMode,omitempty"`
	CursorVersion string     `json:"cursorVersion,omitempty"`
	Session       bool       `json:"session,omitempty"`
	Profiles      Profiles   `json:"profiles,omitempty"`
	UserPath      *pathProof `json:"userPath,omitempty"`
	ExtraModes    []string   `json:"additionalCommandModes,omitempty"`
	// An old "off" installation had a manager at the public path even
	// without activation. Keep its verified path until an explicit reset.
	Compat      bool   `json:"legacyManagerEntry,omitempty"`
	HookVersion string `json:"hookVersion,omitempty"`
}

type envelope struct {
	SHA256 string          `json:"sha256"`
	Data   json.RawMessage `json:"data"`
}

// The checksum detects accidental damage. It does not grant write access.
// All managed paths and release digests are verified separately.
func encode(v any) []byte {
	body, _ := json.Marshal(v)
	out, _ := json.Marshal(envelope{digest(body), body})
	return append(out, '\n')
}

func decode(raw []byte, v any) error {
	var e envelope
	if json.Unmarshal(raw, &e) != nil || digest(e.Data) != e.SHA256 || json.Unmarshal(e.Data, v) != nil || !bytes.Equal(raw, encode(v)) {
		return fmt.Errorf("校验失败或格式未知")
	}
	return nil
}

func validStateVersion(c skills.Catalog, version string) bool {
	return version == c.Version || c.Version == "0.1.8" && slices.Contains([]string{"0.1.3", "0.1.4", "0.1.5", "0.1.6", "0.1.7"}, version)
}

func readState(c skills.Catalog, raw []byte) (state, error) {
	s := state{Version: c.Version, Guidance: map[Tool]string{}, Packs: map[Tool][]string{}}
	if raw == nil {
		return s, nil
	}
	if err := decode(raw, &s); err != nil {
		return s, err
	}
	if d, err := hex.DecodeString(s.Manager); !validStateVersion(c, s.Version) || s.Guidance == nil || s.Packs == nil || err != nil || len(d) != 32 {
		return s, fmt.Errorf("管理器登记版本或校验值不受支持")
	}
	if s.CommandMode != "" && (s.Version == "0.1.3" || !validStoredMode(s.Version, s.CommandMode)) {
		return s, fmt.Errorf("未知的管理命令入口")
	}
	for i, extra := range s.ExtraModes {
		if s.Version < "0.1.7" || s.CommandMode == "" || s.CommandMode == "off" || extra == "off" || extra == s.CommandMode ||
			!validStoredMode(s.Version, extra) || slices.Contains(s.ExtraModes[:i], extra) {
			return s, fmt.Errorf("附加命令入口登记异常")
		}
	}
	if s.Compat && (s.Version != "0.1.8" || s.CommandMode != "off") {
		return s, fmt.Errorf("旧版兼容入口登记异常")
	}
	if s.HookVersion != "" && (s.Guidance[adapters.Codex] != "session-start" || !validStateVersion(c, s.HookVersion) || s.HookVersion >= s.Version || !slices.Contains(s.modes(), "local-bin")) {
		return s, fmt.Errorf("旧版 Codex 钩子入口登记异常")
	}
	if slices.Contains(s.modes(), "user-path") != (s.UserPath != nil) || s.UserPath != nil && !s.UserPath.valid() {
		return s, fmt.Errorf("未知的用户 PATH 登记")
	}
	if s.Session != (s.Version >= "0.1.5" && s.CommandMode != "off") {
		return s, fmt.Errorf("未知的终端启用文件")
	}
	if s.CursorVersion != "" && (s.Guidance[adapters.Cursor] != "local-plugin" || !validStateVersion(c, s.CursorVersion) || s.CursorVersion >= s.Version) {
		return s, fmt.Errorf("未知的 Cursor 插件版本")
	}
	for t, mode := range s.Guidance {
		if !validMethod(t, mode) || len(s.Packs[t]) == 0 {
			return s, fmt.Errorf("未知的协作约定登记 %s", t)
		}
	}
	for t, packs := range s.Packs {
		if !slices.Contains(adapters.Tools, t) || len(packs) == 0 {
			return s, fmt.Errorf("错误的工具登记 %s", t)
		}
		for i, pack := range packs {
			if !slices.Contains(c.Packs(), pack) || slices.Contains(packs[:i], pack) {
				return s, fmt.Errorf("错误的能力包登记 %s", pack)
			}
		}
	}
	if err := s.Profiles.valid(); err != nil {
		return s, err
	}
	for t := range s.Profiles {
		if s.Version < "0.1.5" || len(s.Packs[t]) == 0 {
			return s, fmt.Errorf("配置目录缺少对应的安装登记")
		}
	}
	if err := validateDirs(c, s.Dirs, s.Profiles); err != nil {
		return s, err
	}
	return s, nil
}

// The private executable is never installed into a general-purpose PATH
// directory. Older releases used the public path as the actual manager.
func managerPath() string { return commandName(baseDir + "/manager") }

func commandName(dir string) string {
	name := dir + "/dev-workflows"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

func oldManagerPath() string { return commandName(".local/bin") }

func managerPathFor(version string) string {
	if version != "" && version < "0.1.8" {
		return oldManagerPath()
	}
	return managerPath()
}

// An explicitly installed manager with no selected clients is healthy.
// Do not infer missing skills from other applications on that computer.
func HasState(root *os.Root) bool {
	fi, err := inspect(root, statePath)
	return fi != nil || err != nil
}

func managerInfo(home *os.Root, version string) *Manager {
	name := filepath.Join(home.Name(), managerPathFor(version))
	m := &Manager{Path: managerPathFor(version), Status: "absent"}
	m.OnPath = onPath(filepath.Dir(name))
	if found, err := LookCommand(); err == nil || errors.Is(err, exec.ErrDot) {
		a, ae := os.Stat(found)
		b, be := os.Stat(name)
		if err == nil && SameCommandPath(found, name) && ae == nil && be == nil && os.SameFile(a, b) {
			m.OnPath = true
			m.Resolved = m.Path
		} else {
			m.Shadowed = true
		}
	}
	return m
}

func executable() ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(exe)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > 64<<20 {
		return nil, fmt.Errorf("当前程序无法作为管理器安装")
	}
	return os.ReadFile(exe)
}

func (p *Plan) manager(s *state, want bool) error {
	root := p.batch.root
	m := managerInfo(root, s.Version)
	p.Manager = m
	p.batch.oldManager = s.Manager
	cmd := p.batch.command
	if s.Manager == "" {
		fi, err := inspect(root, m.Path)
		if err != nil || fi != nil {
			m.Status = "unmanaged"
			if !want && cmd != "doctor" {
				return nil
			}
			if err != nil {
				return err
			}
			return fmt.Errorf("%s 已存在且未经登记，保留原文件", m.Path)
		}
		if !want || cmd == "doctor" {
			return nil
		}
		if err := checkParents(root, m.Path, true); err != nil {
			return err
		}
		if m.OnPath && m.Shadowed {
			return fmt.Errorf("管理器私有目录已在 PATH 且存在同名命令，请先核对路径")
		}
		data, err := executable()
		if err != nil {
			return err
		}
		m.Status = "create"
		m.Version = s.Version
		s.Manager = digest(data)
		return p.stage(m.Path, nil, &image{data, 0700})
	}
	m.Version = s.Version
	m.Status = "conflict"
	prev, err := readImage(root, m.Path)
	if err != nil {
		return err
	}
	if hashOf(prev) != s.Manager || !sameMode(prev.Mode, 0700) {
		return fmt.Errorf("%s 缺失、被改动或不可执行，保留原状", m.Path)
	}
	if s.Version != p.catalog.Version && (cmd == "update" || cmd == "uninstall" && !want) && !pinnedManager(s.Version, s.Manager) {
		return fmt.Errorf("无法核对旧管理器的构建来源，保留原文件。请使用原版管理器核对或卸载后重新安装")
	}
	if s.Version != p.catalog.Version && cmd == "update" {
		data, err := executable()
		if err != nil {
			return err
		}
		// Keep the old bytes for the *same* transaction that converts the
		// registered public manager into a forwarder, or explicitly retires it.
		if err := checkParents(root, managerPath(), true); err != nil {
			return err
		}
		if st, err := inspect(root, managerPath()); err != nil || st != nil {
			return fmt.Errorf("私有管理器路径 ~/%s 已被占用或无法核实，保留原状", managerPath())
		}
		p.batch.migrating = prev
		m.Status, m.Path = "update", managerPath()
		m.Version = p.catalog.Version
		s.Manager = digest(data)
		return p.stage(m.Path, nil, &image{data, 0700})
	}
	if !want && cmd == "uninstall" {
		if runtime.GOOS == "windows" {
			exe, _ := os.Executable()
			if strings.EqualFold(filepath.Clean(exe), filepath.Join(root.Name(), m.Path)) {
				return fmt.Errorf("请从解压目录运行卸载，以便移除正在使用的管理器")
			}
		}
		m.Status = "remove"
		return p.stage(m.Path, prev, nil)
	}
	m.Status = "installed"
	return p.batch.guard(m.Path, s.Manager)
}
