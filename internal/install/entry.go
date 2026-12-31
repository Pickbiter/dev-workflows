package install

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// BundleCommand and Command only receive trusted, fixed argument names.
// A command in an error message must also work without any PATH changes.
func BundleCommand(args string) string {
	if runtime.GOOS == "windows" {
		return `.\dev-workflows.exe ` + args
	}
	return "./dev-workflows " + args
}

func (m *Manager) Command(args string) string {
	if m == nil || (m.Status != "installed" && m.Status != "updated" && m.Status != "create" && m.Status != "update") {
		return BundleCommand(args)
	}
	if m.OnPath && !m.Shadowed {
		return "dev-workflows " + args
	}
	if runtime.GOOS == "windows" {
		return `& "$HOME\.local\bin\dev-workflows.exe" ` + args
	}
	return `"$HOME/.local/bin/dev-workflows" ` + args
}

func onPath(dir string) bool {
	return pathPosition(dir) >= 0
}

func pathPosition(dir string) int {
	for i, v := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(v) {
			continue
		}
		path := filepath.Clean(v)
		if path == dir || runtime.GOOS == "windows" && strings.EqualFold(path, dir) {
			return i
		}
	}
	return -1
}

// The catalogue, not arbitrary PATH entries or state data, defines the
// complete set of potential write locations. Only ~/bin is automatic.
type CommandCandidate struct {
	Mode string `json:"mode"`
	Dir  string `json:"dir"`
}

var personalBins = []CommandCandidate{
	{"tools-bin", "tools/bin"}, {"scripts-bin", "scripts/bin"}, {"commands", "commands"},
}

func launcher(dir string) file {
	if runtime.GOOS == "windows" {
		// A native entry is a verified copy of the current executable,
		// dispatched to the unique .local\bin manager at startup.
		return file{dir + "/dev-workflows.exe", nil}
	}
	return file{dir + "/dev-workflows", []byte("#!/bin/sh\nexec \"$HOME/.local/bin/dev-workflows\" \"$@\"\n")}
}

func commandFiles() map[string]file {
	out := map[string]file{"bin": launcher("bin")}
	for _, c := range personalBins {
		out[c.Mode] = launcher(c.Dir)
	}
	if runtime.GOOS == "windows" {
		init := []byte("# Managed by dev-workflows.\r\nif (Test-Path -LiteralPath (Join-Path $HOME '.dev-workflows\\shell\\activate.ps1') -PathType Leaf) {\r\n    . (Join-Path $HOME '.dev-workflows\\shell\\activate.ps1') --startup\r\n}\r\n")
		out["pwsh"] = file{"Documents/PowerShell/Microsoft.PowerShell_profile.ps1", init}
		out["powershell"] = file{"Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1", init}
	} else {
		init := []byte(`# Managed by dev-workflows.
if [ -r "$HOME/.dev-workflows/shell/activate.sh" ]; then
    . "$HOME/.dev-workflows/shell/activate.sh" --startup
fi
`)
		out["zsh"] = file{".zshrc", init}
		out["bash"] = file{".bashrc", init}
		if runtime.GOOS == "linux" {
			out["environment"] = file{".config/environment.d/90-dev-workflows.conf", []byte("# Managed by dev-workflows.\nPATH=${PATH:+${PATH}:}${HOME}/.dev-workflows/bin\n")}
		}
	}
	return out
}

func storedEntries(version string) map[string]file {
	if version < "0.1.6" {
		return legacyCommandFiles()
	}
	return commandFiles()
}

func validStoredMode(version, mode string) bool {
	_, ok := storedEntries(version)[mode]
	return mode == "off" || ok || (runtime.GOOS == "windows" && version >= "0.1.6" && mode == "user-path")
}

func ValidCommandMode(mode string) bool {
	return mode == "auto" || mode != "bin" && validStoredMode("0.1.6", mode)
}

func binMode(mode string) bool {
	if mode == "bin" {
		return true
	}
	for _, c := range personalBins {
		if c.Mode == mode {
			return true
		}
	}
	return false
}

func entryMode(mode string) fs.FileMode {
	if binMode(mode) {
		return 0700
	}
	return 0600
}

// Never use an application, project, virtual environment, symlink, or
// shared writable directory as a command destination.
func checkBin(home *os.Root, name string) error {
	return checkParents(home, name, false)
}

func checkParents(home *os.Root, name string, allowMissing bool) error {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		st, err := inspect(home, dir)
		if allowMissing && err == nil && st == nil {
			continue
		}
		if err != nil || st == nil || !st.IsDir() || !privateDir(st) || !ownedDirectory(home, dir) {
			return fmt.Errorf("~/%s 不是已有的安全个人目录，保留原状", dir)
		}
		for _, mark := range []string{".git", "pyvenv.cfg", "conda-meta", "package.json", "go.mod", ".venv"} {
			if st, err := inspect(home, dir+"/"+mark); err != nil || st != nil {
				return fmt.Errorf("~/%s 位于项目或环境目录，保留原状", dir)
			}
		}
	}
	return nil
}

