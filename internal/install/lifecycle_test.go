package install

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

func lifecycleFixture(t *testing.T) (*os.Root, skills.Catalog) {
	t.Helper()
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("PATH", t.TempDir())
	return fixture(t)
}

func runPlan(t *testing.T, home *os.Root, c skills.Catalog, req Request) Plan {
	t.Helper()
	p := Prepare(home, c, req)
	if p.Conflicts != 0 {
		t.Fatalf("%s plan failed %v", req.Command, p.Problems)
	}
	if err := p.Apply(home); err != nil {
		t.Fatalf("%s commit failed %v", req.Command, err)
	}
	return p
}

func unchanged(t *testing.T, home *os.Root, before map[string]string) {
	t.Helper()
	after := snapshot(t, home)
	if !reflect.DeepEqual(before, after) {
		for k, v := range before {
			if after[k] != v {
				t.Errorf("changed or removed %s", k)
			}
		}
		for k := range after {
			if _, ok := before[k]; !ok {
				t.Errorf("added %s", k)
			}
		}
		t.FailNow()
	}
}

func legacyInstall(t *testing.T, home *os.Root, c skills.Catalog, tools []Tool, packs []string) {
	t.Helper()
	c.Version = "0.1.2"
	if err := Build(home, c, tools, packs).Apply(home); err != nil {
		t.Fatal(err)
	}
}

func TestReleasePinsMatchPriorLayout(t *testing.T) {
	_, c := lifecycleFixture(t)
	if !reflect.DeepEqual(legacy["0.1.0"], legacy["0.1.1"]) {
		t.Fatal("0.1.0 must share 0.1.1's pins")
	}
	for _, version := range []string{"0.1.0", "0.1.1", "0.1.2"} {
		if len(legacy[version]) != 24 {
			t.Fatal(version)
		}
		for _, s := range c.Skills {
			for name, raw := range map[string][]byte{s.Name + "/SKILL.md": s.Body, s.Name + "/agents/openai.yaml": s.CodexUI()} {
				value := legacy[version][name]
				if len(value) != 64 || (version == "0.1.2" && value != digest(raw)) {
					t.Fatal(version, name)
				}
			}
		}
	}
}

func TestScopedUpgradeClosesSharedEdgesAndKeepsOtherVersions(t *testing.T) {
	for _, which := range []Tool{adapters.Cursor, adapters.Claude} {
		t.Run(string(which), func(t *testing.T) {
			home, c := lifecycleFixture(t)
			legacyInstall(t, home, c, []Tool{adapters.Claude, adapters.Cursor}, []string{"quality", "product"})
			legacyInstall(t, home, c, []Tool{adapters.Codex}, []string{"quality", "design"})
			before := snapshot(t, home)
			req := Request{Command: "update", Tools: []Tool{which}, Packs: []string{"quality"}}
			p := runPlan(t, home, c, req)
			if len(p.Entries) != 2 || p.Updated != 2 || p.Checkpoint != "save" {
				t.Fatal("incorrect dependency selection")
			}
			for _, g := range p.Guidance {
				if g.Status != "off" {
					t.Fatal("changed existing preferences", g)
				}
			}
			if len(p.Guidance) != 1 || p.Guidance[0].Tool != which {
				t.Fatal("guidance selection expanded to another client")
			}
			check := Prepare(home, c, Request{Command: "doctor", Tools: adapters.Tools})
			if check.Conflicts != 0 || check.Count != 0 || len(check.Entries) != 9 {
				for _, e := range check.Entries {
					t.Log(e.Tool, e.Pack, e.State, e.Source, e.ReceiptVersion, e.Problem)
				}
				t.Fatal("mixed installation unhealthy", check.Conflicts, check.Count, len(check.Entries), check.Problems)
			}
			for _, e := range check.Entries {
				want := "0.1.2"
				if e.Pack == "quality" && e.Tool != adapters.Codex {
					want = c.Version
				}
				if e.ReceiptVersion != want {
					t.Fatalf("wrong version for %s %s", e.Tool, e.Pack)
				}
				if e.Tool == adapters.Cursor && e.Source != adapters.Claude {
					t.Fatal("provider switched")
				}
			}
			latest := snapshot(t, home)
			if q := runPlan(t, home, c, req); len(q.Changes) != 0 {
				t.Fatal("repeated update not a no-op")
			}
			unchanged(t, home, latest)
			runPlan(t, home, c, Request{Command: "rollback"})
			unchanged(t, home, before)
		})
	}
}

