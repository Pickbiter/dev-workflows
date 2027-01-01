package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Keep the first mode in the original field. Single-entry states still have
// exactly the same encoding, including in pre-0.1.7 rollback records.
func (s state) modes() []string {
	if s.Compat {
		return []string{"local-bin"}
	}
	if s.CommandMode == "" || s.CommandMode == "off" {
		return nil
	}
	return append([]string{s.CommandMode}, s.ExtraModes...)
}

func addMode(list []string, mode string) []string {
	if slices.Contains(list, mode) {
		return list
	}
	return append(list, mode)
}

// Bash reads only the first matching login file. Even creating a *new*
// .bash_profile can silently disable either of the other two.
func checkLogin(home *os.Root) error {
	for _, name := range []string{".bash_login", ".profile"} {
		if st, err := inspect(home, name); err != nil || st != nil {
			return fmt.Errorf("保留 ~/%s 的登录顺序，跳过 ~/.bash_profile", name)
		}
	}
	return nil
}

func checkStartup(home *os.Root, mode string, f file) error {
	switch mode {
	case "bash-login":
		if err := checkLogin(home); err != nil {
			return err
		}
	case "zsh", "zsh-login":
		if dir := os.Getenv("ZDOTDIR"); dir != "" && !SameCommandPath(dir, home.Name()) {
			return fmt.Errorf("ZDOTDIR 指向自定义目录，跳过 ~/%s", f.name)
		}
	case "environment":
		if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" && !SameCommandPath(dir, filepath.Join(home.Name(), ".config")) {
			return fmt.Errorf("XDG_CONFIG_HOME 非标准目录，跳过 environment.d")
		}
		if err := safeEnvironmentPath(home.Name()); err != nil {
			return err
		}
	}
	if err := checkParents(home, f.name, true); err != nil {
		return err
	}
	if st, err := inspect(home, f.name); err != nil || st != nil {
		return fmt.Errorf("已有 ~/%s 或无法安全新增，保留原状", f.name)
	}
	return nil
}

func (m *Manager) note(err error) {
	m.Notices = addMode(m.Notices, err.Error())
}

// Recommendations are only used on a new wizard preview or explicit
// request. Never run a shell, parse personal startup code or copy PATH.
func (m *Manager) recommend(home *os.Root, next []string) []string {
	if runtime.GOOS == "windows" {
		if !slices.Contains(next, "user-path") && !slices.ContainsFunc(next, binMode) {
			value, err := readUserPath(home.Name())
			if err == nil {
				_, err = planUserPath(value, pathDir(home.Name()))
			}
			if err == nil {
				next = append(next, "user-path")
			} else {
				m.note(err)
			}
		}
		return next
	}
	modes := []string{}
	for _, shell := range []string{"zsh", "bash"} {
		// Presence only. The shell may be at a different location on Linux.
		if _, err := exec.LookPath(shell); err == nil {
			modes = append(modes, shell, shell+"-login")
		}
	}
	if runtime.GOOS == "linux" {
		if fi, err := os.Stat("/run/systemd/system"); err == nil && fi.IsDir() {
			modes = append(modes, "environment")
		}
	}
	files := commandFiles()
	for _, mode := range modes {
		if slices.Contains(next, mode) {
			continue
		}
		if err := checkStartup(home, mode, files[mode]); err != nil {
			m.note(err)
			continue
		}
		next = append(next, mode)
	}
	return next
}