func availableBin(home *os.Root, f file) bool {
	if !onPath(filepath.Join(home.Name(), path.Dir(f.name))) || checkBin(home, f.name) != nil {
		return false
	}
	st, err := inspect(home, f.name)
	return err == nil && st == nil
}

func SameCommandPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// LookCommand checks PATH itself. A freshly extracted bundle in the current
// directory is not a PATH entry in PowerShell. An explicitly relative PATH
// element that resolves a program is still a conflict.
func LookCommand() (string, error) {
	if runtime.GOOS != "windows" {
		return exec.LookPath("dev-workflows")
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		if !filepath.IsAbs(dir) {
			full, err := filepath.Abs(dir)
			if err != nil {
				return "", exec.ErrDot
			}
			if _, err := exec.LookPath(filepath.Join(full, "dev-workflows")); err == nil {
				return "", exec.ErrDot
			}
			continue
		}
		if file, err := exec.LookPath(filepath.Join(dir, "dev-workflows")); err == nil {
			return file, nil
		}
	}
	return "", exec.ErrNotFound
}

func resolvedEntry(home *os.Root, m *Manager, name string) bool {
	if found, err := LookCommand(); err == nil && SameCommandPath(found, filepath.Join(home.Name(), name)) {
		m.Resolved, m.OnPath, m.Shadowed = name, true, false
		return true
	}
	return false
}

// A program found before a managed entry must never be executed or displaced.
func (b *batch) safePlacement(name string) error {
	home := b.root
	dir := filepath.Join(home.Name(), path.Dir(name))
	pos := pathPosition(dir)
	if pos < 0 {
		return nil
	}
	found, err := LookCommand()
	if errors.Is(err, exec.ErrDot) {
		return fmt.Errorf("已有相对路径命令，停止创建 ~/%s", name)
	}
	if err == nil {
		// A verified command from this installation may be moved between
		// registered locations, including by an inverse transaction.
		for _, s := range b.steps {
			if s.Before != nil && SameCommandPath(found, filepath.Join(home.Name(), s.Path)) {
				return nil
			}
		}
		for prior, hash := range b.checks {
			if hash != "" && SameCommandPath(found, filepath.Join(home.Name(), prior)) {
				return nil
			}
		}
		first := pathPosition(filepath.Dir(found))
		if first < 0 || first >= pos {
			return fmt.Errorf("~/%s 会抢先解析已有同名程序，保留原状", name)
		}
	}
	return nil
}

// verifyEntry never trusts a checksum supplied by the local index alone.
func verifyEntry(home *os.Root, f file, mode fs.FileMode, manager string) (*image, error) {
	im, err := readImage(home, f.name)
	if err != nil || im == nil || !sameMode(im.Mode, mode) {
		return nil, fmt.Errorf("~/%s 缺失、权限或类型异常，保留原状", f.name)
	}
	if (f.data != nil && !bytes.Equal(im.Data, f.data)) || (f.data == nil && hashOf(im) != manager) {
		return nil, fmt.Errorf("~/%s 内容有变化，保留原文件", f.name)
	}
	return im, nil
}

func entryImage(f file, mode fs.FileMode) (*image, error) {
	if f.data == nil {
		data, err := executable()
		if err != nil {
			return nil, err
		}
		return &image{data, mode}, nil
	}
	return &image{f.data, mode}, nil
}

