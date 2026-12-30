package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dev-workflows/internal/adapters"
)

func TestConflictingSkillNames(t *testing.T) {
	for _, tc := range []struct {
		title  string
		tool   Tool
		dir    string
		header string
	}{
		{"nested", adapters.Codex, ".agents/skills/my-team/report-progress", "name: report-progress"},
		{"permissive description", adapters.Codex, ".agents/skills/other", "name: report-progress\ndescription: Hello: world"},
		{"inferred with colon", adapters.Codex, ".agents/skills/team/report-progress", "description: Hi: there"},
		{"inferred padded", adapters.Codex, ".agents/skills/team/report-progress", "description: Hi"},
		{"folded name and colon", adapters.Codex, ".agents/skills/team/weekly", "name: >-\n  report-progress\ndescription: Hi: there"},
		{"quoted key and colon", adapters.Codex, ".codex/skills/team/weekly", "\"name\": report-progress\ndescription: Hi: there"},
		{"fallback directory", adapters.Codex, ".agents/skills/group/report-progress", "metadata: {}"},
		{"legacy nested", adapters.Codex, ".codex/skills/my-team/report-progress", "name: 'report-progress'"},
		{"different folder", adapters.Codex, ".agents/skills/other", "name: \"report-progress\" # shared"},
		{"BOM CRLF", adapters.Codex, ".codex/skills/other", "name: report-progress"},
		{"YAML flow form", adapters.Codex, ".agents/skills/flow", "{name: report-progress, description: Shared}"},
		{"folded name", adapters.Claude, ".claude/skills/other", "name: >-\n  report-progress"},
		{"nested Claude", adapters.Claude, ".claude/skills/group/other", "name: report-progress"},
		{"Cursor direct", adapters.Cursor, ".cursor/skills/group/other", "name: report-progress"},
		{"Cursor Codex", adapters.Cursor, ".agents/skills/group/other", "name: report-progress"},
		{"Cursor compatibility", adapters.Cursor, ".codex/skills/other", "name: report-progress"},
		{"Cursor Claude", adapters.Cursor, ".claude/skills/group/other", "name: report-progress"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			home, c := fixture(t)
			header, end := tc.header, "---"
			if !strings.Contains(header, "description:") {
				header += "\ndescription: Shared"
			}
			if tc.title == "inferred padded" {
				end = "  ---"
			}
			md := "---\n" + header + "\n" + end + "\n# Existing\n"
			if tc.title == "BOM CRLF" {
				md = "\ufeff" + strings.ReplaceAll(md, "\n", "\r\n")
			}
			location := tc.dir + "/SKILL.md"
			put(t, home, location, md)
			before := snapshot(t, home)
			p := Build(home, c, []Tool{tc.tool}, c.Packs())
			if p.Conflicts == 0 {
				t.Fatal("duplicate public name missed")
			}
			if msg := p.Entries[0].Problem; !strings.Contains(msg, location) || !strings.Contains(msg, "report-progress") {
				t.Fatalf("unclear diagnostic %q", msg)
			}
			if p.Apply(home) == nil || !reflect.DeepEqual(before, snapshot(t, home)) {
				t.Fatal("collision must stop the entire install")
			}
		})
	}
}

