package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func sandbox(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("PATH", t.TempDir())
	t.Chdir(t.TempDir())
	return home
}

func call(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, err bytes.Buffer
	if got := Run(args, &out, &err); got != code {
		t.Fatalf("%q got %d want %d\n%s\n%s", args, got, code, out.String(), err.String())
	}
	return out.String() + err.String()
}

func query(t *testing.T, code int, args ...string) result {
	t.Helper()
	data := call(t, code, append(args, "--json")...)
	var r result
	if err := json.Unmarshal([]byte(data), &r); err != nil {
		t.Fatalf("invalid JSON %s %v", data, err)
	}
	if (code == 0) != (r.Error == "") {
		t.Fatalf("bad error %q", r.Error)
	}
	return r
}

func empty(t *testing.T, dir string) {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("unexpected changes under %s %v %v", dir, files, err)
	}
}

func TestNonMutatingCommands(t *testing.T) {
	home := sandbox(t)
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"install", "--help"}, {"doctor", "-h"}, {"--version"}, {"list"}, {"list", "--pack", "product"}} {
		if text := call(t, 0, args...); len(text) == 0 {
			t.Error("missing output")
		}
	}
	if c := query(t, 0, "list"); len(c.Catalog) != 12 || len(c.Planned) != 7 {
		t.Fatal("wrong catalog")
	}
	if c := query(t, 0, "list", "--pack", "design"); len(c.Catalog) != 2 {
		t.Fatal("wrong filter")
	}
	if v := query(t, 0, "version"); v.Version == "" {
		t.Fatal("missing version")
	}
	preview := query(t, 0, "install", "--tool", "codex", "--dry-run")
	if !preview.DryRun || preview.Applied || len(preview.Plan.Entries) != 1 || preview.Plan.Count != 14 {
		t.Fatal(preview)
	}
	if !strings.Contains(call(t, 0, "install", "--tool", "claude-code", "--dry-run"), "~/.claude/skills/report-progress/SKILL.md") {
		t.Fatal("missing file preview")
	}
	if !strings.Contains(call(t, 1, "doctor", "--tool", "codex"), "未安装") {
		t.Fatal("expected missing pack")
	}
	empty(t, home)
	empty(t, ".")
}

func TestInvalidArgumentsNeverWrite(t *testing.T) {
	home := sandbox(t)
	for _, args := range [][]string{
		{"unknown"}, {"install", "--scope", "project"}, {"install", "--scope", ""},
		{"install", "--tool", "not-a-client"}, {"install", "--tool", "../../outside"},
		{"install", "--pack", "operations"}, {"install", "--pack", "unknown"}, {"doctor", "--dry-run"},
		{"install", "--tool", "all", "--tool", "codex"}, {"install", "--tool"},
		{"install", "--force"}, {"install", "--pack", "all", "something"}, {"install", "--pack", ""},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) { query(t, 2, args...); empty(t, home) })
	}
	if !strings.Contains(call(t, 2, "init"), "--help") {
		t.Fatal("missing usage")
	}
	empty(t, ".")
}

func TestListPackFiltersPlansAndAvailableSkillsTogether(t *testing.T) {
	sandbox(t)
	for _, tc := range []struct {
		packs                      []string
		available, groups, planned int
	}{
		{[]string{"quality"}, 2, 1, 4},
		{[]string{"quality", "design", "quality"}, 4, 2, 7},
		{[]string{"all"}, 12, 7, 26},
	} {
		args := []string{"list"}
		for _, pack := range tc.packs {
			args = append(args, "--pack", pack)
		}
		got := query(t, 0, args...)
		if len(got.Catalog) != tc.available || len(got.Planned) != tc.groups || len(got.Planned["quality"]) != 4 {
			t.Errorf("wrong catalog for %v: %d available, %v planned", tc.packs, len(got.Catalog), got.Planned)
		}
		if !strings.Contains(call(t, 0, args...), fmt.Sprintf("另有 %d 项计划", tc.planned)) {
			t.Errorf("wrong plan count for %v", tc.packs)
		}
	}
}

