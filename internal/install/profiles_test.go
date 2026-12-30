package install

import (
	"os"
	"path/filepath"
	"testing"

	"dev-workflows/internal/adapters"
)

func TestBoundProfileRecoveryAndRecheck(t *testing.T) {
	for _, kind := range []string{"env", "link", "interrupted", "new-guidance", "interrupted-uninstall"} {
		t.Run(kind, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			put(t, home, "profiles/claude/settings.json", "personal")
			dir := filepath.Join(home.Name(), "profiles", "claude")
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			req := Request{Command: "install", Tools: []Tool{adapters.Claude}, Packs: []string{"core"}, ProfileMode: "custom"}
			if kind == "interrupted-uninstall" {
				runPlan(t, home, c, req)
				req = Request{Command: "uninstall"}
			}
			p := Prepare(home, c, req)
			if p.Conflicts > 0 {
				t.Fatal(p.Problems)
			}
			switch kind {
			case "env":
				t.Setenv("CLAUDE_CONFIG_DIR", "")
			case "link":
				if err := home.Rename("profiles/claude", "profiles/original"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("original", dir); err != nil {
					t.Skip(err)
				}
			case "new-guidance":
				put(t, home, "profiles/claude/rules/dev-workflows.md", "personal")
			default:
				before := snapshot(t, home)
				interrupt(t, home, p, len(p.batch.steps))
				partial := snapshot(t, home)
				t.Setenv("CLAUDE_CONFIG_DIR", "")
				failed := Prepare(home, c, Request{Command: "recover"})
				if failed.Conflicts == 0 || failed.Apply(home) == nil {
					t.Fatal("replayed with wrong profile")
				}
				unchanged(t, home, partial)
				t.Setenv("CLAUDE_CONFIG_DIR", dir)
				runPlan(t, home, c, Request{Command: "recover"})
				unchanged(t, home, before)
				return
			}
			before := snapshot(t, home)
			if p.Apply(home) == nil {
				t.Fatal("changed profile used")
			}
			unchanged(t, home, before)
		})
	}
}

func TestActivationRequiresOwnershipAndOriginalContent(t *testing.T) {
	home, c := lifecycleFixture(t)
	f := activation()
	put(t, home, f.name, string(f.data))
	before := snapshot(t, home)
	install := Request{Command: "install", ManagerOnly: true}
	if p := Prepare(home, c, install); p.Conflicts == 0 || p.Apply(home) == nil {
		t.Fatal("unowned script claimed")
	}
	unchanged(t, home, before)
	if err := home.Remove(f.name); err != nil {
		t.Fatal(err)
	}
	runPlan(t, home, c, install)
	put(t, home, f.name, "user edit")
	changed := snapshot(t, home)
	for _, cmd := range []string{"doctor", "update", "uninstall", "optimize"} {
		p := Prepare(home, c, Request{Command: cmd})
		if p.Conflicts == 0 || p.Apply(home) == nil {
			t.Fatal(cmd)
		}
		unchanged(t, home, changed)
	}
}
