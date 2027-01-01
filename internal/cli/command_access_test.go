package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCommandAccessDoesNotRunUnverifiedPrograms(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--manager-only")
	r := query(t, 0, "doctor")
	if r.Access == nil || r.Access.Lookup != "missing" || r.Access.Child != "not-run" || r.Access.NewTerminal != "unverified" || r.Access.IDE != "unverified" {
		t.Fatalf("bad command scope %+v", r.Access)
	}
	original := tree(t, home)
	r = query(t, 1, "doctor", "--check-command")
	if r.Access.Child != "not-run" || r.Status != "installed" || !strings.Contains(r.Error, "无需重装") {
		t.Fatal(r)
	}
	query(t, 2, "setup", "--check-command", "--yes")
	sameTree(t, home, original)
	personal := t.TempDir()
	name, script := "dev-workflows", "#!/bin/sh\necho invoked > sentinel\n"
	if runtime.GOOS == "windows" {
		name, script = "dev-workflows.cmd", "@echo invoked > sentinel\r\n"
		t.Setenv("PATHEXT", ".EXE;.CMD")
	}
	if err := os.WriteFile(filepath.Join(personal, name), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	primary := filepath.Join(home, ".dev-workflows", "manager")
	t.Setenv("PATH", personal+string(os.PathListSeparator)+primary)
	r = query(t, 1, "doctor", "--check-command")
	if r.Access.Lookup != "conflict" || r.Access.Child != "not-run" {
		t.Fatal(r.Access)
	}
	empty(t, ".")
	sameTree(t, home, original)
	for _, dir := range []string{primary, filepath.Join(home, ".dev-workflows", "bin")} {
		t.Setenv("PATH", dir)
		r = query(t, 0, "doctor")
		if r.Access.Lookup != "available" || r.Access.Path == "" || r.Access.Child != "not-run" || !strings.HasPrefix(filepath.Join(home, r.Access.Path), dir+string(os.PathSeparator)) {
			t.Fatal(r.Access)
		}
	}
	sameTree(t, home, original)
}

func TestCommandDirectoryCandidatesAreOptIn(t *testing.T) {
	for mode, dir := range map[string]string{"tools-bin": "tools/bin", "scripts-bin": "scripts/bin", "commands": "commands"} {
		t.Run(mode, func(t *testing.T) {
			home := sandbox(t)
			target := filepath.Join(home, dir)
			t.Setenv("PATH", target)
			t.Setenv("PATHEXT", ".EXE;.CMD")
			query(t, 1, "install", "--manager-only", "--command-mode", mode)
			empty(t, home)
			if err := os.MkdirAll(target, 0700); err != nil {
				t.Fatal(err)
			}
			before := tree(t, home)
			m := query(t, 0, "install", "--manager-only", "--dry-run").Plan.Manager
			if m.Entry != "" || len(m.Candidates) != 1 || m.Candidates[0].Mode != mode || m.Candidates[0].Dir != dir {
				t.Fatal(m)
			}
			sameTree(t, home, before)
			m = query(t, 0, "install", "--manager-only", "--command-mode", mode).Plan.Manager
			if !m.OnPath || m.Resolved != m.Entry || m.Mode != mode {
				t.Fatal(m)
			}
			if runtime.GOOS == "windows" && filepath.Ext(m.Entry) != ".exe" {
				t.Fatal("missing native entry")
			}
			registered := tree(t, home)
			query(t, 0, "update", "--command-mode", "auto")
			if _, err := os.Stat(filepath.Join(home, m.Entry)); !os.IsNotExist(err) {
				t.Fatalf("explicit entry remains %v", err)
			}
			query(t, 0, "rollback")
			sameTree(t, home, registered)
			query(t, 0, "uninstall")
			sameTree(t, home, before)
		})
	}
}

func TestCommandDirsRejectProjectsAndForeignContents(t *testing.T) {
	for _, mark := range []string{"tools/.git", "tools/pyvenv.cfg", "tools/bin/go.mod", "tools/bin/package.json", "tools/conda-meta", "tools/.venv"} {
		t.Run(mark, func(t *testing.T) {
			home := sandbox(t)
			target := filepath.Join(home, "tools/bin")
			if err := os.MkdirAll(target, 0700); err != nil {
				t.Fatal(err)
			}
			writeLocal(t, home, mark, []byte("personal"))
			t.Setenv("PATH", target)
			before := tree(t, home)
			m := query(t, 0, "install", "--manager-only", "--dry-run").Plan.Manager
			if len(m.Candidates) != 0 {
				t.Fatal(m)
			}
			query(t, 1, "install", "--manager-only", "--command-mode", "tools-bin")
			sameTree(t, home, before)
		})
	}
	home := sandbox(t)
	writeLocal(t, home, ".dev-workflows/bin/personal", []byte("mine"))
	before := tree(t, home)
	query(t, 1, "install", "--manager-only")
	sameTree(t, home, before)
	query(t, 0, "install", "--manager-only", "--command-mode", "off")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestCommandSetupCanRecoverFromExistingProfile(t *testing.T) {
	home := sandbox(t)
	t.Setenv("ZDOTDIR", "")
	profile, mode := ".zshrc", "zsh"
	if runtime.GOOS == "windows" {
		profile, mode = "Documents/PowerShell/Microsoft.PowerShell_profile.ps1", "pwsh"
	}
	writeLocal(t, home, profile, []byte("keep personal settings\n"))
	before := tree(t, home)
	out := wizard(t, "c "+mode+"\nc auto\ny\n", "--tool", "codex")
	containsAll(t, out, "已有 ~/"+profile, "c auto", "c off", "q 取消", "12/12")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestSystemdEnvironmentIsSeparateAndOptIn(t *testing.T) {
	home := sandbox(t)
	if runtime.GOOS != "linux" {
		query(t, 1, "install", "--manager-only", "--command-mode", "environment")
		empty(t, home)
		return
	}
	opts := []string{"install", "--manager-only", "--command-mode", "environment"}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "custom"))
	query(t, 1, opts...)
	empty(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	name := ".config/environment.d/90-dev-workflows.conf"
	writeLocal(t, home, ".config/environment.d/10-existing.conf", []byte("FOO=keep\n"))
	before := tree(t, home)
	query(t, 0, append(opts, "--dry-run")...)
	sameTree(t, home, before)
	query(t, 0, opts...)
	if !strings.Contains(string(readLocal(t, home, name)), `PATH=${PATH:+${PATH}:}${HOME}/.dev-workflows/bin`) {
		t.Fatal("unscoped PATH")
	}
	installed := tree(t, home)
	query(t, 0, "update", "--command-mode", "off")
	query(t, 0, "rollback")
	sameTree(t, home, installed)
	query(t, 0, "uninstall")
	sameTree(t, home, before)
	writeLocal(t, home, name, []byte("personal\n"))
	personal := tree(t, home)
	query(t, 1, opts...)
	sameTree(t, home, personal)
}

// The installer copies the current executable. Under "go test" that is this
// test binary. Route only the exact child probe to the CLI, never recurse.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "version" && os.Args[2] == "--json" {
		switch os.Getenv("DW_TEST_VERSION_PROBE") {
		case "valid":
			os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
		case "wrong-version":
			_, _ = os.Stdout.WriteString(`{"command":"version","version":"0.0.0"}`)
			os.Exit(0)
		default:
			os.Exit(3)
		}
	}
	os.Exit(m.Run())
}