func TestListedContextMatchesPortableInstall(t *testing.T) {
	home := sandbox(t)
	list := query(t, 0, "list")
	if list.Version != "0.1.8" {
		t.Fatal("unexpected release", list.Version)
	}
	for _, client := range []struct{ name, root string }{
		{"codex", ".agents"}, {"claude-code", ".claude"}, {"cursor", ".cursor"},
	} {
		t.Run(client.name, func(t *testing.T) {
			dir := filepath.Join(home, client.name)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("HOME", dir)
			t.Setenv("USERPROFILE", dir)
			query(t, 0, "install", "--tool", client.name, "--pack", "all")
			for _, s := range list.Catalog {
				file := filepath.Join(dir, client.root, "skills", s.Name, "SKILL.md")
				raw, err := os.ReadFile(file)
				if err != nil || s.Context == "" || !bytes.Contains(raw, []byte("`"+s.Context+"`")) {
					t.Errorf("%s context missing from %s (%v)", s.Context, file, err)
				}
			}
		})
	}
}

func TestAllClientsAndDoctor(t *testing.T) {
	home := sandbox(t)
	for _, dir := range []string{".claude", ".codex", ".cursor"} {
		if err := os.Mkdir(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	fakePrograms(t, home, "claude", "codex", "cursor")
	args := []string{"install", "--scope", "user", "--tool", "all", "--pack", "all"}
	r := query(t, 0, args...)
	if !r.Applied || len(r.Clients) != 3 || len(r.Plan.Entries) != 15 || r.Plan.Count != 64 {
		t.Fatalf("bad installation %+v", r)
	}
	for _, e := range r.Plan.Entries {
		if e.State != "installed" {
			t.Error(e.State)
		}
	}
	next := query(t, 0, args...)
	if next.Plan.Count != 0 || !strings.Contains(call(t, 0, args...), "无需变更") {
		t.Fatal("not idempotent")
	}
	if !strings.Contains(call(t, 0, "doctor"), "复用 codex") {
		t.Fatal("missing reuse hint")
	}
	name := filepath.Join(home, ".agents", "skills", "design-interactions", "SKILL.md")
	if err := os.WriteFile(name, []byte("human change"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := query(t, 1, "doctor"); got.Plan.Conflicts < 2 {
		t.Fatal("should detect broken shared source for Cursor and Codex")
	}
	if !strings.Contains(call(t, 1, args...), "design-interactions/SKILL.md") {
		t.Fatal("missing conflict location")
	}
	if data, _ := os.ReadFile(name); string(data) != "human change" {
		t.Fatal("manual change overwritten")
	}
	empty(t, ".")
}

func TestDefaultDoctorChecksOnlyRegisteredTools(t *testing.T) {
	home := sandbox(t)
	if err := os.Mkdir(filepath.Join(home, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(t, 0, "install", "--tool", "codex", "--pack", "engineering", "--pack", "quality"), "$implement-feature") {
		t.Fatal("missing explicit entry")
	}
	r := query(t, 0, "doctor")
	if len(r.Plan.Entries) != 3 || r.Plan.Entries[0].Tool != "codex" {
		t.Fatal("unexpected clients")
	}
	fakePrograms(t, home, "claude")
	query(t, 1, "doctor", "--tool", "all")
	query(t, 1, "doctor", "--tool", "codex", "--pack", "product")
	empty(t, ".")
}

func TestDefaultDoctorFindsMissingSharedRegistration(t *testing.T) {
	for _, kind := range []string{"installs", "shared"} {
		t.Run(kind, func(t *testing.T) {
			home := sandbox(t)
			query(t, 0, "install", "--tool", "codex", "--tool", "claude-code", "--tool", "cursor", "--pack", "all")
			name := ".dev-workflows/" + kind + "/cursor/quality.json"
			target := filepath.Join(home, name)
			original, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{{"doctor"}, {"doctor", "--tool", "cursor"}, {"doctor", "--tool", "cursor", "--pack", "all"}} {
				r := query(t, 1, args...)
				if r.Plan.Count != 1 || r.Plan.Conflicts != 0 || !strings.Contains(r.Error, "--tool cursor --pack quality") {
					t.Fatalf("failed to identify missing record: %+v", r)
				}
				if !strings.Contains(call(t, 1, args...), name) {
					t.Fatal("missing record path not displayed")
				}
			}
			preview := query(t, 0, "install", "--tool", "cursor", "--pack", "quality", "--dry-run")
			if preview.Plan.Count != 1 || preview.Plan.Entries[1].Repair != name {
				t.Fatal("incorrect repair preview")
			}
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				t.Fatal("diagnosis or preview recreated the record")
			}
			query(t, 0, "install", "--tool", "cursor", "--pack", "quality")
			if raw, err := os.ReadFile(target); err != nil || !bytes.Equal(raw, original) {
				t.Fatalf("failed to restore original %s", name)
			}
			query(t, 0, "doctor")
			empty(t, ".")
		})
	}
}

func TestDefaultDoctorKeepsSharedConsumerWhenItsReceiptsAreGone(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--tool", "claude-code", "--tool", "cursor", "--pack", "quality")
	if err := os.RemoveAll(filepath.Join(home, ".dev-workflows", "installs", "cursor")); err != nil {
		t.Fatal(err)
	}
	r := query(t, 1, "doctor")
	if len(r.Plan.Entries) != 4 || r.Plan.Count != 2 {
		t.Fatal("lost Cursor's selected packs")
	}
	if _, err := os.Stat(filepath.Join(home, ".cursor", "skills")); !os.IsNotExist(err) {
		t.Fatal("unexpected private Cursor copy")
	}
}

func TestCLIRejectsNestedNameBeforeAndAfterInstall(t *testing.T) {
	home := sandbox(t)
	alias := filepath.Join(home, ".agents", "skills", "team", "weekly", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(alias), 0700); err != nil {
		t.Fatal(err)
	}
	block := func() {
		if err := os.WriteFile(alias, []byte("---\nname: report-progress\ndescription: Weekly\n---\n"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"install", "--dry-run"}, {"install"}, {"doctor"}} {
			r := query(t, 1, append(args, "--tool", "codex", "--pack", "all")...)
			if r.Applied || r.Plan.Conflicts != 1 || !strings.Contains(r.Plan.Entries[0].Problem, "team/weekly/SKILL.md") {
				t.Fatalf("unexpected conflict diagnostics %+v", r)
			}
		}
	}
	block()
	if _, err := os.Lstat(filepath.Join(home, ".dev-workflows")); !os.IsNotExist(err) {
		t.Fatal("conflict wrote a registration")
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	query(t, 0, "install", "--tool", "codex", "--pack", "all")
	block()
	empty(t, ".")
}

func TestExplicitToolAndBadHome(t *testing.T) {
	sandbox(t)
	r := query(t, 0, "install", "--tool", "cursor", "--tool", "claude-code", "--pack", "product", "--pack", "product")
	if len(r.Plan.Entries) != 4 || len(r.Clients) != 2 {
		t.Fatal("repeated flags")
	}
	for _, bad := range []string{"", "relative", "./x/.."} {
		t.Setenv("HOME", bad)
		t.Setenv("USERPROFILE", bad)
		query(t, 1, "install", "--tool", "codex")
	}
	empty(t, ".")
}

func fakePrograms(t *testing.T, home string, names ...string) {
	t.Helper()
	for _, name := range names {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		writeLocal(t, home, "bin/"+name, []byte("fixture"))
		if err := os.Chmod(filepath.Join(home, "bin", name), 0700); err != nil {
			t.Fatal(err)
		}
	}
}