func TestForgedLocalReceiptCannotAuthorizeReplacement(t *testing.T) {
	home, c := lifecycleFixture(t)
	legacyInstall(t, home, c, adapters.Tools, []string{"core"})
	f := ".agents/skills/report-progress/SKILL.md"
	put(t, home, f, "user content\n")
	for _, tool := range []Tool{adapters.Codex, adapters.Cursor} {
		name := marker(tool, "core")
		data, _ := home.ReadFile(name)
		var r receipt
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		r.SHA256[f] = digest([]byte("user content\n"))
		raw, _ := json.MarshalIndent(r, "", "  ")
		put(t, home, name, string(raw)+"\n")
	}
	before := snapshot(t, home)
	for _, op := range []string{"update", "uninstall", "doctor"} {
		p := Prepare(home, c, Request{Command: op, Tools: adapters.Tools})
		if p.Conflicts == 0 || p.Apply(home) == nil {
			t.Fatal(op, "accepted forged receipt")
		}
		unchanged(t, home, before)
	}
}

func TestCommitRechecksAndCancelsTheEntireBatch(t *testing.T) {
	for _, mode := range []string{"edited-before", "late-alias", "override", "locked", "wrong-root"} {
		t.Run(mode, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			legacyInstall(t, home, c, adapters.Tools, []string{"product"})
			p := Prepare(home, c, Request{Command: "update", Tools: adapters.Tools, Guidance: "auto"})
			if p.Conflicts > 0 {
				t.Fatal(p.Problems)
			}
			dest := home
			switch mode {
			case "edited-before":
				put(t, home, marker(adapters.Codex, "core"), "new manual edit")
			case "late-alias":
				put(t, home, ".agents/skills/team/alias/SKILL.md", "---\nname: report-progress\ndescription: New alias\n---\n")
			case "override":
				put(t, home, overridePath, "team override")
			case "locked":
				release, err := lock(home)
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			case "wrong-root":
				dest, _ = fixture(t)
			}
			before := snapshot(t, home)
			if err := p.Apply(dest); err == nil {
				t.Fatal("missed late conflict")
			}
			unchanged(t, home, before)
		})
	}
}

