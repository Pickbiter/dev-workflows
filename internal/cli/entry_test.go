package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestPrivateBinMakesCommandAvailableWithoutEditingProfiles(t *testing.T) {
	home := sandbox(t)
	bin := filepath.Join(home, "bin")
	t.Setenv("PATH", bin)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{".zshrc", ".bashrc", ".profile", "Documents/PowerShell/Microsoft.PowerShell_profile.ps1"} {
		writeLocal(t, home, f, []byte("keep\n"))
	}
	before := tree(t, home)
	preview := query(t, 0, "setup", "--tool", "codex", "--dry-run")
	if preview.Plan.Manager.Entry == "" || preview.Plan.Manager.Mode != "bin" {
		t.Fatal(preview.Plan.Manager)
	}
	sameTree(t, home, before)
	actual := query(t, 0, "setup", "--tool", "codex", "--yes")
	if !reflect.DeepEqual(actual.Plan.Changes, preview.Plan.Changes) || !actual.Plan.Manager.OnPath || actual.Plan.Manager.Shadowed {
		t.Fatal(actual.Plan.Manager)
	}
	if got, err := exec.LookPath("dev-workflows"); err != nil || filepath.Clean(got) != filepath.Join(home, actual.Plan.Manager.Entry) {
		t.Fatal(got, err)
	}
	after := tree(t, home)
	query(t, 0, "setup", "--tool", "codex", "--yes")
	sameTree(t, home, after)
	query(t, 0, "update", "--command-mode", "off")
	if _, err := exec.LookPath("dev-workflows"); err == nil {
		t.Fatal("entry still on PATH")
	}
	query(t, 0, "rollback")
	sameTree(t, home, after)
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestAutoDoesNotCreatePathFoldersChangeProfilesOrTakeOverACommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file permissions and shells")
	}
	for _, tc := range []string{"absent", "writable", "symlink", "same-name", "external", "would-displace", "primary", "off"} {
		t.Run(tc, func(t *testing.T) {
			home := sandbox(t)
			bin := filepath.Join(home, "bin")
			primary := filepath.Join(home, ".local/bin")
			other := t.TempDir()
			paths := []string{bin}
			opts := []string{"install", "--manager-only"}
			if tc != "absent" && tc != "symlink" {
				if err := os.Mkdir(bin, 0700); err != nil {
					t.Fatal(err)
				}
			}
			switch tc {
			case "writable":
				if err := os.Chmod(bin, 0777); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Symlink(other, bin); err != nil {
					t.Fatal(err)
				}
			case "same-name":
				writeLocal(t, home, "bin/dev-workflows", []byte("other"))
			case "external", "would-displace":
				if err := os.WriteFile(filepath.Join(other, "dev-workflows"), []byte("#!/bin/sh\necho should-not-run > ran\n"), 0700); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, other)
				if tc == "would-displace" {
					paths = append([]string{primary}, paths...)
				}
			case "primary":
				if err := os.MkdirAll(primary, 0700); err != nil {
					t.Fatal(err)
				}
				paths = append(paths, primary)
			case "off":
				opts = append(opts, "--command-mode", "off")
			}
			t.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
			before, outside := tree(t, home), tree(t, other)
			r := query(t, 0, opts...)
			m := r.Plan.Manager
			if m.Path != ".dev-workflows/manager/dev-workflows" || (tc == "primary") != (m.Entry != "") || (tc == "primary") != m.OnPath {
				t.Fatal(m)
			}
			if (tc == "external" || tc == "would-displace" || tc == "same-name" || tc == "symlink") && (!m.Shadowed || m.Activation != "" || m.Conflict == "") {
				t.Fatal("unknown command not protected", m)
			}
			out := call(t, 0, "doctor")
			if tc == "primary" {
				if m.Entry != ".local/bin/dev-workflows" {
					t.Fatal(m)
				}
				containsAll(t, out, "dev-workflows doctor")
			} else {
				containsAll(t, out, `"$HOME/.dev-workflows/manager/dev-workflows" doctor`)
			}
			query(t, 0, "uninstall")
			sameTree(t, home, before)
			sameTree(t, other, outside)
			empty(t, ".")
		})
	}
}

