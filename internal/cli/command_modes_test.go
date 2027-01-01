package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func unixProfile(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix startup files")
	}
	home := sandbox(t)
	t.Setenv("ZDOTDIR", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	return home
}

// Cross-architecture runtimes can create their own caches on the first
// child invocation. Take the file baseline only after that invocation.
func primeVersionProbe(t *testing.T) {
	t.Helper()
	t.Setenv("DW_TEST_VERSION_PROBE", "valid")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = exec.Command(self, "version", "--json").Run(); err != nil {
		t.Fatal(err)
	}
}

func TestRecommendedWizardAndExplicitTemporary(t *testing.T) {
	for _, option := range []string{"recommended", "temporary", "off"} {
		t.Run(option, func(t *testing.T) {
			home := unixProfile(t)
			if _, err := os.Stat("/bin/bash"); err != nil {
				t.Skip("Bash unavailable")
			}
			before := tree(t, home)
			out := wizard(t, "d\nq\n", "--tool", "codex")
			containsAll(t, out, "c 1 推荐安装", "c 2 仅临时", "c 3 仅管理器", "~/.bashrc", "~/.bash_profile", "已取消")
			sameTree(t, home, before)
			input := map[string]string{"recommended": "y\n", "temporary": "c 2\ny\n", "off": "c 3\ny\n"}[option]
			preview := query(t, 0, "setup", "--tool", "codex", "--command-mode", option, "--dry-run")
			sameTree(t, home, before)
			out = wizard(t, input, "--tool", "codex")
			containsAll(t, out, "12/12")
			m := query(t, 0, "doctor").Plan.Manager
			if (m.Activation == "") != (option == "off") {
				t.Fatal(m)
			}
			for _, entry := range preview.Plan.Manager.Entries {
				if _, err := os.Stat(filepath.Join(home, entry.Path)); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range []string{".bashrc", ".bash_profile"} {
				if _, err := os.Stat(filepath.Join(home, f)); (err == nil) != (option == "recommended") {
					t.Fatal(option, err)
				}
			}
			prev := tree(t, home)
			wizard(t, "y\n", "--tool", "codex")
			sameTree(t, home, prev)
			query(t, 0, "uninstall")
			sameTree(t, home, before)
		})
	}
}

func TestNoModeCreatesMissingPersonalBinDirectories(t *testing.T) {
	for _, mode := range []string{"auto", "recommended", "temporary", "off"} {
		t.Run(mode, func(t *testing.T) {
			home := sandbox(t)
			t.Setenv("PATH", strings.Join([]string{filepath.Join(home, ".local/bin"), filepath.Join(home, "bin")}, string(os.PathListSeparator)))
			t.Setenv("PATHEXT", ".EXE;.CMD")
			before := tree(t, home)
			opts := []string{"setup", "--tool", "codex", "--command-mode", mode}
			preview := query(t, 0, append(opts, "--dry-run")...)
			sameTree(t, home, before)
			applied := query(t, 0, append(opts, "--yes")...)
			for _, r := range []result{preview, applied} {
				if m := r.Plan.Manager; m.OnPath || m.Mode == "bin" || m.Mode == "local-bin" {
					t.Fatal(m)
				}
			}
			for _, name := range []string{".local", "bin"} {
				if _, err := os.Lstat(filepath.Join(home, name)); !os.IsNotExist(err) {
					t.Fatal(name, err)
				}
			}
			query(t, 0, "uninstall")
			sameTree(t, home, before)
		})
	}
}

func TestBashSwitchKeepsBinAndReversibleEntries(t *testing.T) {
	home := unixProfile(t)
	if err := os.Mkdir(filepath.Join(home, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(home, "bin")+":"+os.Getenv("PATH"))
	primeVersionProbe(t)
	initial := tree(t, home)
	query(t, 0, "install", "--manager-only")
	single := tree(t, home)
	r := query(t, 0, "update", "--command-mode", "bash", "--command-mode", "zsh", "--dry-run")
	if r.Plan.Removed != 0 || len(r.Plan.Manager.Entries) != 4 {
		t.Fatal(r.Plan.Manager)
	}
	sameTree(t, home, single)
	query(t, 0, "update", "--command-mode", "bash,zsh")
	multi := tree(t, home)
	r = query(t, 0, "doctor", "--check-command")
	if r.Access.Path != "bin/dev-workflows" || r.Access.Child != "passed" || len(r.Plan.Manager.Entries) != 4 {
		t.Fatal(r.Access)
	}
	query(t, 1, "doctor", "--check-command", "--shell-path", filepath.Join(home, ".local/bin/dev-workflows"))
	query(t, 2, "doctor", "--shell-path", "untrusted")
	query(t, 0, "doctor", "--check-command", "--shell-path", filepath.Join(home, "bin/dev-workflows"))
	query(t, 0, "update", "--command-mode", "zsh,bash,bash")
	sameTree(t, home, multi)
	query(t, 0, "rollback")
	sameTree(t, home, single)
	query(t, 0, "update", "--command-mode", "bash,zsh")
	query(t, 0, "update", "--command-mode", "temporary")
	m := query(t, 0, "doctor").Plan.Manager
	if len(m.Entries) != 0 || m.OnPath || m.Activation == "" {
		t.Fatal(m)
	}
	query(t, 0, "rollback")
	for _, f := range []string{"bin/dev-workflows", ".zshrc", ".bashrc", ".bash_profile"} {
		if _, err := os.Stat(filepath.Join(home, f)); err != nil {
			t.Fatal(err)
		}
	}
	query(t, 0, "uninstall")
	sameTree(t, home, initial)
}

func TestRecommendedHonorsPersonalFilesAndLoginPrecedence(t *testing.T) {
	for _, file := range []string{".profile", ".bash_login", ".bash_profile"} {
		t.Run(file, func(t *testing.T) {
			home := unixProfile(t)
			writeLocal(t, home, file, []byte("# personal\n"))
			writeLocal(t, home, ".zshrc", []byte("touch never-run\n"))
			original := tree(t, home)
			r := query(t, 0, "setup", "--tool", "codex", "--command-mode", "recommended", "--yes")
			for _, e := range r.Plan.Manager.Entries {
				if slices.Contains([]string{".bash_profile", ".zshrc"}, e.Path) {
					t.Fatal(e)
				}
			}
			if string(readLocal(t, home, file)) != "# personal\n" {
				t.Fatal("login changed")
			}
			query(t, 1, "update", "--command-mode", "bash-login")
			query(t, 0, "uninstall")
			sameTree(t, home, original)
			empty(t, ".")
		})
	}
}

func TestAdditionalModePreservesExistingEntriesAndRejectsMixedResets(t *testing.T) {
	home := unixProfile(t)
	t.Setenv("PATH", filepath.Join(home, "tools/bin")+":/usr/bin:/bin")
	if err := os.MkdirAll(filepath.Join(home, "tools/bin"), 0700); err != nil {
		t.Fatal(err)
	}
	query(t, 0, "install", "--manager-only", "--command-mode", "zsh")
	query(t, 0, "update", "--command-mode", "tools-bin")
	t.Setenv("DW_TEST_VERSION_PROBE", "valid")
	r := query(t, 0, "doctor", "--check-command")
	if r.Access.Path != "tools/bin/dev-workflows" || r.Access.Child != "passed" {
		t.Fatal(r.Access)
	}
	before := tree(t, home)
	for _, v := range []string{"off,zsh", "auto,tools-bin", "recommended,temporary", "bash,,zsh", "bin", ""} {
		query(t, 2, "update", "--command-mode", v)
	}
	sameTree(t, home, before)
	writeLocal(t, home, "tools/bin/dev-workflows", []byte("user edits\n"))
	before = tree(t, home)
	for _, op := range []string{"update", "rollback", "uninstall", "doctor"} {
		query(t, 1, op)
	}
	sameTree(t, home, before)
}

func TestExecScopedEnvironmentAndLiteralArguments(t *testing.T) {
	home := unixProfile(t)
	query(t, 0, "install", "--manager-only")
	oldPath := os.Getenv("PATH")
	primeVersionProbe(t)
	orig := tree(t, home)
	var output bytes.Buffer
	args := []string{"exec", "--", "/bin/sh", "-c", `read x; printf '%s\n%s\n%s' "$x" "$1" "$PATH"; exit 23`, "probe", "two words; $(touch never-run)"}
	if got := RunWithInput(args, strings.NewReader("hello\n"), &output, &output); got != 23 {
		t.Fatal(output.String(), got)
	}
	expected := "hello\n" + args[6] + "\n" + oldPath + ":" + filepath.Join(home, ".dev-workflows/bin")
	if output.String() != expected || os.Getenv("PATH") != oldPath {
		t.Fatal(output.String())
	}
	containsAll(t, call(t, 0, "exec", "--", "dev-workflows", "version", "--json"), `"version"`)
	queryPath := []string{"exec", "--", "/bin/sh", "-c", `printf '%s' "$PATH"`}
	t.Setenv("PATH", filepath.Join(home, ".dev-workflows/bin")+":"+oldPath)
	if got := call(t, 0, queryPath...); got != os.Getenv("PATH") {
		t.Fatal(got)
	}
	t.Setenv("PATH", oldPath)
	for _, v := range [][]string{{"exec"}, {"exec", "--"}, {"exec", "echo", "bad"}} {
		call(t, 2, v...)
	}
	sameTree(t, home, orig)
	query(t, 0, "update", "--command-mode", "off")
	call(t, 1, "exec", "--", "/usr/bin/touch", "never-run")
	query(t, 0, "uninstall")
	call(t, 1, "exec", "--", "/usr/bin/touch", "never-run")
	empty(t, ".")
}

func TestExecWillNotDisplaceOrRunUnverifiedCommands(t *testing.T) {
	home := unixProfile(t)
	query(t, 0, "install", "--manager-only")
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "dev-workflows"), []byte("#!/bin/sh\ntouch sentinel\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", other+":"+os.Getenv("PATH"))
	call(t, 1, "exec", "--", "/usr/bin/touch", "never-run")
	t.Setenv("PATH", "/usr/bin:/bin")
	writeLocal(t, home, ".dev-workflows/bin/user-file", []byte("personal"))
	call(t, 1, "exec", "--", "/usr/bin/touch", "never-run")
	empty(t, ".")
}