func TestCommandCheckRequiresAWorkingChildOfTheSameVersion(t *testing.T) {
	home := sandbox(t)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	if err := os.Mkdir(filepath.Join(home, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(home, "bin"))
	installed := query(t, 0, "install", "--manager-only")
	// A cross-architecture runtime can create its own cache at first
	// process launch. Sample the full tree after a baseline version call.
	t.Setenv("DW_TEST_VERSION_PROBE", "valid")
	manager := filepath.Join(home, installed.Plan.Manager.Path)
	if err := exec.Command(manager, "version", "--json").Run(); err != nil {
		t.Fatal(err)
	}
	original := tree(t, home)
	for _, d := range []string{".dev-workflows/manager", ".dev-workflows/bin", "bin"} {
		t.Setenv("PATH", filepath.Join(home, d))
		r := query(t, 0, "doctor", "--check-command")
		if r.Access.Lookup != "available" || r.Access.Child != "passed" || r.Access.IDE != "unverified" {
			t.Fatal(d, r.Access)
		}
	}
	for _, mode := range []string{"wrong-version", "error"} {
		t.Setenv("DW_TEST_VERSION_PROBE", mode)
		r := query(t, 1, "doctor", "--check-command")
		if r.Access.Lookup != "available" || r.Access.Child != "failed" || r.Status != "installed" {
			t.Fatal(r.Access)
		}
	}
	sameTree(t, home, original)
	empty(t, ".")
}
