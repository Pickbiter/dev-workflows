package install

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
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

type Manager struct {
	Path     string `json:"path"`
	Status   string `json:"status"`
	Version  string `json:"version,omitempty"`
	OnPath   bool   `json:"onPath"`
	Shadowed bool   `json:"shadowed,omitempty"`
}

// The index records only what we own. In particular it never stores the
// contents of existing settings, shell profiles or other instructions.
type state struct {
	Version  string            `json:"version"`
	Manager  string            `json:"managerSHA256"`
	Guidance map[Tool]string   `json:"guidance"`
	Packs    map[Tool][]string `json:"packs"`
	Dirs     []string          `json:"createdDirectories,omitempty"`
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

func readState(c skills.Catalog, raw []byte) (state, error) {
	s := state{Version: c.Version, Guidance: map[Tool]string{}, Packs: map[Tool][]string{}}
	if raw == nil {
		return s, nil
	}
	if err := decode(raw, &s); err != nil {
		return s, err
	}
	if d, err := hex.DecodeString(s.Manager); s.Version != c.Version || s.Guidance == nil || s.Packs == nil || err != nil || len(d) != 32 {
		return s, fmt.Errorf("管理器登记版本或校验值不受支持")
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
	if err := validateDirs(c, s.Dirs); err != nil {
		return s, err
	}
	return s, nil
}

func managerPath() string {
	if runtime.GOOS == "windows" {
		return ".local/bin/dev-workflows.exe"
	}
	return ".local/bin/dev-workflows"
}

// An explicitly installed manager with no selected clients is healthy.
// Do not infer missing skills from other applications on that computer.
func HasState(root *os.Root) bool {
	fi, err := inspect(root, statePath)
	return fi != nil || err != nil
}

func managerInfo(home *os.Root) *Manager {
	name := filepath.Join(home.Name(), managerPath())
	m := &Manager{Path: managerPath(), Status: "absent"}
	for _, v := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(v) && filepath.Clean(v) == filepath.Dir(name) {
			m.OnPath = true
		}
	}
	if found, err := exec.LookPath("dev-workflows"); err == nil && filepath.Clean(found) != name {
		a, ae := os.Stat(found)
		b, be := os.Stat(name)
		if ae == nil && be == nil && os.SameFile(a, b) {
			m.OnPath = true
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
	m := managerInfo(root)
	p.Manager = m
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
