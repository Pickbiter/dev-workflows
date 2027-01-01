package install

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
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

//go:embed legacy017/activate.sh
var unix017 []byte

//go:embed legacy017/activate.ps1
var windows017 []byte

// Keep the original bytes when checking, upgrading or restoring a 0.1.6 installation.
//
//go:embed legacy016/activate.sh
var unix016 []byte

//go:embed legacy016/activate.ps1
var windows016 []byte

func activationFor(version string) file {
	switch version {
	case "0.1.5":
		return oldActivation()
	case "0.1.7":
		if runtime.GOOS == "windows" {
			return file{activation().name, windows017}
		}
		return file{activation().name, unix017}
	case "0.1.6":
		if runtime.GOOS == "windows" {
			return file{baseDir + "/shell/activate.ps1", windows016}
		}
		return file{baseDir + "/shell/activate.sh", unix016}
	default:
		return activation()
	}
}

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
	return previousManager(hash) || (err == nil && digest(exe) == hash)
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
	before, after := activationFor(oldVersion), activationFor(newVersion)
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
			old, err = verifyEntry(b.root, launcherFor(baseDir+"/bin", oldVersion), 0700, b.oldManager)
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
	if err := p.verifyManager(home); err != nil {
		return err
	}
	var err error
	if name == p.Manager.Path {
		return nil
	}
	if name == sessionBin().name && p.Manager.Activation != "" {
		_, err = verifyEntry(home, sessionBin(), 0700, p.batch.oldManager)
		return err
	}
	for _, entry := range p.Manager.Entries {
		if entry.Path == name && binMode(entry.Mode) {
			_, err = verifyEntry(home, commandFiles()[entry.Mode], 0700, p.batch.oldManager)
			return err
		}
	}
	return fmt.Errorf("无法确认转发入口来源，未调用")
}

func (p Plan) verifyManager(home *os.Root) error {
	exe, err := executable()
	if err != nil || digest(exe) != p.batch.oldManager || matches(home, p.Manager.Path, exe) != nil {
		return fmt.Errorf("当前程序与已安装管理器不同，请从已安装的管理器执行检查")
	}
	return nil
}

// ChildEntry returns an actual registered file, never a shell alias. It
// does not edit the parent process. If lookup is missing, only the private
// one-file directory is eligible for a child-only PATH extension.
func (p Plan) ChildEntry(home *os.Root) (string, bool, error) {
	if p.batch == nil || p.batch.root != home || p.batch.command != "doctor" || p.Conflicts != 0 ||
		p.Manager == nil || p.Manager.Status != "installed" || p.Manager.Version != p.catalog.Version {
		return "", false, fmt.Errorf("安装状态未通过检查，请先运行 doctor")
	}
	if p.Manager.Shadowed {
		return "", false, fmt.Errorf("已有同名命令，未启动程序或改变 PATH")
	}
	if path := p.Manager.Resolved; path != "" {
		if err := p.CheckExecutable(home, path); err != nil {
			return "", false, err
		}
		return filepath.Join(home.Name(), path), false, nil
	}
	if p.Manager.Activation == "" {
		return "", false, fmt.Errorf("未启用附加入口，无法临时追加 PATH")
	}
	if err := safeEnvironmentPath(home.Name()); err != nil {
		return "", false, err
	}
	if err := checkSessionDir(home); err != nil {
		return "", false, err
	}
	if _, err := verifyEntry(home, sessionBin(), 0700, p.batch.oldManager); err != nil {
		return "", false, err
	}
	if _, err := LookCommand(); !errors.Is(err, exec.ErrNotFound) {
		return "", false, fmt.Errorf("PATH 查找结果有变化，未启动程序")
	}
	if err := p.verifyManager(home); err != nil {
		return "", false, err
	}
	return filepath.Join(home.Name(), sessionBin().name), true, nil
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
	registered := name == sessionBin().name && s.Session
	for _, mode := range s.modes() {
		if binMode(mode) && storedEntries(s.Version)[mode].name == name {
			registered = true
		}
	}
	if !registered {
		return "", nil
	}
	data, err := executable()
	if err != nil || digest(data) != s.Manager || matches(root, managerPath(), data) != nil {
		return "", fmt.Errorf("原生命令入口和管理器版本不一致。请在解压目录运行 %s", BundleCommand("doctor"))
	}
	return filepath.Join(home, managerPath()), nil
}
