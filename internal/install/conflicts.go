package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Search beyond the first PATH match. A login shell can reorder PATH or
// enable an existing ~/bin later. Only inspect metadata, never execute the
// discovered program or a user's startup files. No input paths are persisted.
func foreignCommand(home *os.Root, owned []string) string {
	names := []string{"dev-workflows"}
	if runtime.GOOS == "windows" {
		for _, ext := range strings.Split(".exe;.cmd;.bat;.com;.ps1;"+os.Getenv("PATHEXT"), ";") {
			if strings.HasPrefix(ext, ".") && !strings.ContainsAny(ext, `/\:`) {
				names = addMode(names, "dev-workflows"+strings.ToLower(ext))
			}
		}
	}
	mine := func(name string) bool {
		return slices.ContainsFunc(owned, func(rel string) bool { return SameCommandPath(name, filepath.Join(home.Name(), rel)) })
	}
	// Standard personal locations can be inactive at installation time. An
	// occupied name (including a non-executable file or a link) is not ours.
	dirs := []string{".local/bin", "bin"}
	for _, c := range personalBins {
		dirs = append(dirs, c.Dir)
	}
	for _, d := range dirs {
		for _, n := range names {
			rel := d + "/" + n
			if mine(filepath.Join(home.Name(), rel)) {
				continue
			}
			if st, err := inspect(home, rel); st != nil || err != nil {
				return fmt.Sprintf("~/%s 已占用或无法安全核对", rel)
			}
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if runtime.GOOS == "windows" && dir == "" {
			continue
		}
		for _, name := range names {
			candidate := filepath.Join(dir, name)
			if filepath.IsAbs(candidate) && mine(candidate) {
				continue
			}
			st, err := os.Lstat(candidate)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return "PATH 中有无法安全核对的位置"
			}
			if st.Mode()&fs.ModeSymlink != 0 || st.Mode().IsRegular() && (runtime.GOOS == "windows" || st.Mode().Perm()&0111 != 0) {
				return "PATH 中有其他同名程序"
			}
		}
	}
	return ""
}

func (s state) commandNames() []string {
	if s.Manager == "" {
		return nil
	}
	names := []string{managerPathFor(s.Version)}
	if s.Session && s.Version >= "0.1.6" {
		names = append(names, sessionBin().name)
	}
	entries := storedEntries(s.Version)
	for _, mode := range s.modes() {
		if binMode(mode) {
			names = append(names, entries[mode].name)
		}
	}
	return names
}

// Conservatively stop new registrations if the parent shell identifies an
// alias or function that an executable's PATH lookup cannot see.
func (b *batch) protectCommand(m *Manager, s state) {
	if b.oldManager != "" {
		b.ownedNames = s.commandNames()
	}
	m.Conflict = foreignCommand(b.root, b.ownedNames)
	if b.shellConflict {
		m.Conflict = "当前终端已有同名别名或函数"
	}
	if m.Shadowed && m.Conflict == "" {
		m.Conflict = "当前 PATH 中已有其他同名命令"
	}
	if m.Conflict != "" {
		m.Shadowed = true
		m.OnPath = false
		m.Resolved = ""
	}
}
