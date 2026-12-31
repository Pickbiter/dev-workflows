package install

import (
	_ "embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"dev-workflows/skills"
)

//go:embed activate.sh
var unixSession []byte

//go:embed activate.ps1
var windowsSession []byte

func activation() file {
	if runtime.GOOS == "windows" {
		return file{baseDir + "/shell/activate.ps1", windowsSession}
	}
	return file{baseDir + "/shell/activate.sh", unixSession}
}

func (m *Manager) SourceCommand() string {
	if m.Activation == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		return `. "$HOME\.dev-workflows\shell\activate.ps1"`
	}
	return `source "$HOME/.dev-workflows/shell/activate.sh"`
}
func sessionBin() file { return launcher(baseDir + "/bin") }

func isNativeEntry(name string) bool {
	if runtime.GOOS != "windows" || !strings.HasSuffix(name, ".exe") {
		return false
	}
	if name == sessionBin().name {
		return true
	}
	for mode, f := range commandFiles() {
		if binMode(mode) && f.name == name {
			return true
		}
	}
	return false
}

func trustedLauncher(hash string) bool {
	exe, err := executable()
	return err == nil && digest(exe) == hash
}

// Keep path separators and expansions out of a single PATH element.
func safeEnvironmentPath(home string) error {
	if strings.ContainsRune(home, os.PathListSeparator) || strings.IndexFunc(home, unicode.IsControl) >= 0 || runtime.GOOS == "windows" && strings.Contains(home, "%") {
		return fmt.Errorf("主目录不能安全加入 PATH，请使用完整路径或 c off")
	}
	return nil
}

// PATH must not expose other programs from an existing metadata directory.
func checkSessionDir(root *os.Root) error {
	for _, dir := range []string{baseDir, baseDir + "/bin"} {
		st, err := inspect(root, dir)
		if err != nil {
			return err
		}
		if st == nil {
			return nil
		}
		if !st.IsDir() || !privateDir(st) || !ownedDirectory(root, dir) {
			return fmt.Errorf("~/%s 权限或归属异常，未启用 PATH", dir)
		}
	}
	files, err := fs.ReadDir(root.FS(), baseDir+"/bin")
	if err != nil {
		return err
	}
	for _, item := range files {
		if item.Name() != filepath.Base(sessionBin().name) {
			return fmt.Errorf("专用命令目录含有其他内容，保留原状。可选 c off")
		}
	}
	return nil
}

// Registration, not the presence of an old file, determines ownership.
// Reconstruct both generations when upgrading or rolling a change back.
func (p *Plan) session(s *state, keep bool) error {
	m, b := p.Manager, p.batch
	if m == nil || m.Status == "absent" || m.Status == "conflict" || m.Status == "unmanaged" {
		return nil
	}
	want := s.Session
	switch b.command {
	case "install", "update":
		want = keep && s.CommandMode != "off"
	case "uninstall":
		want = want && keep
	}
	oldVersion := s.Version
	newVersion := oldVersion
	if b.command == "update" {
		newVersion = p.catalog.Version
	}
	before, after := activation(), activation()
	if oldVersion == "0.1.5" {
		before = oldActivation()
	}
	if newVersion == "0.1.5" {
		after = oldActivation()
	}
	if want {
		m.Activation = after.name
	}
	if s.Session || want {
		var im, next *image
		if s.Session {
			var err error
			im, err = verifyEntry(b.root, before, 0600, b.oldManager)
			if err != nil {
				return err
			}
		}
		if want {
			next = &image{after.data, 0600}
		}
		if im == nil {
			if err := p.change(after.name, nil, after.data); err != nil {
				return err
			}
		} else if err := p.stage(after.name, im, next); err != nil {
			return err
		}
	}
	haveBin, needBin := s.Session && oldVersion >= "0.1.6", want && newVersion >= "0.1.6"
	if haveBin || needBin {
		f := sessionBin()
		if needBin {
			if err := checkSessionDir(b.root); err != nil {
				return err
			}
		}
		var old, next *image
		var err error
		if haveBin {
			old, err = verifyEntry(b.root, f, 0700, b.oldManager)
			if err != nil {
				return err
			}
		} else {
			if st, err := inspect(b.root, f.name); err != nil || st != nil {
				return fmt.Errorf("~/%s 已存在或无法核对，保留原状", f.name)
			}
		}
		if needBin {
			if old != nil && oldVersion == newVersion {
				next = old
			} else {
				next, err = entryImage(f, 0700)
				if err != nil {
					return err
				}
			}
		} else if m.Resolved == f.name {
			m.OnPath = false
			m.Resolved = ""
		}
		if err = p.stage(f.name, old, next); err != nil {
			return err
		}
	}
	s.Session = want
	return nil
}

// CheckExecutable authorizes only an exact, registered entry pointing to
// this build. A digest copied into a personal state file is insufficient.
func (p Plan) CheckExecutable(home *os.Root, name string) error {
	if p.batch == nil || p.batch.root != home || p.Manager == nil || name == "" || name != p.Manager.Resolved || p.Conflicts != 0 || p.batch.command != "doctor" {
		return fmt.Errorf("命令未通过安装复核")
	}
	exe, err := executable()
	if err != nil || digest(exe) != p.batch.oldManager || matches(home, managerPath(), exe) != nil {
		return fmt.Errorf("当前程序与已安装管理器不同，请从已安装的管理器执行检查")
	}
	if name == managerPath() {
		return nil
	}
	if name == sessionBin().name && p.Manager.Activation != "" {
		_, err = verifyEntry(home, sessionBin(), 0700, p.batch.oldManager)
		return err
	}
	if f, ok := commandFiles()[p.Manager.Mode]; ok && binMode(p.Manager.Mode) && name == f.name {
		_, err = verifyEntry(home, f, 0700, p.batch.oldManager)
		return err
	}
	return fmt.Errorf("无法确认转发入口来源，未调用")
}

// Windows needs a PE file for process launches which do not run cmd.exe.
// Only dispatch a registered native forwarder, and only to a byte-for-byte
// identical manager. A standalone, freshly extracted executable remains a CLI.
func NativeTarget() (string, error) {
	if runtime.GOOS != "windows" {
		return "", nil
	}
	app, err := os.Executable()
	home, e := os.UserHomeDir()
	if err != nil || e != nil {
		return "", nil
	}
	rel, err := filepath.Rel(home, app)
	if err != nil {
		return "", nil
	}
	name := strings.ToLower(filepath.ToSlash(rel))
	if !isNativeEntry(name) {
		return "", nil
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer root.Close()
	index, err := readImage(root, statePath)
	if err != nil || index == nil {
		return "", err
	}
	cat, err := skills.Load()
	if err != nil {
		return "", err
	}
	s, err := readState(cat, index.Data)
	if err != nil {
		return "", err
	}
	if (name != sessionBin().name || !s.Session) && commandFiles()[s.CommandMode].name != name {
		return "", nil
	}
	data, err := executable()
	if err != nil || digest(data) != s.Manager || matches(root, managerPath(), data) != nil {
		return "", fmt.Errorf("原生命令入口和管理器版本不一致。请在解压目录运行 %s", BundleCommand("doctor"))
	}
	return filepath.Join(home, managerPath()), nil
}
