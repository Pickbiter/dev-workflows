package install

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInactiveCommandAppearingAfterPreviewStopsAllChanges(t *testing.T) {
	for _, where := range []string{"bin", ".local/bin", "tools/bin", "commands"} {
		t.Run(where, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			p := Prepare(home, c, Request{Command: "install", ManagerOnly: true, IDELauncher: "all"})
			if p.Conflicts != 0 || p.Manager.Activation == "" {
				t.Fatal(p.Problems)
			}
			put(t, home, commandName(where), "new personal command")
			before := snapshot(t, home)
			if err := p.Apply(home); err == nil {
				t.Fatal("late inactive command missed")
			}
			unchanged(t, home, before)
		})
	}
}

func TestRestoreRechecksInactiveCommandsAndMissingPersonalDirs(t *testing.T) {
	for _, op := range []string{"rollback", "recover", "removed-directory"} {
		t.Run(op, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			if err := home.Mkdir("bin", 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Join(home.Name(), "bin"))
			t.Setenv("PATHEXT", ".EXE;.CMD")
			runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
			original := snapshot(t, home)
			disable := Request{Command: "update", CommandMode: "off"}
			if op == "recover" {
				p := Prepare(home, c, disable)
				interrupt(t, home, p, len(p.batch.steps))
			} else {
				runPlan(t, home, c, disable)
			}
			if op == "removed-directory" {
				if err := home.Remove("bin"); err != nil {
					t.Fatal(err)
				}
				before := snapshot(t, home)
				p := Prepare(home, c, Request{Command: "rollback"})
				if p.Conflicts == 0 || p.Apply(home) == nil {
					t.Fatal("recreated user directory")
				}
				unchanged(t, home, before)
				return
			}
			preview := Prepare(home, c, Request{Command: op})
			if preview.Conflicts != 0 {
				t.Fatal(preview.Problems)
			}
			put(t, home, commandName("commands"), "personal")
			before := snapshot(t, home)
			if preview.Apply(home) == nil {
				t.Fatal("restored after name conflict")
			}
			unchanged(t, home, before)
			if p := Prepare(home, c, Request{Command: op}); p.Conflicts == 0 || p.Apply(home) == nil {
				t.Fatal("accepted conflicting restore")
			}
			unchanged(t, home, before)
			if err := home.Remove(commandName("commands")); err != nil {
				t.Fatal(err)
			}
			if err := home.Remove("commands"); err != nil {
				t.Fatal(err)
			}
			runPlan(t, home, c, Request{Command: op})
			unchanged(t, home, original)
		})
	}
}

func TestExistingEntriesRemainProtectedWhenAnotherNameAppearsLater(t *testing.T) {
	home, c := lifecycleFixture(t)
	if err := home.MkdirAll(".local/bin", 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(home.Name(), ".local/bin"))
	t.Setenv("PATHEXT", ".EXE;.CMD")
	runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
	put(t, home, commandName("bin"), "mine")
	before := snapshot(t, home)
	p := Prepare(home, c, Request{Command: "doctor"})
	if p.Conflicts != 0 || !p.Manager.Shadowed || p.Manager.OnPath {
		t.Fatal(p.Manager, p.Problems)
	}
	if _, _, err := p.ChildEntry(home); err == nil {
		t.Fatal("command conflict ignored")
	}
	p = Prepare(home, c, Request{Command: "update", IDELauncher: "all"})
	if p.Conflicts == 0 || p.Apply(home) == nil {
		t.Fatal("created IDE launchers despite conflict")
	}
	unchanged(t, home, before)
	runPlan(t, home, c, Request{Command: "uninstall"})
	if raw, err := home.ReadFile(commandName("bin")); err != nil || string(raw) != "mine" {
		t.Fatal(err)
	}
}

func TestPrivateManagerOnCustomPathCannotDisplaceAnotherName(t *testing.T) {
	home, c := lifecycleFixture(t)
	t.Setenv("PATH", filepath.Join(home.Name(), baseDir, "manager"))
	put(t, home, commandName("bin"), "personal")
	before := snapshot(t, home)
	p := Prepare(home, c, Request{Command: "install", CommandMode: "off", ManagerOnly: true})
	if p.Conflicts == 0 || p.Apply(home) == nil {
		t.Fatal("private directory already public")
	}
	unchanged(t, home, before)
}

func TestDanglingPersonalProgramAndSymlinkedLaunchers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix symlinks")
	}
	for _, test := range []string{"dangling", "launcher-link", "manager-link"} {
		t.Run(test, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			other := t.TempDir()
			name := map[string]string{"dangling": "bin/dev-workflows", "launcher-link": baseDir + "/launchers", "manager-link": baseDir + "/manager"}[test]
			if err := home.MkdirAll(filepath.Dir(name), 0700); err != nil {
				t.Fatal(err)
			}
			target := other
			if test == "dangling" {
				target = filepath.Join(other, "unknown")
			}
			if err := os.Symlink(target, filepath.Join(home.Name(), name)); err != nil {
				t.Fatal(err)
			}
			req := Request{Command: "install", ManagerOnly: true, IDELauncher: "all"}
			p := Prepare(home, c, req)
			if p.Conflicts == 0 || p.Apply(home) == nil {
				t.Fatal("unexpected install", p.Manager)
			}
			if test == "dangling" {
				req.IDELauncher = ""
				p = runPlan(t, home, c, req)
				if !p.Manager.Shadowed || p.Manager.Activation != "" {
					t.Fatal(p.Manager)
				}
				runPlan(t, home, c, Request{Command: "uninstall"})
			}
			if got, err := os.Readlink(filepath.Join(home.Name(), name)); err != nil || got != target {
				t.Fatal(got, err)
			}
			if entries, err := os.ReadDir(other); err != nil || len(entries) > 0 {
				t.Fatal(entries, err)
			}
		})
	}
}