func TestOptInCommandIsReversibleAndStopsAtUserEdits(t *testing.T) {
	t.Setenv("ZDOTDIR", "")
	profiles := map[string]string{"bash": ".bashrc", "zsh": ".zshrc"}
	if runtime.GOOS == "windows" {
		profiles = map[string]string{"powershell": "Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1", "pwsh": "Documents/PowerShell/Microsoft.PowerShell_profile.ps1"}
	}
	for mode, path := range profiles {
		t.Run(mode, func(t *testing.T) {
			home := sandbox(t)
			query(t, 0, "install", "--manager-only")
			before := tree(t, home)
			plan := query(t, 0, "update", "--command-mode", mode, "--dry-run")
			if plan.Plan.Manager.Entry != path {
				t.Fatal(plan.Plan.Manager)
			}
			sameTree(t, home, before)
			query(t, 0, "update", "--command-mode", mode)
			snippet := string(readLocal(t, home, path))
			if !strings.Contains(snippet, "dev-workflows") || strings.Contains(snippet, "PATH=") {
				t.Fatal(snippet)
			}
			query(t, 0, "rollback")
			sameTree(t, home, before)
			query(t, 0, "update", "--command-mode", mode)
			writeLocal(t, home, path, []byte(snippet+"# personal change\n"))
			edited := tree(t, home)
			for _, cmd := range []string{"doctor", "uninstall", "update", "rollback"} {
				query(t, 1, cmd)
				sameTree(t, home, edited)
			}
		})
		t.Run(mode+"-exists", func(t *testing.T) {
			home := sandbox(t)
			writeLocal(t, home, path, nil)
			before := tree(t, home)
			query(t, 1, "install", "--manager-only", "--command-mode", mode)
			sameTree(t, home, before)
			out := wizard(t, "c off\ny\n", "--command-mode", mode, "--tool", "codex")
			containsAll(t, out, "已有 ~/"+path, "12/12")
			query(t, 0, "uninstall")
			sameTree(t, home, before)
		})
	}
}
func TestOptInRefusesForeignOrRedirectedProfile(t *testing.T) {
	home := sandbox(t)
	if runtime.GOOS == "windows" {
		query(t, 1, "install", "--manager-only", "--command-mode", "zsh")
		empty(t, home)
		return
	}
	t.Setenv("ZDOTDIR", t.TempDir())
	for _, mode := range []string{"zsh", "pwsh"} {
		query(t, 1, "install", "--manager-only", "--command-mode", mode)
		empty(t, home)
	}
	t.Setenv("ZDOTDIR", "")
	outside := t.TempDir()
	if err := os.Symlink(filepath.Join(outside, "personal"), filepath.Join(home, ".zshrc")); err != nil {
		t.Fatal(err)
	}
	before := tree(t, home)
	query(t, 1, "install", "--manager-only", "--command-mode", "zsh")
	empty(t, outside)
	sameTree(t, home, before)
}

func TestSuggestedCommandsUseWorkingLocations(t *testing.T) {
	home := sandbox(t)
	prefix := `"$HOME/.dev-workflows/manager/dev-workflows" `
	local := "./dev-workflows "
	if runtime.GOOS == "windows" {
		prefix = `& "$HOME\.dev-workflows\manager\dev-workflows.exe" `
		local = `.\dev-workflows.exe `
	}
	for _, f := range []string{".codex/AGENTS.md", ".claude/rules/dev-workflows.md"} {
		writeLocal(t, home, f, []byte("keep"))
	}
	list := call(t, 0, "list")
	containsAll(t, list, "把本次命令中的 list 换成 doctor", "任意目录运行 dev-workflows doctor", local+"doctor")
	if strings.Contains(list, "请在解压目录运行") {
		t.Fatal("list must not require the unpacked directory")
	}
	containsAll(t, call(t, 0, "setup", "--tool", "codex", "--dry-run"), local+"guidance")
	query(t, 0, "setup", "--tool", "cursor", "--yes")
	out := call(t, 0, "setup", "--tool", "codex", "--tool", "claude-code", "--yes")
	if strings.Count(out, prefix+"guidance") != 2 {
		t.Fatal(out)
	}
	for _, out := range []string{out, call(t, 0, "doctor")} {
		containsAll(t, out, prefix+"guidance", prefix+"doctor", prefix+"optimize --dry-run")
		for _, wrong := range []string{"运行 dev-workflows guidance", "运行 optimize --dry-run"} {
			if strings.Contains(out, wrong) {
				t.Fatal("bare advice", out)
			}
		}
	}
	if err := os.Remove(filepath.Join(home, ".codex/AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	containsAll(t, call(t, 0, "doctor"), prefix+"update --tool codex --guidance auto --dry-run")
	t.Setenv("PATH", filepath.Join(home, ".dev-workflows/bin"))
	containsAll(t, call(t, 0, "doctor"), "dev-workflows guidance", "dev-workflows optimize --dry-run")
	t.Setenv("PATH", t.TempDir())
	writeLocal(t, home, standaloneProgress, []byte("local edit"))
	containsAll(t, call(t, 1, "install", "--tool", "cursor"), local+"update --dry-run")
}

func TestRelativePathEntryCannotBeDisplaced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH")
	}
	home := sandbox(t)
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("dev-workflows", []byte("keep"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":.")
	r := query(t, 0, "install", "--manager-only", "--dry-run")
	if !r.Plan.Manager.Shadowed || r.Plan.Manager.Entry != "" {
		t.Fatal(r.Plan.Manager)
	}
	t.Setenv("PATH", filepath.Join(home, ".local/bin")+":.")
	r = query(t, 0, "install", "--manager-only")
	if !r.Plan.Manager.Shadowed || r.Plan.Manager.Activation != "" {
		t.Fatal(r.Plan.Manager)
	}
	if _, err := os.Lstat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	query(t, 0, "uninstall")
	empty(t, bin)
	if data, err := os.ReadFile("dev-workflows"); err != nil || string(data) != "keep" {
		t.Fatal(err)
	}
}
