package install

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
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

// Command entries are finite, deterministic files. No directory from PATH,
// command output or user-provided path is used as a write destination.
func commandFiles() map[string]file {
	if runtime.GOOS == "windows" {
		init := []byte("# Managed by dev-workflows. Only exposes this command.\r\n" +
			"if (!(Get-Command dev-workflows -ErrorAction SilentlyContinue)) {\r\n" +
			"    function global:dev-workflows { & (Join-Path $HOME '.local\\bin\\dev-workflows.exe') @args }\r\n}\r\n")
		return map[string]file{
			"bin":        {"bin/dev-workflows.cmd", []byte("@\"%USERPROFILE%\\.local\\bin\\dev-workflows.exe\" %*\r\n")},
			"pwsh":       {"Documents/PowerShell/Microsoft.PowerShell_profile.ps1", init},
			"powershell": {"Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1", init},
		}
	}
	init := []byte(`# Managed by dev-workflows. Only exposes this command.
if [ -x "$HOME/.local/bin/dev-workflows" ] && ! command -v dev-workflows >/dev/null 2>&1; then
    function dev-workflows { "$HOME/.local/bin/dev-workflows" "$@"; }
fi
`)
	return map[string]file{
		"bin": {"bin/dev-workflows", []byte("#!/bin/sh\nexec \"$HOME/.local/bin/dev-workflows\" \"$@\"\n")},
		"zsh": {".zshrc", init}, "bash": {".bashrc", init},
	}
}

func validCommandMode(mode string) bool {
	_, ok := commandFiles()[mode]
	return mode == "off" || ok
}

func entryMode(mode string) fs.FileMode {
	if mode == "bin" {
		return 0700
	}
	return 0600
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

// Automatic mode can use an existing private ~/bin, never an arbitrary
// writable directory or a shell profile. Do not displace another command.
func canUseBin(home *os.Root, m *Manager) bool {
	if m.OnPath || m.Shadowed || !onPath(filepath.Join(home.Name(), "bin")) {
		return false
	}
	if runtime.GOOS == "windows" && !strings.Contains(";"+strings.ToUpper(os.Getenv("PATHEXT"))+";", ";.CMD;") {
		return false
	}
	st, err := inspect(home, "bin")
	if err != nil || st == nil || !st.IsDir() || !privateDir(st) {
		return false
	}
	dest, err := inspect(home, commandFiles()["bin"].name)
	return dest == nil && err == nil
}

func (p *Plan) commandEntry(s *state, choice string, keep bool, fresh bool) error {
	home, m := p.batch.root, p.Manager
	if m == nil || m.Status == "conflict" || m.Status == "unmanaged" || m.Status == "absent" {
		return nil
	}
	modes := commandFiles()
	old, owned := modes[s.CommandMode]
	if owned {
		if err := matches(home, old.name, old.data); err != nil {
			return fmt.Errorf("管理命令入口已变化，保留原文件（%w）", err)
		}
		fi, err := inspect(home, old.name)
		if err != nil || fi == nil || !sameMode(fi.Mode().Perm(), entryMode(s.CommandMode)) {
			return fmt.Errorf("管理命令入口 %s 权限或类型异常，保留原状", old.name)
		}
		if s.CommandMode == "bin" {
			dir, err := inspect(home, "bin")
			if err != nil || dir == nil || !privateDir(dir) {
				return fmt.Errorf("~/bin 权限已变化，保留现有命令入口")
			}
			found, err := exec.LookPath("dev-workflows")
			if err == nil && filepath.Clean(found) == filepath.Join(home.Name(), old.name) {
				m.Shadowed = false
				m.OnPath = true
			}
		}
		m.Entry = old.name
		m.Mode = s.CommandMode
		if s.CommandMode != "bin" {
			m.Hint = "在加载对应启动文件的新终端中核对命令来源"
		}
	}

	mode := s.CommandMode
	switch {
	case !keep:
		mode = ""
	case choice == "auto" || choice == "" && fresh:
		if !owned {
			mode = ""
			if canUseBin(home, m) {
				mode = "bin"
			}
		}
	case choice != "":
		mode = choice
	}
	if mode == s.CommandMode {
		if owned {
			return p.batch.guard(old.name, digest(old.data))
		}
		return nil
	}
	if owned {
		if err := p.change(old.name, old.data, nil); err != nil {
			return err
		}
		m.EntryAction = "remove"
		m.Hint = ""
		m.OnPath = onPath(filepath.Join(home.Name(), ".local", "bin"))
	}
	if mode != "" && mode != "off" {
		f, ok := modes[mode]
		if !ok {
			return fmt.Errorf("当前系统不支持命令入口 %q", mode)
		}
		if m.Shadowed {
			return fmt.Errorf("已有其他 dev-workflows 命令，保留现有入口")
		}
		if mode == "zsh" && os.Getenv("ZDOTDIR") != "" && filepath.Clean(os.Getenv("ZDOTDIR")) != home.Name() {
			return fmt.Errorf("ZDOTDIR 指向自定义目录，未创建启动文件")
		}
		// Even an empty file or an identical unregistered snippet is personal.
		st, err := inspect(home, f.name)
		if err != nil {
			return err
		}
		if st != nil {
			return fmt.Errorf("已有 ~/%s，保持原样。请保留终端配置并使用完整路径", f.name)
		}
		if err := p.stage(f.name, nil, &image{f.data, entryMode(mode)}); err != nil {
			return err
		}
		m.Mode, m.Entry, m.EntryAction = mode, f.name, "create"
		m.Hint = "仅新终端生效，请在新窗口核对命令来源"
		if mode == "bin" {
			m.Hint = "使用 PATH 中已有的用户 bin 目录"
		}
	}
	s.CommandMode = mode
	return nil
}