func TestDetectConflictsAfterInstallation(t *testing.T) {
	home, c := fixture(t)
	if err := Build(home, c, adapters.Tools, c.Packs()).Apply(home); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []Tool{adapters.Codex, adapters.Claude} {
		dir := owner.Root() + "/team/other/SKILL.md"
		put(t, home, dir, "---\nname: run-tests\ndescription: Third party\n---\n")
		before := snapshot(t, home)
		for _, client := range []Tool{owner, adapters.Cursor} {
			for _, packs := range [][]string{nil, c.Packs()} {
				p := Build(home, c, []Tool{client}, packs)
				if p.Conflicts != 1 {
					t.Errorf("%s missed duplicate in %s or flagged an unrelated pack (got %d)", client, dir, p.Conflicts)
				}
			}
		}
		if !reflect.DeepEqual(before, snapshot(t, home)) {
			t.Fatal("preflight changed files")
		}
		if err := home.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscoveryIsScopedToNamedSkills(t *testing.T) {
	home, c := fixture(t)
	md := "---\nname: unrelated\nmetadata:\n  name: report-progress\ndescription: |\n  name: report-progress\n---\nname: report-progress\n"
	put(t, home, ".agents/skills/someone/skill/SKILL.md", md)
	put(t, home, ".agents/skills/someone/plain.md", "---\nname: report-progress\n---\n")
	put(t, home, ".agents/skills/someone/malformed/SKILL.md", "---\nname: [invalid\n---\n")
	put(t, home, ".agents/skills/other/SKILL.md", "---\nname: run-tests\n---\n")
	put(t, home, ".claude/skills/other/SKILL.md", "---\nname: report-progress\n---\n")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "SKILL.md"), []byte("---\nname: report-progress\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// An unrelated link must not grant access outside the current user tree.
	_ = os.Symlink(outside, filepath.Join(home.Name(), ".agents", "skills", "external"))
	plan := Build(home, c, []Tool{adapters.Codex}, []string{"core"})
	if plan.Conflicts != 0 {
		t.Fatalf("false conflict %s", plan.Entries[0].Problem)
	}
	if err := plan.Apply(home); err != nil {
		t.Fatal(err)
	}
	if err := Build(home, c, []Tool{adapters.Codex}, nil).Apply(home); err != nil {
		t.Fatal(err)
	}
}

func TestLateAliasedEntry(t *testing.T) {
	root, c := fixture(t)
	plan := Build(root, c, []Tool{adapters.Codex}, c.Packs())
	put(t, root, ".agents/skills/team/reports/SKILL.md", "---\nname: report-progress\n---\n")
	before := snapshot(t, root)
	if err := plan.Apply(root); err == nil {
		t.Fatal("late alias should block installation")
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("late conflict modified home")
	}
}

func TestMetadataBoundary(t *testing.T) {
	for _, tc := range []struct{ title, src, want string }{
		{"body only", "# Example\n---\nname: report-progress\n---\n", ""},
		{"unterminated", "---\nname: report-progress\n", ""},
		{"padded delimiter", "---\nname: report-progress\ndescription: ok\n  ---\n", "report-progress"},
		{"missing name padded", "---\ndescription: Hi\n  ---\nBody\n", "fallback"},
		{"missing name colon", "---\ndescription: Hi: there\n---\n", "fallback"},
		{"malformed description does not expose nested key", "---\nmetadata:\n  name: report-progress\ndescription: Hi: there\n---\n", "fallback"},
		{"nested keys", "---\nmetadata:\n  name: report-progress\n---\n", "fallback"},
		{"block scalars", "---\ndescription: |\n  ---\n  name: ignored\nname: 'design-interactions'\n---", "design-interactions"},
		{"large body", "---\nname: report-progress\n---\n" + strings.Repeat("x", 512<<10), "report-progress"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			got, err := skillName(strings.NewReader(tc.src), "fallback")
			if err != nil || got != tc.want {
				t.Fatalf("got %q %v, want %q", got, err, tc.want)
			}
		})
	}
	if _, err := skillName(io.MultiReader(strings.NewReader("---\nname: x\n"), failedRead{}), ""); err == nil {
		t.Fatal("read failure must be reported")
	}
}

type failedRead struct{}

func (failedRead) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestIncompleteDiscoveryBlocksInstall(t *testing.T) {
	for _, target := range []string{".agents/skills", ".agents/skills/too-large/SKILL.md"} {
		t.Run(target, func(t *testing.T) {
			home, c := fixture(t)
			put(t, home, target, "---\ndescription: "+strings.Repeat("x", 257<<10)+"\nname: report-progress\n---\n")
			check := Build(home, c, []Tool{adapters.Codex}, []string{"core"})
			if check.Conflicts == 0 || !strings.Contains(check.Entries[0].Problem, target) {
				t.Fatal("inconclusive scan reported as healthy")
			}
		})
	}
}

func TestUnrelatedHiddenDirectoryIsSkipped(t *testing.T) {
	home, c := fixture(t)
	put(t, home, ".agents/skills/.git/fixture/SKILL.md", "---\nname: report-progress\n---\n")
	if err := Build(home, c, []Tool{adapters.Codex}, []string{"core"}).Apply(home); err != nil {
		t.Fatal(err)
	}
}

func TestLateCompatibilityConflict(t *testing.T) {
	home, c := fixture(t)
	p := Build(home, c, []Tool{adapters.Codex}, []string{"core"})
	put(t, home, ".codex/skills/report-progress/SKILL.md", "---\nname: report-progress\n---\n")
	before := snapshot(t, home)
	if err := p.Apply(home); err == nil {
		t.Fatal("missed a concurrent install in another root")
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("concurrent file changed during rollback")
	}
}

func TestUserLocalDirectoryLinks(t *testing.T) {
	for _, base := range []string{".agents/skills", ".codex/skills"} {
		for _, kind := range []string{"relative", "absolute", "nested", "chain", "hidden target", "parent after link", "absolute parent after link", "loop", "broken"} {
			t.Run(base+"/"+kind, func(t *testing.T) {
				home, c := fixture(t)
				if err := home.MkdirAll(base, 0700); err != nil {
					t.Fatal(err)
				}
				alias := filepath.Join(home.Name(), base, "alias")
				dir := "resources/reports"
				if kind == "hidden target" {
					dir = "resources/.reports"
				}
				skill := dir + "/SKILL.md"
				if kind == "nested" {
					skill = dir + "/group/weekly/SKILL.md"
				}
				put(t, home, skill, "---\nname: report-progress\ndescription: Linked\n---\n")
				target := "../../" + dir
				switch kind {
				case "absolute":
					target = filepath.Join(home.Name(), dir)
				case "loop":
					target = "alias"
				case "broken":
					target = "../../missing"
				case "chain":
					target = "../../resources/link"
					if err := os.Symlink("reports", filepath.Join(home.Name(), "resources", "link")); err != nil {
						t.Skip(err)
					}
				case "parent after link", "absolute parent after link":
					if err := home.MkdirAll("resources/current", 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(filepath.FromSlash("resources/current"), filepath.Join(home.Name(), "team")); err != nil {
						t.Skip(err)
					}
					// Preserve the parent step until after the filesystem resolves team.
					target = "../../team/../reports"
					if kind == "absolute parent after link" {
						target = filepath.ToSlash(home.Name()) + "/team/../reports"
					}
				}
				if err := os.Symlink(filepath.FromSlash(target), alias); err != nil {
					t.Skip(err)
				}
				before := snapshot(t, home)
				p := Build(home, c, []Tool{adapters.Codex}, []string{"core"})
				if kind == "loop" || kind == "broken" {
					if p.Conflicts != 0 {
						t.Error("unusable link must not introduce a name")
					}
				} else if p.Conflicts == 0 || !strings.Contains(p.Entries[0].Problem, "report-progress") || p.Apply(home) == nil {
					t.Fatal("user-local linked skill missed")
				}
				if !reflect.DeepEqual(before, snapshot(t, home)) {
					t.Fatal("linked content changed")
				}
			})
		}
	}
}

func TestSharedPackDiagnostic(t *testing.T) {
	for _, owner := range []Tool{adapters.Codex, adapters.Claude} {
		for _, split := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/split=%t", owner, split), func(t *testing.T) {
				home, c := fixture(t)
				if err := Build(home, c, []Tool{owner}, c.Packs()).Apply(home); err != nil {
					t.Fatal(err)
				}
				chosen := []string{"design", "quality"}
				if split {
					chosen = []string{"design"}
				}
				if err := Build(home, c, []Tool{adapters.Cursor}, chosen).Apply(home); err != nil {
					t.Fatal(err)
				}
				p := Build(home, c, []Tool{adapters.Cursor}, nil)
				if p.Count != 0 || p.Conflicts != 0 || len(p.Entries) != len(chosen)+1 {
					t.Fatal("selected scope was not preserved")
				}
				if split {
					return
				}
				if err := home.Remove(marker(adapters.Cursor, "quality")); err != nil {
					t.Fatal(err)
				}
				before := snapshot(t, home)
				for _, targets := range [][]Tool{{adapters.Cursor}, {owner, adapters.Cursor}} {
					check := Build(home, c, targets, nil)
					if check.Count == 0 && check.Conflicts == 0 {
						t.Error("diagnostic skipped missing shared receipt")
					}
					found := false
					for _, e := range check.Entries {
						if e.Tool == adapters.Cursor && e.Pack == "quality" && e.State != "ok" {
							found = true
						}
					}
					if !found {
						t.Error("missing pack was not identified")
					}
				}
				if !reflect.DeepEqual(before, snapshot(t, home)) {
					t.Fatal("diagnosis wrote files")
				}
			})
		}
	}
}
