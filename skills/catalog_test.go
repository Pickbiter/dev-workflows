package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReleaseContents(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int{"core": 4, "product": 1, "design": 2, "engineering": 3, "quality": 2}
	if len(c.Skills) != 12 || len(c.Packs()) != len(sizes) {
		t.Fatal("release catalog mismatch")
	}
	for k, n := range sizes {
		if len(c.InPack(k)) != n {
			t.Errorf("%s pack size", k)
		}
	}
	count := 0
	for _, ns := range c.Planned {
		count += len(ns)
	}
	if count != 26 {
		t.Fatal("planned skills changed")
	}
	paths, err := filepath.Glob("*/SKILL.md")
	if err != nil || len(paths) != len(c.Skills) {
		t.Fatal("unpublished or missing skill source", err, paths)
	}
	modes := map[string]int{}
	for _, s := range c.Skills {
		modes[s.Mode]++
		ui := strings.Split(strings.TrimSuffix(string(s.CodexUI()), "\n"), "\n")
		if len(ui) != 4 || ui[0] != "interface:" {
			t.Fatalf("invalid UI for %s", s.Name)
		}
		for i, field := range []string{"display_name", "short_description", "default_prompt"} {
			key, value, ok := strings.Cut(ui[i+1], ": ")
			var decoded string
			if !ok || key != "  "+field || json.Unmarshal([]byte(value), &decoded) != nil {
				t.Fatal("invalid YAML scalar", s.Name, field)
			}
			if i == 2 && !strings.HasPrefix(decoded, "$"+s.Name+" ") {
				t.Fatal("wrong default prompt", s.Name)
			}
		}
	}
	if len(modes) != 4 || modes["read-only"] != 6 || modes["draft"] != 4 || modes["test"] != 1 || modes["implement"] != 1 {
		t.Fatalf("unexpected action scopes %v", modes)
	}
}

// These are scenario definitions for real clients, not a fake classifier.
// Validate their coverage and referential integrity without scoring the model.
func TestRoutingFixtureCoverage(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../tests/routing.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Skill, Request, Expected, Alternate, Instead, Gap, Boundary string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range c.Skills {
		names = append(names, s.Name)
	}
	seen := map[string]bool{}
	for _, ex := range cases {
		if !slices.Contains(names, ex.Skill) || !slices.Contains(names, ex.Instead) || ex.Instead == ex.Skill || seen[ex.Skill] {
			t.Fatalf("invalid routing reference %+v", ex)
		}
		for _, part := range []string{ex.Request, ex.Expected, ex.Alternate, ex.Gap, ex.Boundary} {
			if strings.TrimSpace(part) == "" {
				t.Fatalf("incomplete case %s", ex.Skill)
			}
		}
		seen[ex.Skill] = true
	}
	if len(seen) != len(names) {
		t.Fatal("missing scenario")
	}
}
