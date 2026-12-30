package install

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

func fixture(t *testing.T) (*os.Root, skills.Catalog) {
	t.Helper()
	c, err := skills.Load()
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, c
}

func snapshot(t *testing.T, root *os.Root) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			all[p] = "dir"
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			all[p] = "link"
			return nil
		}
		data, err := root.ReadFile(p)
		all[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func put(t *testing.T, root *os.Root, name string, s string) {
	t.Helper()
	if err := root.MkdirAll(path.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(name, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestEachNativeInstall(t *testing.T) {
	for _, tool := range adapters.Tools {
		t.Run(string(tool), func(t *testing.T) {
			root, c := fixture(t)
			plan := Build(root, c, []Tool{tool}, c.Packs())
			if plan.Conflicts != 0 || len(plan.Entries) != 5 || len(snapshot(t, root)) != 1 {
				t.Fatal("preflight changed empty home or has incorrect scope")
			}
			if err := plan.Apply(root); err != nil {
				t.Fatal(err)
			}
			first := snapshot(t, root)
			for _, s := range c.Skills {
				dir := path.Join(tool.Root(), s.Name)
				if first[dir+"/SKILL.md"] != string(s.Body) {
					t.Fatal("incorrect content", s.Name)
				}
				ui, present := first[dir+"/agents/openai.yaml"]
				if present != (tool == adapters.Codex) || (present && !strings.Contains(ui, "$"+s.Name+" ")) {
					t.Fatal("wrong UI metadata", dir)
				}
			}
			for _, other := range adapters.Tools {
				if other != tool && first[other.Root()] != "" {
					t.Fatal("wrote another client's root", other)
				}
			}
			next := Build(root, c, []Tool{tool}, nil)
			if next.Count != 0 || next.Conflicts != 0 || len(next.Entries) != 5 {
				t.Fatalf("unexpected diagnostics %+v", next)
			}
			if err := next.Apply(root); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(snapshot(t, root), first) {
				t.Error("repeat install changed files")
			}
		})
	}
}

func TestSimultaneousAndIncrementalPacks(t *testing.T) {
	root, c := fixture(t)
	first := Build(root, c, adapters.Tools, []string{"engineering", "quality", "engineering"})
	if len(first.Entries) != 9 {
		t.Fatalf("got %d entries", len(first.Entries))
	}
	if err := first.Apply(root); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	for _, s := range c.Skills {
		want := s.Pack == "engineering" || s.Pack == "quality" || s.Pack == "core"
		for _, tool := range adapters.Tools {
			_, found := before[path.Join(tool.Root(), s.Name, "SKILL.md")]
			if found != (want && tool != adapters.Cursor) {
				t.Fatal(tool, s.Name, found)
			}
		}
	}
	extra := Build(root, c, []Tool{adapters.Cursor, adapters.Claude}, []string{"product"})
	if err := extra.Apply(root); err != nil {
		t.Fatal(err)
	}
	check := Build(root, c, []Tool{adapters.Cursor}, nil)
	if len(check.Entries) != 4 || check.Count != 0 || check.Conflicts != 0 {
		t.Fatalf("diagnostic mismatch %+v", check)
	}
	for _, e := range check.Entries {
		expected := adapters.Codex
		if e.Pack == "product" {
			expected = adapters.Claude
		}
		if e.Source != expected {
			t.Fatalf("Cursor pack %s should reuse %s, uses %s", e.Pack, expected, e.Source)
		}
	}
	after := snapshot(t, root)
	for name, data := range before {
		if after[name] != data {
			t.Fatalf("previous file changed %s", name)
		}
	}
}

func TestConflictsStopWholeBatch(t *testing.T) {
	for _, target := range []string{
		".claude/skills/implement-feature/notes.md",
		".claude/commands/report-progress.md",
		".codex/skills/run-tests/SKILL.md",
		".agents/skills/review-code",
		".cursor/skills/design-interactions/SKILL.md",
		".cursor/commands/discuss-requirements.md",
		".dev-workflows/installs/cursor/quality.json",
		".dev-workflows/installs/codex",
	} {
		t.Run(target, func(t *testing.T) {
			root, c := fixture(t)
			put(t, root, target, "user file")
			before := snapshot(t, root)
			plan := Build(root, c, adapters.Tools, c.Packs())
			if plan.Conflicts == 0 || plan.Apply(root) == nil {
				t.Fatal("conflict not rejected")
			}
			if !reflect.DeepEqual(before, snapshot(t, root)) {
				t.Fatal("conflict changed files")
			}
		})
	}
}

func TestDetectModifiedAndMissingFiles(t *testing.T) {
	for _, target := range []string{
		".agents/skills/implement-feature/SKILL.md",
		".agents/skills/plan-implementation/agents/openai.yaml",
		".dev-workflows/installs/codex/engineering.json",
	} {
		t.Run(target, func(t *testing.T) {
			root, c := fixture(t)
			if err := Build(root, c, adapters.Tools, c.Packs()).Apply(root); err != nil {
				t.Fatal(err)
			}
			raw, err := root.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			raw[0] ^= 1
			put(t, root, target, string(raw))
			for _, tool := range []Tool{adapters.Codex, adapters.Cursor} {
				check := Build(root, c, []Tool{tool}, nil)
				if check.Conflicts == 0 || check.Apply(root) == nil {
					t.Fatal("same-size drift not found", tool)
				}
			}
			if err := matches(root, target, raw); err != nil {
				t.Fatal("hand changes overwritten", err)
			}
			if err := root.Remove(target); err != nil {
				t.Fatal(err)
			}
			if Build(root, c, adapters.Tools, nil).Conflicts == 0 {
				t.Fatal("missing managed content undetected")
			}
		})
	}
}

func TestRejectSymlinksAndTraversal(t *testing.T) {
	root, c := fixture(t)
	for _, name := range []string{"../escape", "a/../b", "/root", "C:\\escape", ".", "data//key"} {
		if _, err := inspect(root, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root.Name(), ".agents")); err != nil {
		t.Skipf("symlinks unavailable %v", err)
	}
	plan := Build(root, c, adapters.Tools, c.Packs())
	if plan.Conflicts == 0 || plan.Apply(root) == nil {
		t.Fatal("accepted symlink")
	}
	if files, err := os.ReadDir(outside); err != nil || len(files) != 0 {
		t.Fatal("escaped root")
	}
}

func TestLateCollisionRollsBackNewFilesOnly(t *testing.T) {
	root, c := fixture(t)
	put(t, root, ".agents/skills/unrelated/SKILL.md", "mine")
	p := Build(root, c, adapters.Tools, c.Packs())
	put(t, root, ".claude/skills/run-tests/SKILL.md", "another process")
	before := snapshot(t, root)
	if err := p.Apply(root); err == nil {
		t.Fatal("overwrote late collision")
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("rollback modified pre-existing or concurrent files")
	}
}

func TestUndoPreservesChangedFiles(t *testing.T) {
	root, _ := fixture(t)
	tx := transaction{root: root}
	if err := tx.write(file{"new/first", []byte("abc")}); err != nil {
		t.Fatal(err)
	}
	if err := tx.write(file{"new/second", []byte("abc")}); err != nil {
		t.Fatal(err)
	}
	put(t, root, "new/first", "xyz")
	if err := tx.undo(); err == nil {
		t.Fatal("rollback should report retained files")
	}
	if data, err := root.ReadFile("new/first"); err != nil || !bytes.Equal(data, []byte("xyz")) {
		t.Fatal("changed file lost")
	}
	if _, err := root.Stat("new/second"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("unchanged new file retained")
	}
}

func TestSharedSourceChangesBeforeApply(t *testing.T) {
	root, c := fixture(t)
	if err := Build(root, c, []Tool{adapters.Codex}, c.Packs()).Apply(root); err != nil {
		t.Fatal(err)
	}
	plan := Build(root, c, []Tool{adapters.Cursor}, c.Packs())
	put(t, root, ".agents/skills/implement-feature/SKILL.md", "changed before apply")
	before := snapshot(t, root)
	if err := plan.Apply(root); err == nil {
		t.Fatal("should reject source changes before registration")
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("failed registration changed the home directory")
	}
}
