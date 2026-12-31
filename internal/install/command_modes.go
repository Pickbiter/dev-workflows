package install

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Keep the first mode in the original field. Single-entry states still have
// exactly the same encoding, including in pre-0.1.7 rollback records.
func (s state) modes() []string {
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
		if !slices.Contains(next, "user-path") {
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

// An exact PATH element for a missing ~/bin can be populated after an
// explicit recommendation preview. Never invent arbitrary PATH directories.
func mayCreateBin(home *os.Root, f file) bool {
	if !onPath(filepath.Join(home.Name(), "bin")) {
		return false
	}
	st, err := home.Stat(".")
	if err != nil || !privateDir(st) {
		return false
	}
	dir, err := inspect(home, "bin")
	return err == nil && dir == nil && checkParents(home, f.name, true) == nil
}

func (m *Manager) chooseModes(home *os.Root, s state, choice string, fresh bool) ([]string, error) {
	next := s.modes()
	switch choice {
	case "":
		if !fresh {
			return next, nil
		}
		choice = "auto"
	case "temporary", "off":
		return nil, nil
	}
	files := commandFiles()
	if choice == "auto" {
		next = nil
		if slices.Contains(s.modes(), "bin") {
			next = []string{"bin"}
		}
	}
	// A temporary PATH inherited from a previous activation is not a
	// permanent command directory.
	primary := onPath(filepath.Join(home.Name(), ".local/bin"))
	if !primary && !m.Shadowed && (choice == "auto" || choice == "recommended" || fresh) &&
		(availableBin(home, files["bin"]) || choice == "recommended" && mayCreateBin(home, files["bin"])) {
		next = addMode(next, "bin")
	}
	switch choice {
	case "auto":
		return next, nil
	case "recommended":
		if m.Shadowed || primary || slices.ContainsFunc(next, func(mode string) bool {
			return binMode(mode) && onPath(filepath.Join(home.Name(), path.Dir(files[mode].name)))
		}) {
			return next, nil
		}
		return m.recommend(home, next), nil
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
	return next, nil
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
	next, err := m.chooseModes(home, *s, choice, fresh)
	if err != nil {
		return err
	}
	userMode := ""
	if slices.Contains(next, "user-path") {
		userMode = "user-path"
	}
	if err = p.prepareUserPath(s, userMode); err != nil {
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
		if err = p.stage(f.name, images[mode], nil); err != nil {
			return err
		}
		m.record(mode, f.name, "remove")
		if m.Resolved == f.name {
			m.Resolved = ""
			m.OnPath = onPath(filepath.Join(home.Name(), ".local/bin"))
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
				if !availableBin(home, f) && !(mode == "bin" && choice == "recommended" && mayCreateBin(home, f)) {
					return fmt.Errorf("~/%s 不可用，需已有、在 PATH 中且安全的空闲入口。输入 c auto 重新预览", f.name)
				}
			} else if err := checkStartup(home, mode, f); err != nil {
				return fmt.Errorf("%w。输入 c auto 继续安全安装，或 c off 跳过附加入口，q 取消", err)
			}
		}
		target := im
		if im == nil || (b.command == "update" && s.Version != p.catalog.Version) {
			target, err = entryImage(f, entryMode(mode))
			if err != nil {
				return err
			}
		}
		if err = p.stage(f.name, im, target); err != nil {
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
	disabled := choice == "off" || choice == "" && s.CommandMode == "off"
	s.CommandMode, s.ExtraModes = "", nil
	if disabled {
		s.CommandMode, m.Mode = "off", "off"
	} else if len(next) > 0 {
		s.CommandMode, s.ExtraModes = next[0], next[1:]
	}
	return nil
}