// Stop at an arbitrary durable boundary without using process timing.
func interrupt(t *testing.T, home *os.Root, p Plan, stop int) {
	t.Helper()
	b := p.batch
	if p.Conflicts != 0 || stop > len(b.steps) {
		t.Fatalf("bad interruption point %d (%v)", stop, p.Problems)
	}
	b.token = rand.Text()
	put(t, home, pendingPath, string(b.encodePending()))
	tx := transaction{root: home}
	for _, s := range b.steps[:stop] {
		if err := tx.mkdir(path.Dir(s.Path), false); err != nil {
			t.Fatal(err)
		}
		if err := replace(home, s.Path, s.Before, s.next); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInterruptedOperationsHaveReadOnlyPreviewAndRecovery(t *testing.T) {
	for _, op := range []string{"install", "update", "rollback", "uninstall"} {
		t.Run(op, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			if op != "install" {
				legacyInstall(t, home, c, adapters.Tools, []string{"quality"})
			}
			if op == "rollback" || op == "uninstall" {
				runPlan(t, home, c, Request{Command: "update", Guidance: "auto"})
			}
			before := snapshot(t, home)
			req := Request{Command: op, Tools: adapters.Tools}
			if op == "install" {
				req.Packs = []string{"quality"}
			}
			if op == "update" {
				req.Guidance = "auto"
			}
			plan := Prepare(home, c, req)
			n := len(plan.batch.steps)
			for _, offset := range []int{0, n / 2, n} {
				interrupt(t, home, plan, offset)
				paused := snapshot(t, home)
				for _, cmd := range []string{"doctor", "install", "update", "rollback", "uninstall"} {
					p := Prepare(home, c, Request{Command: cmd, Tools: adapters.Tools})
					if p.Conflicts == 0 || p.Pending != op || p.Apply(home) == nil {
						t.Fatalf("not blocked while %s interrupted at %d (%s %v)", op, offset, cmd, p.Problems)
					}
				}
				recover := Prepare(home, c, Request{Command: "recover"})
				if recover.Conflicts != 0 || recover.Pending != op {
					t.Fatal(recover.Problems)
				}
				if !slices.Contains(recover.Changes, Change{pendingPath, "remove"}) {
					t.Fatal("recovery must preview the final journal removal")
				}
				unchanged(t, home, paused)
				if err := recover.Apply(home); err != nil {
					t.Fatal(err)
				}
				unchanged(t, home, before)
			}
		})
	}
}

func TestRecoveryCannotOverwriteEditsOrArbitraryFiles(t *testing.T) {
	home, c := lifecycleFixture(t)
	legacyInstall(t, home, c, adapters.Tools, []string{"quality"})
	p := Prepare(home, c, Request{Command: "update", Guidance: "auto"})
	interrupt(t, home, p, 1)
	name := p.batch.steps[0].Path
	put(t, home, name, "external edit")
	before := snapshot(t, home)
	q := Prepare(home, c, Request{Command: "recover"})
	if q.Conflicts == 0 || q.Apply(home) == nil {
		t.Fatal("lost concurrent edit")
	}
	unchanged(t, home, before)
	for _, bad := range []step{
		{Path: ".zshrc", Before: &image{[]byte("untrusted"), 0600}},
		{Path: "../outside", Before: &image{[]byte("untrusted"), 0600}},
		{Path: ".codex/AGENTS.md", Before: &image{[]byte("untrusted"), 0600}},
		{Path: managerPath(), Before: &image{[]byte("untrusted"), 0700}},
		{Path: statePath, Before: &image{[]byte("untrusted"), 0600}},
		{Path: previousPath, Before: &image{[]byte("untrusted"), 0600}},
	} {
		put(t, home, pendingPath, string((&batch{command: "update", steps: []step{bad}, token: rand.Text()}).encodePending()))
		before := snapshot(t, home)
		q := Prepare(home, c, Request{Command: "recover"})
		if q.Conflicts == 0 || q.Apply(home) == nil {
			t.Fatalf("accepted %s", bad.Path)
		}
		unchanged(t, home, before)
	}
	put(t, home, pendingPath, string((&batch{command: "update", steps: p.batch.steps, created: []string{".ssh"}, token: rand.Text()}).encodePending()))
	if got := Prepare(home, c, Request{Command: "recover"}); got.Conflicts == 0 || !strings.Contains(got.Problems[0], ".ssh") {
		t.Fatal("unchecked cleanup path")
	}
}

func TestOldInstallationsAreNeverAdoptedByInstall(t *testing.T) {
	home, c := lifecycleFixture(t)
	legacyInstall(t, home, c, []Tool{adapters.Codex}, []string{"product"})
	before := snapshot(t, home)
	for _, cmd := range []Request{
		{Command: "install", Tools: []Tool{adapters.Codex}, Packs: []string{"design"}},
		{Command: "update", Tools: []Tool{adapters.Claude}},
		{Command: "update", Packs: []string{"quality"}},
		{Command: "uninstall", Packs: []string{"design"}},
	} {
		got := Prepare(home, c, cmd)
		if got.Conflicts == 0 || got.Apply(home) == nil {
			t.Fatal("unexpected adoption", cmd)
		}
		unchanged(t, home, before)
	}
	p := runPlan(t, home, c, Request{Command: "uninstall", Packs: []string{"product"}})
	if slices.ContainsFunc(p.Changes, func(ch Change) bool { return ch.Action != "remove" }) {
		t.Fatal("legacy uninstall wrote new files")
	}
	runPlan(t, home, c, Request{Command: "uninstall"})
}

func TestRecoveryOnlyCleansItsVerifiedScratch(t *testing.T) {
	home, c := lifecycleFixture(t)
	legacyInstall(t, home, c, []Tool{adapters.Codex}, []string{"core"})
	put(t, home, ".dev-workflows/.dev-workflows-personal.tmp", "mine")
	before := snapshot(t, home)
	p := Prepare(home, c, Request{Command: "update"})
	interrupt(t, home, p, 0)
	first := p.batch.steps[0]
	tmp := scratch(first.Path, p.batch.token)
	put(t, home, tmp, "different content")
	got := Prepare(home, c, Request{Command: "recover"})
	if got.Conflicts == 0 || got.Apply(home) == nil {
		t.Fatal("accepted changed scratch file")
	}
	put(t, home, tmp, string(first.next.Data))
	runPlan(t, home, c, Request{Command: "recover"})
	unchanged(t, home, before)
}

func TestScopedRollbackToleratesPreexistingUnrelatedEdits(t *testing.T) {
	home, c := lifecycleFixture(t)
	legacyInstall(t, home, c, []Tool{adapters.Codex, adapters.Claude}, []string{"core"})
	put(t, home, ".claude/skills/report-progress/SKILL.md", "local change")
	before := snapshot(t, home)
	runPlan(t, home, c, Request{Command: "update", Tools: []Tool{adapters.Codex}, Guidance: "auto"})
	runPlan(t, home, c, Request{Command: "rollback"})
	unchanged(t, home, before)
}

func TestRecoverRollbackRemovesRecreatedPluginDirectories(t *testing.T) {
	home, c := lifecycleFixture(t)
	runPlan(t, home, c, Request{Command: "install", Tools: []Tool{adapters.Cursor}, Packs: []string{"quality"}})
	runPlan(t, home, c, Request{Command: "update", Guidance: "off"})
	before := snapshot(t, home)
	p := Prepare(home, c, Request{Command: "rollback"})
	if p.Conflicts > 0 || !slices.Contains(p.batch.created, pluginDir) {
		t.Fatalf("missing journal dirs %v %v", p.Problems, p.batch.created)
	}
	interrupt(t, home, p, 0)
	if err := home.MkdirAll(pluginDir, 0700); err != nil {
		t.Fatal(err)
	}
	runPlan(t, home, c, Request{Command: "recover"})
	unchanged(t, home, before)
	runPlan(t, home, c, Request{Command: "rollback"})
	if q := Prepare(home, c, Request{Command: "doctor", Tools: []Tool{adapters.Cursor}}); q.Conflicts > 0 {
		t.Fatal(q.Problems)
	}
}

func TestSharedConsumerRequiresProviderWithMatchingContent(t *testing.T) {
	for _, source := range []Tool{adapters.Codex, adapters.Claude} {
		t.Run(string(source), func(t *testing.T) {
			home, c := lifecycleFixture(t)
			legacyInstall(t, home, c, []Tool{source, adapters.Cursor}, []string{"core"})
			check := func(wantConflict bool) {
				t.Helper()
				_, r := payload(c, adapters.Cursor, source, "core")
				put(t, home, r.name, string(r.data))
				for _, tools := range [][]Tool{{adapters.Cursor}, {source, adapters.Cursor}} {
					q := Profiles(nil).build(home, c, tools, []string{"core"}, true, nil)
					if (q.Conflicts > 0) != wantConflict {
						t.Fatalf("%v conflicts=%d want conflict=%v", tools, q.Conflicts, wantConflict)
					}
				}
			}
			check(false) // 0.1.2 and 0.1.3 shipped identical skill bytes.
			for i := range c.Skills {
				if c.Skills[i].Pack == "core" {
					c.Skills[i].Body = []byte("different release content")
					break
				}
			}
			check(true)
		})
	}
}

func TestSharedRollbackLimitsGuidanceToOriginallySelectedTool(t *testing.T) {
	for _, tc := range []struct {
		edited, selected Tool
		path             string
	}{
		{adapters.Codex, adapters.Cursor, ".codex/AGENTS.md"},
		{adapters.Cursor, adapters.Codex, pluginDir + "/rules/dev-workflows.mdc"},
		{adapters.Claude, adapters.Cursor, ".claude/rules/dev-workflows.md"},
		{adapters.Cursor, adapters.Claude, pluginDir + "/rules/dev-workflows.mdc"},
	} {
		t.Run(string(tc.edited)+"-then-"+string(tc.selected), func(t *testing.T) {
			home, c := lifecycleFixture(t)
			legacyInstall(t, home, c, []Tool{tc.edited, tc.selected}, []string{"quality"})
			runPlan(t, home, c, Request{Command: "update", Tools: []Tool{tc.edited}, Packs: []string{"core"}, Guidance: "auto"})
			put(t, home, tc.path, "earlier manual edit")
			before := snapshot(t, home)
			delete(before, previousPath) // only the latest effective update can be undone
			p := runPlan(t, home, c, Request{Command: "update", Tools: []Tool{tc.selected}, Packs: []string{"quality"}, Guidance: "auto"})
			if len(p.Entries) != 2 || len(p.Guidance) != 1 || p.Guidance[0].Tool != tc.selected {
				t.Fatal("incorrect shared selection")
			}
			runPlan(t, home, c, Request{Command: "rollback"})
			unchanged(t, home, before)
		})
	}
}