func (p *Plan) commandEntry(s *state, choice string, keep bool, fresh bool) error {
	home, m := p.batch.root, p.Manager
	if m == nil || m.Status == "conflict" || m.Status == "unmanaged" || m.Status == "absent" {
		return nil
	}
	updating := p.batch.command == "update" && s.Version != p.catalog.Version
	modes := storedEntries(s.Version)
	old, owned := modes[s.CommandMode]
	var im *image
	if owned {
		var err error
		im, err = verifyEntry(home, old, entryMode(s.CommandMode), p.batch.oldManager)
		if err != nil {
			return err
		}
		if binMode(s.CommandMode) {
			if err := checkBin(home, old.name); err != nil {
				return err
			}
			resolvedEntry(home, m, old.name)
		}
		m.Entry, m.Mode = old.name, s.CommandMode
	}
	if s.Session && s.Version >= "0.1.6" {
		resolvedEntry(home, m, sessionBin().name)
	}
	if updating {
		modes = commandFiles()
	}
	if !m.OnPath && !m.Shadowed {
		for _, c := range personalBins {
			if availableBin(home, launcher(c.Dir)) {
				m.Candidates = append(m.Candidates, c)
			}
		}
	}
	mode := s.CommandMode
	switch {
	case !keep:
		mode = ""
	case choice == "auto" || choice == "" && fresh:
		if !owned || choice == "auto" && mode != "bin" {
			mode = ""
			if (!m.OnPath || owned && m.Resolved == old.name && !onPath(filepath.Join(home.Name(), ".local/bin"))) && !m.Shadowed && availableBin(home, modes["bin"]) {
				mode = "bin"
			}
		}
	case choice != "":
		mode = choice
	}
	if mode == "off" {
		m.Mode = "off"
	}
	if err := p.prepareUserPath(s, mode); err != nil {
		return err
	}
	next, exists := modes[mode]
	if exists && !binMode(mode) {
		m.Hint = "仅加载该启动文件的终端生效"
		if mode == "bash" {
			m.Hint += "。Bash 登录窗口可能跳过 .bashrc"
		}
		if mode == "environment" {
			m.Hint = "下次登录后由 systemd 用户服务继承，不覆盖独立启动的程序"
		}
	}
	if owned && exists && old.name == next.name {
		if !updating {
			return p.batch.guard(old.name, hashOf(im))
		}
		after, err := entryImage(next, entryMode(mode))
		if err != nil {
			return err
		}
		if !sameImage(im, after) {
			m.EntryAction = "update"
		}
		return p.stage(old.name, im, after)
	}
	if owned {
		if err := p.stage(old.name, im, nil); err != nil {
			return err
		}
		m.EntryAction = "remove"
		if m.Resolved == old.name {
			m.Resolved = ""
			m.OnPath = onPath(filepath.Join(home.Name(), ".local", "bin"))
		}
	}
	if exists {
		if m.Shadowed {
			return fmt.Errorf("已有其他 dev-workflows 命令，保留现有入口")
		}
		if mode == "zsh" && os.Getenv("ZDOTDIR") != "" && !SameCommandPath(os.Getenv("ZDOTDIR"), home.Name()) {
			return fmt.Errorf("ZDOTDIR 指向自定义目录，未创建启动文件。输入 c auto 重新预览")
		}
		if mode == "environment" {
			dir := os.Getenv("XDG_CONFIG_HOME")
			if dir != "" && !SameCommandPath(dir, filepath.Join(home.Name(), ".config")) {
				return fmt.Errorf("XDG_CONFIG_HOME 非标准目录，输入 c auto 继续")
			}
			if err := checkParents(home, next.name, true); err != nil {
				return err
			}
			if err := safeEnvironmentPath(home.Name()); err != nil {
				return err
			}
		}
		if binMode(mode) {
			if !availableBin(home, next) {
				return fmt.Errorf("~/%s 不可用，需已有、在 PATH 中且安全的空闲入口。输入 c auto 重新预览", next.name)
			}
			m.Hint = "使用 PATH 中已有的用户命令目录"
		}
		st, err := inspect(home, next.name)
		if err != nil {
			return err
		}
		if st != nil {
			return fmt.Errorf("已有 ~/%s，已保留。输入 c auto 继续安全安装，或 c off 跳过附加入口，q 取消", next.name)
		}
		after, err := entryImage(next, entryMode(mode))
		if err != nil {
			return err
		}
		if err = p.stage(next.name, nil, after); err != nil {
			return err
		}
		m.Mode, m.Entry, m.EntryAction = mode, next.name, "create"
	}
	s.CommandMode = mode
	return nil
}

// A preview may sit open while another program creates commands or changes
// directory permissions. Validate new targets again under the install lock.
// Inverse transactions use the same checks as a fresh install.
func (b *batch) checkTargets(before bool) error {
	bins := map[string]bool{}
	for _, entries := range []map[string]file{commandFiles(), legacyCommandFiles()} {
		for mode, f := range entries {
			if binMode(mode) {
				bins[f.name] = true
			}
		}
	}
	for _, s := range b.steps {
		if s.next == nil {
			continue
		}
		switch {
		case s.Path == sessionBin().name:
			if err := checkSessionDir(b.root); err != nil {
				return err
			}
		case s.Path == managerPath():
			if err := checkParents(b.root, s.Path, true); err != nil {
				return err
			}
		case bins[s.Path]:
			if err := checkBin(b.root, s.Path); err != nil {
				return err
			}
		case s.Path == ".config/environment.d/90-dev-workflows.conf":
			if err := checkParents(b.root, s.Path, true); err != nil {
				return err
			}
			continue
		default:
			continue
		}
		if before && s.Before == nil {
			if err := b.safePlacement(s.Path); err != nil {
				return err
			}
		}
	}
	return nil
}