// Reuse only existing safe command directories. A missing directory may
// already be named in a conditional login profile. Creating it can reorder
// unrelated user commands on the next login.
func (m *Manager) chooseModes(home *os.Root, s state, choice string, fresh bool) []string {
	next := s.modes()
	switch choice {
	case "":
		if !fresh {
			return next
		}
		choice = "auto"
	case "off", "temporary":
		return nil
	}
	files := commandFiles()
	if choice == "auto" {
		next = nil
		for _, mode := range s.modes() {
			if mode == "local-bin" || mode == "bin" {
				next = append(next, mode)
			}
		}
	}
	// A different login profile or IDE may keep just one of these roots.
	// Only a recommended preview may register both already-active directories.
	if !m.Shadowed && (choice == "recommended" || !slices.ContainsFunc(next, binMode) && (choice == "auto" || fresh)) {
		for _, mode := range []string{"local-bin", "bin"} {
			if availableBin(home, files[mode]) {
				next = addMode(next, mode)
				if choice != "recommended" {
					break
				}
			}
		}
	}
	switch choice {
	case "auto":
		return next
	case "recommended":
		// A usable PATH in this process says nothing about a different
		// login shell or independently started desktop application.
		if m.Shadowed {
			return next
		}
		return m.recommend(home, next)
	}
	for _, mode := range strings.Split(choice, ",") {
		next = addMode(next, mode)
		if mode == "bash" && !slices.Contains(next, "bash-login") {
			if err := checkStartup(home, "bash-login", files["bash-login"]); err == nil {
				next = append(next, "bash-login")
			} else {
				m.note(err)
			}
		}
	}
	return next
}

func selectLaunchers(next []string, choice string) []string {
	if choice == "" {
		return next
	}
	next = slices.DeleteFunc(next, ideMode)
	for _, mode := range ideModes {
		if choice == "all" || mode == "ide-"+choice {
			next = append(next, mode)
		}
	}
	return next
}

func (m *Manager) record(mode, name, action string) {
	m.Entries = append(m.Entries, CommandEntry{mode, name, action})
	// Preserve the single-entry fields for existing JSON readers.
	if m.Mode == "" || m.EntryAction == "remove" && action != "remove" {
		m.Mode, m.Entry, m.EntryAction = mode, name, action
	}
}

