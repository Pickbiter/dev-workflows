package install

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestNeverHideExistingLoginFileEvenAfterPreview(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Bash profiles")
	}
	for _, name := range []string{".bash_login", ".profile"} {
		for _, op := range []string{"install", "rollback", "recover"} {
			t.Run(name+"/"+op, func(t *testing.T) {
				home, c := lifecycleFixture(t)
				req := Request{Command: "install", ManagerOnly: true, CommandMode: "bash"}
				if op != "install" {
					runPlan(t, home, c, req)
					req = Request{Command: "update", CommandMode: "temporary"}
					if op == "recover" {
						plan := Prepare(home, c, req)
						interrupt(t, home, plan, len(plan.batch.steps))
					} else {
						runPlan(t, home, c, req)
					}
					req = Request{Command: op}
				}
				p := Prepare(home, c, req)
				if p.Conflicts != 0 {
					t.Fatal(p.Problems)
				}
				put(t, home, name, "personal")
				before := snapshot(t, home)
				if err := p.Apply(home); err == nil {
					t.Fatal("login precedence changed after preview")
				}
				unchanged(t, home, before)
				if op == "install" {
					plan := runPlan(t, home, c, req)
					if len(plan.Manager.Entries) != 1 || plan.Manager.Entry != ".bashrc" || len(plan.Manager.Notices) != 1 {
						t.Fatal(plan.Manager)
					}
					runPlan(t, home, c, Request{Command: "uninstall"})
					unchanged(t, home, before)
				}
			})
		}
	}
}

func TestMultipleModesRecoverAsOneTransaction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix login files")
	}
	home, c := lifecycleFixture(t)
	t.Setenv("ZDOTDIR", home.Name())
	t.Setenv("PATH", filepath.Join(home.Name(), "bin"))
	if err := home.Mkdir("bin", 0700); err != nil {
		t.Fatal(err)
	}
	runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
	before := snapshot(t, home)
	req := Request{Command: "update", CommandMode: "zsh,zsh-login,bash"}
	plan := Prepare(home, c, req)
	if len(plan.Manager.Entries) != 5 || plan.Removed != 0 {
		t.Fatal(plan.Manager)
	}
	for i := 1; i <= len(plan.batch.steps); i++ {
		interrupt(t, home, plan, i)
		runPlan(t, home, c, Request{Command: "recover"})
		unchanged(t, home, before)
	}
	runPlan(t, home, c, req)
	raw, err := home.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	s, err := readState(c, raw)
	if err != nil || !slices.Equal(s.modes(), []string{"bin", "zsh", "zsh-login", "bash", "bash-login"}) {
		t.Fatal(s, err)
	}
	for _, extra := range []string{"bin", "off", "zsh", "recommended", "auto", "../x", "temporary", ""} {
		bad := s
		bad.ExtraModes = []string{"zsh", extra}
		if _, err := readState(c, encode(bad)); err == nil {
			t.Fatal("invalid extra mode", extra)
		}
	}
	s.Version = "0.1.6"
	if _, err := readState(c, encode(s)); err == nil {
		t.Fatal("unknown extra field in old state")
	}
	s.ExtraModes = nil
	s.CommandMode = "bash-login"
	if _, err := readState(c, encode(s)); err == nil {
		t.Fatal("legacy cannot claim login file")
	}
	runPlan(t, home, c, Request{Command: "rollback"})
	unchanged(t, home, before)
}

func TestRecommendAvoidsRedirectedAndUntrustedProfiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell startup")
	}
	home, c := lifecycleFixture(t)
	outside := t.TempDir()
	t.Setenv("ZDOTDIR", outside)
	t.Setenv("XDG_CONFIG_HOME", outside)
	t.Setenv("PATH", "/bin:/usr/bin")
	if err := home.Symlink(filepath.Join(outside, "rc"), ".bashrc"); err != nil {
		t.Fatal(err)
	}
	put(t, home, ".profile", "untouched")
	p := Prepare(home, c, Request{Command: "install", ManagerOnly: true, CommandMode: "recommended"})
	if p.Conflicts != 0 || len(p.Manager.Entries) != 0 {
		t.Fatal(p.Manager, p.Problems)
	}
	for _, mode := range []string{"zsh", "zsh-login", "bash", "bash-login"} {
		p := Prepare(home, c, Request{Command: "install", ManagerOnly: true, CommandMode: mode})
		if p.Conflicts == 0 || p.Apply(home) == nil {
			t.Fatal(mode)
		}
	}
	if files, err := os.ReadDir(outside); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

func TestLinuxStartupAndServicesCoexist(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux environment.d")
	}
	home, c := lifecycleFixture(t)
	t.Setenv("XDG_CONFIG_HOME", "")
	put(t, home, ".config/environment.d/10-user.conf", "PERSONAL=1")
	original := snapshot(t, home)
	r := runPlan(t, home, c, Request{Command: "install", ManagerOnly: true, CommandMode: "bash,environment"})
	if len(r.Manager.Entries) != 3 {
		t.Fatal(r.Manager)
	}
	before := snapshot(t, home)
	runPlan(t, home, c, Request{Command: "update", CommandMode: "off"})
	runPlan(t, home, c, Request{Command: "rollback"})
	unchanged(t, home, before)
	runPlan(t, home, c, Request{Command: "uninstall"})
	unchanged(t, home, original)
}
