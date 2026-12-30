package install

import (
	"reflect"
	"slices"
	"testing"

	"dev-workflows/internal/adapters"
)

func TestSharedReceiptRepairKeepsOriginalProvider(t *testing.T) {
	home, c := fixture(t)
	cursor, claude, codex := adapters.Cursor, adapters.Claude, adapters.Codex
	if err := Build(home, c, []Tool{claude, cursor}, c.Packs()).Apply(home); err != nil {
		t.Fatal(err)
	}
	if err := Build(home, c, []Tool{codex}, c.Packs()).Apply(home); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	if err := home.Remove(marker(cursor, "quality")); err != nil {
		t.Fatal(err)
	}
	repair := Build(home, c, []Tool{cursor}, []string{"quality"})
	if repair.Count != 1 || repair.Entries[1].Source != claude {
		t.Fatalf("wrong source %v", repair.Entries[1].Source)
	}
	if err := repair.Apply(home); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("recovery changed already installed content")
	}
}

func TestDamagedSharingCannotClaimOrSwitchSource(t *testing.T) {
	for _, mode := range []string{"wrong-owner", "wrong-pack", "lost-provider", "foreign-binding", "unknown-version", "changed-during-repair"} {
		t.Run(mode, func(t *testing.T) {
			home, c := fixture(t)
			cursor, codex, claude := adapters.Cursor, adapters.Codex, adapters.Claude
			if err := Build(home, c, adapters.Tools, c.Packs()).Apply(home); err != nil {
				t.Fatal(err)
			}
			receipt := marker(cursor, "quality")
			link := bindingPath(cursor, "quality")
			remove := func(p string) {
				if err := home.Remove(p); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "wrong-owner":
				put(t, home, link, string(binding(cursor, claude, "quality").data))
			case "wrong-pack":
				put(t, home, link, string(binding(cursor, codex, "core").data))
			case "lost-provider":
				remove(receipt)
				remove(marker(codex, "quality"))
			case "foreign-binding":
				remove(receipt)
				put(t, home, link, `{"source":"../other"}`)
			case "unknown-version":
				altered := c
				altered.Version = "8.0.0"
				_, r := payload(altered, cursor, codex, "quality")
				put(t, home, receipt, string(r.data))
			case "changed-during-repair":
				remove(receipt)
			}
			p := Build(home, c, []Tool{cursor}, []string{"quality"})
			if mode == "changed-during-repair" {
				if p.Conflicts != 0 || p.Count != 1 {
					t.Fatal("expected a repair")
				}
				put(t, home, link, "concurrent edit")
			} else if p.Conflicts == 0 {
				t.Fatalf("%s should conflict", mode)
			}
			before := snapshot(t, home)
			if err := p.Apply(home); err == nil {
				t.Fatal("unsafe binding was accepted")
			}
			if !reflect.DeepEqual(before, snapshot(t, home)) {
				t.Fatal("conflict changed files")
			}
		})
	}
}

func TestLegacySharedInstallNeedsOnlyIndependentBindings(t *testing.T) {
	home, c := fixture(t)
	// The identical-payload exception applied only to this pair of releases.
	c.Version = "0.1.1"
	legacy := c
	legacy.Version = "0.1.0"
	// Write the immutable historical layout, which had no shared/ folder.
	for _, tool := range adapters.Tools {
		src := tool
		if tool == adapters.Cursor {
			src = adapters.Codex
		}
		for _, pack := range legacy.Packs() {
			data, record := payload(legacy, tool, src, pack)
			if tool == src {
				for _, f := range data {
					put(t, home, f.name, string(f.data))
				}
			}
			put(t, home, record.name, string(record.data))
		}
	}
	before := snapshot(t, home)
	cursor := []Tool{adapters.Cursor}
	p := Build(home, c, adapters.Tools, nil)
	if p.Conflicts != 0 || p.Count != len(c.Packs()) {
		t.Fatal("unexpected migration cost", p.Conflicts, p.Count)
	}
	q := marker(adapters.Cursor, "quality")
	if err := home.Remove(q); err != nil {
		t.Fatal(err)
	}
	limited := Build(home, c, cursor, nil)
	if last := limited.Entries[len(limited.Entries)-1]; last.Pack != "quality" || last.State != "unknown" || len(last.Add) != 0 {
		t.Fatal("cannot infer a lost selection from a 0.1.0 provider")
	}
	put(t, home, q, before[q])
	if err := Build(home, c, cursor, c.Packs()).Apply(home); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, home)
	for name, raw := range before {
		if raw != after[name] {
			t.Errorf("legacy file changed %s", name)
		}
	}
	if check := Build(home, c, adapters.Tools, nil); check.Conflicts != 0 || check.Count != 0 {
		t.Fatal("post-migration diagnosis failed")
	}
	put(t, home, ".agents/skills/run-tests/SKILL.md", "hand edit")
	if check := Build(home, c, cursor, nil); check.Conflicts == 0 {
		t.Fatal("drift in a legacy source was ignored")
	}
}

func TestChangedSkillsNeverReplacePreviousInstallation(t *testing.T) {
	for _, version := range []string{"0.1.0", "0.1.1"} {
		t.Run(version, func(t *testing.T) {
			home, current := fixture(t)
			old := current
			old.Version = version
			old.Skills = slices.Clone(current.Skills)
			old.Skills[0].Body = []byte("previous payload\n")
			if err := Build(home, old, adapters.Tools, old.Packs()).Apply(home); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, home)
			for _, tool := range adapters.Tools {
				plan := Build(home, current, []Tool{tool}, current.Packs())
				if plan.Conflicts == 0 || plan.Apply(home) == nil {
					t.Errorf("%s accepted a previous installation", tool)
				}
			}
			if !reflect.DeepEqual(before, snapshot(t, home)) {
				t.Error("changed a previous installation")
			}
		})
	}
}