func (p *Plan) commandEntry(s *state, choice string, keep, fresh bool) error {
	b, m := p.batch, p.Manager
	if m == nil || m.Status == "conflict" || m.Status == "unmanaged" || m.Status == "absent" {
		return nil
	}
	home := b.root
	old := s.modes()
	before := storedEntries(s.Version)
	images := map[string]*image{}
	for _, mode := range old {
		if mode == "user-path" {
			continue
		}
		f := before[mode]
		im, err := verifyEntry(home, f, entryMode(mode), b.oldManager)
		if err != nil {
			return err
		}
		images[mode] = im
		if binMode(mode) {
			if err = checkBin(home, f.name); err != nil {
				return err
			}
			resolvedEntry(home, m, f.name)
		}
	}
	if s.Session && s.Version >= "0.1.6" {
		resolvedEntry(home, m, sessionBin().name)
	}
	b.protectCommand(m, *s)
	// Even the private directory can already be on a custom PATH.
	if (fresh || b.migrating != nil) && onPath(filepath.Join(home.Name(), baseDir, "manager")) {
		if m.Shadowed {
			return fmt.Errorf("管理器私有目录已在 PATH 且存在同名命令，未写入")
		}
		b.protectNames = true
	}
	if b.migrating != nil {
		// The former executable occupies this path until commit. Never
		// handle it as an unverified new file or as an ordinary shell stub.
		images["local-bin"] = b.migrating
		before["local-bin"] = file{name: oldManagerPath()}
		old = append(old, "local-bin")
		if m.Shadowed && choice != "off" {
			return fmt.Errorf("发现其他同名命令。保留原版 ~/%s，未升级。要移除已登记旧入口，请先预览 update --command-mode off --dry-run，再用私有管理器完整路径", oldManagerPath())
		}
		if choice != "off" && choice != "temporary" {
			if err := checkBin(home, oldManagerPath()); err != nil {
				return err
			}
			m.Notices = append(m.Notices, "旧管理器路径 ~/"+oldManagerPath()+" · 升级后保留兼容入口，原完整路径可继续使用。")
		} else {
			m.Notices = append(m.Notices, "旧管理器路径 ~/"+oldManagerPath()+" · 本次升级移除该入口，依赖此路径的脚本需切换到私有管理器。")
		}
	}
	if !m.Shadowed {
		for _, c := range personalBins {
			if availableBin(home, launcher(c.Dir)) {
				m.Candidates = append(m.Candidates, c)
			}
		}
	}
	if !keep {
		choice = "off"
	}
	next := m.chooseModes(home, *s, choice, fresh)
	if b.migrating != nil && choice != "off" && choice != "temporary" {
		next = addMode(next, "local-bin")
	}
	disabled := choice == "off" || choice == "" && s.CommandMode == "off"
	// Retrying setup or changing modes must not re-enable the private
	// session forwarder while the original reason for opting out persists.
	if m.Shadowed && (fresh || s.CommandMode == "off") {
		if len(next) > 0 && !slices.Equal(next, s.modes()) {
			return fmt.Errorf("已有其他 dev-workflows 命令，仅可安装私有管理器和技能")
		}
		disabled = true
	}
	if b.ideLauncher != "" && b.ideLauncher != "off" && (disabled || choice == "temporary" || m.Shadowed) {
		return fmt.Errorf("独立 IDE 启动入口需要已启用且无冲突的命令目录。选择 i off 或 c 1 重试")
	}
	next = selectLaunchers(next, b.ideLauncher)
	if !m.Shadowed && (fresh || b.command == "update" || b.command == "install") && (!disabled || len(next) > 0) {
		b.protectNames = true
	}
	if m.Shadowed && !slices.Contains(s.modes(), "user-path") && slices.Contains(next, "user-path") {
		return fmt.Errorf("已有其他同名命令，未改变用户 PATH")
	}
	userMode := ""
	if slices.Contains(next, "user-path") {
		userMode = "user-path"
	}
	if err := p.prepareUserPath(s, userMode); err != nil {
		return err
	}

	after := before
	if b.command == "update" {
		after = commandFiles()
	}
	for _, mode := range old {
		if mode == "user-path" {
			continue
		}
		f := before[mode]
		if slices.Contains(next, mode) && f.name == after[mode].name {
			continue
		}
		if err := p.stage(f.name, images[mode], nil); err != nil {
			return err
		}
		m.record(mode, f.name, "remove")
		if m.Resolved == f.name {
			m.Resolved = ""
			m.OnPath = false
		}
	}
	for _, mode := range next {
		if mode == "user-path" {
			action := ""
			if s.UserPath != nil && p.UserPath == "append" {
				action = "create"
			}
			m.record(mode, "", action)
			continue
		}
		f := after[mode]
		im := images[mode]
		if before[mode].name != f.name {
			im = nil
		}
		if im == nil {
			if m.Shadowed {
				return fmt.Errorf("已有其他 dev-workflows 命令，保留现有入口")
			}
			if binMode(mode) {
				if !availableBin(home, f) {
					return fmt.Errorf("~/%s 不可用，需已有、在 PATH 中且安全的空闲入口。输入 c auto 重新预览", f.name)
				}
			} else if err := checkStartup(home, mode, f); err != nil {
				return fmt.Errorf("%w。输入 c auto 继续安全安装，或 c off 跳过附加入口，q 取消", err)
			}
		}
		target := im
		if im == nil || (b.command == "update" && s.Version != p.catalog.Version) {
			var err error
			target, err = entryImage(f, entryMode(mode))
			if err != nil {
				return err
			}
		}
		if err := p.stage(f.name, im, target); err != nil {
			return err
		}
		action := ""
		if im == nil {
			action = "create"
		} else if !sameImage(im, target) {
			action = "update"
		}
		m.record(mode, f.name, action)
	}
	s.Compat = disabled && slices.Contains(next, "local-bin")
	s.CommandMode, s.ExtraModes = "", nil
	if disabled {
		s.CommandMode, m.Mode = "off", "off"
		m.EntryState = "disabled"
		if s.Compat {
			m.EntryState = "compat"
		} else if s.Session || len(old) > 0 {
			m.EntryState = "disable-planned"
		}
	} else if len(next) > 0 {
		s.CommandMode, s.ExtraModes = next[0], next[1:]
	}
	return nil
}
