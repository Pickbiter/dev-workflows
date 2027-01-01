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
	"slices"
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
	return m.FullCommand(args)
}

// Only the two release-defined manager paths may appear in copyable commands.
func (m *Manager) FullCommand(args string) string {
	name := managerPath()
	if m != nil && m.Path == oldManagerPath() {
		name = m.Path
	}
	if runtime.GOOS == "windows" {
		return `& "$HOME\` + filepath.FromSlash(name) + `" ` + args
	}
	return `"$HOME/` + name + `" ` + args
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
// complete set of potential write locations. Only existing ~/.local/bin and ~/bin are automatic.
type CommandCandidate struct {
	Mode string `json:"mode"`
	Dir  string `json:"dir"`
}

var personalBins = []CommandCandidate{
	{"tools-bin", "tools/bin"}, {"scripts-bin", "scripts/bin"}, {"commands", "commands"},
}

func launcherFor(dir, version string) file {
	if runtime.GOOS == "windows" {
		return file{commandName(dir), nil}
	}
	return file{commandName(dir), []byte("#!/bin/sh\nexec \"$HOME/" + managerPathFor(version) + "\" \"$@\"\n")}
}

func launcher(dir string) file { return launcherFor(dir, "") }

func commandFiles() map[string]file {
	out := map[string]file{"bin": launcher("bin"), "local-bin": launcher(".local/bin")}
	for _, id := range ideModes {
		out[id] = ideFile(id)
	}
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
		out["bash-login"] = file{".bash_profile", init}
		out["zsh-login"] = file{".zprofile", init}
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
	files := commandFiles()
	if version < "0.1.8" {
		delete(files, "local-bin")
		for _, id := range ideModes {
			delete(files, id)
		}
		for mode, f := range files {
			if binMode(mode) {
				files[mode] = launcherFor(path.Dir(f.name), version)
			}
		}
	}
	if version == "0.1.6" {
		delete(files, "bash-login")
		delete(files, "zsh-login")
	}
	return files
}

func validStoredMode(version, mode string) bool {
	_, ok := storedEntries(version)[mode]
	return mode == "off" || ok || (runtime.GOOS == "windows" && version >= "0.1.6" && mode == "user-path")
}

func ValidCommandMode(mode string) bool {
	switch mode {
	case "auto", "recommended", "temporary", "off":
		return true
	}
	for _, part := range strings.Split(mode, ",") {
		if part == "off" || part == "bin" || ideMode(part) || !validStoredMode("0.1.8", part) {
			return false
		}
	}
	return true
}

func binMode(mode string) bool {
	if mode == "bin" || mode == "local-bin" {
		return true
	}
	for _, c := range personalBins {
		if c.Mode == mode {
			return true
		}
	}
	return false
}

func commandEntryPath(name string) bool {
	for mode, f := range commandFiles() {
		if name == f.name && !ideMode(mode) {
			return true
		}
	}
	for _, f := range legacyCommandFiles() {
		if name == f.name {
			return true
		}
	}
	return false
}

func entryMode(mode string) fs.FileMode {
	if binMode(mode) || ideMode(mode) {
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
	if b.protectNames {
		owned := slices.Clone(b.ownedNames)
		if !before {
			// Only names just committed by this verified transaction are new.
			for _, s := range b.steps {
				if s.next != nil && (bins[s.Path] || s.Path == sessionBin().name || s.Path == managerPath()) {
					owned = append(owned, s.Path)
				}
			}
		}
		if reason := foreignCommand(b.root, owned); reason != "" {
			return fmt.Errorf("命令入口出现冲突（%s），停止操作", reason)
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
		case s.Path == ".bash_profile":
			if s.Before == nil {
				if err := checkLogin(b.root); err != nil {
					return err
				}
			}
			continue
		case bins[s.Path]:
			allowMissing := before && s.Before == nil && slices.Contains(b.created, path.Dir(s.Path))
			if err := checkParents(b.root, s.Path, allowMissing); err != nil {
				return err
			}
		case s.Path == ".config/environment.d/90-dev-workflows.conf" || isIDEPath(s.Path):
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
