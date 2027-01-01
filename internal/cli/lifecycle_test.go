package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"dev-workflows/docs"
)

const cursorPlugin = ".cursor/plugins/local/dev-workflows-guidance"

var allTools = []string{"--tool", "codex", "--tool", "claude-code", "--tool", "cursor", "--pack", "all"}

func writeLocal(t *testing.T, home, name string, data []byte) {
	t.Helper()
	dest := filepath.Join(home, name)
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func readLocal(t *testing.T, home, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(home, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func tree(t *testing.T, home string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(home, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		var data []byte
		if fi.Mode().IsRegular() {
			data, err = os.ReadFile(name)
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			dest, e := os.Readlink(name)
			err = e
			data = []byte(dest)
		}
		if err != nil {
			return err
		}
		out[name] = fmt.Sprintf("%v %x", fi.Mode(), sha256.Sum256(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, home string, before map[string]string) {
	t.Helper()
	if got := tree(t, home); !reflect.DeepEqual(before, got) {
		for name, value := range before {
			if got[name] != value {
				t.Errorf("lost or changed %s", name)
			}
		}
		for name := range got {
			if before[name] == "" {
				t.Errorf("unexpected %s", name)
			}
		}
		t.FailNow()
	}
}

func TestManagerAndDefaultGuidanceRoundTrip(t *testing.T) {
	home := sandbox(t)
	for _, name := range []string{".zshrc", ".zprofile", ".codex/config.toml", ".claude/CLAUDE.md", ".claude/settings.json", ".claude/rules/team.md", ".cursor/hooks.json", ".cursor/plugins/local/other/plugin.json", ".agents/skills/custom/README.md"} {
		writeLocal(t, home, name, []byte("my existing setting\n"))
	}
	if err := os.MkdirAll(filepath.Join(home, ".local/bin"), 0755); err != nil {
		t.Fatal(err)
	}
	before := tree(t, home)
	args := append([]string{"install"}, allTools...)
	preview := query(t, 0, append(args, "--dry-run")...)
	sameTree(t, home, before)
	got := query(t, 0, args...)
	if !reflect.DeepEqual(preview.Plan.Changes, got.Plan.Changes) || got.Plan.Count != 64 || got.Plan.Manager.OnPath || got.Plan.Manager.Status != "installed" {
		t.Fatal("manager or preview mismatch")
	}
	for _, s := range got.Plan.Guidance {
		if s.Status != "installed" || s.Runtime != "unverified" {
			t.Fatal("runtime must not be inferred", s)
		}
	}
	raw := call(t, 0, "guidance")
	if raw != docs.Guidance || query(t, 0, "guidance").Guidance != raw {
		t.Fatal("different instructions")
	}
	for _, name := range []string{".codex/AGENTS.md", ".claude/rules/dev-workflows.md", cursorPlugin + "/rules/dev-workflows.mdc"} {
		data := readLocal(t, home, name)
		if !bytes.HasSuffix(data, []byte(raw)) {
			t.Fatalf("instructions differ in %s", name)
		}
		if strings.HasSuffix(name, ".mdc") && !bytes.Contains(data, []byte("\nalwaysApply: true\n")) {
			t.Fatal("rule not global")
		}
	}
	var plugin map[string]any
	if json.Unmarshal(readLocal(t, home, cursorPlugin+"/.cursor-plugin/plugin.json"), &plugin) != nil || plugin["name"] != "dev-workflows-guidance" || plugin["version"] != got.Version || plugin["skills"] != nil {
		t.Fatal("invalid Cursor manifest", plugin)
	}
	manager := got.Plan.Manager.Path
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil || !bytes.Equal(data, readLocal(t, home, manager)) {
		t.Fatal("wrong management binary")
	}
	t.Setenv("PATH", filepath.Join(home, ".dev-workflows/manager"))
	if !query(t, 0, "doctor").Plan.Manager.OnPath {
		t.Fatal("missing PATH check")
	}
	if len(query(t, 0, "version").Installed) != 15 {
		t.Fatal("version list missing")
	}
	current := tree(t, home)
	for _, cmd := range [][]string{{"update", "--version", "0.1.8"}, {"uninstall", "--dry-run"}, args, {"doctor"}} {
		query(t, 0, cmd...)
		sameTree(t, home, current)
	}
	query(t, 0, "uninstall")
	sameTree(t, home, before)
	empty(t, ".")
}

func TestGuidanceModesAndUserFiles(t *testing.T) {
	home := sandbox(t)
	for _, name := range []string{".codex/AGENTS.override.md", ".codex/hooks.json", ".claude/rules/dev-workflows.md", cursorPlugin + "/notes.md"} {
		writeLocal(t, home, name, []byte(docs.Guidance))
	}
	before := tree(t, home)
	args := append([]string{"install"}, allTools...)
	q := query(t, 1, append(args, "--guidance", "required")...)
	if q.Plan.Conflicts != 3 {
		t.Fatalf("expected three problems, got %v", q.Plan.Problems)
	}
	sameTree(t, home, before)
	q = query(t, 0, args...)
	if len(q.Plan.Guidance) != 3 {
		t.Fatal(q)
	}
	for _, g := range q.Plan.Guidance {
		if g.Status != "blocked" || g.Reason == "" {
			t.Fatal("expected fallback", g)
		}
	}
	installed := tree(t, home)
	query(t, 1, "update", "--guidance", "required")
	query(t, 1, "update", "--tool", "codex", "--codex-hook")
	query(t, 0, "doctor")
	sameTree(t, home, installed)
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestGuidanceOptOutSurvivesAddingPacksAndRollback(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--tool", "codex", "--guidance", "off")
	query(t, 0, "install", "--tool", "codex", "--pack", "design")
	if g := query(t, 0, "doctor").Plan.Guidance[0]; g.Status != "off" {
		t.Fatal(g)
	}
	before := tree(t, home)
	query(t, 0, "update", "--guidance", "auto", "--dry-run")
	sameTree(t, home, before)
	result := query(t, 0, "update", "--guidance", "auto")
	if result.Plan.Checkpoint != "save" {
		t.Fatal("missing checkpoint")
	}
	current := tree(t, home)
	query(t, 0, "update")
	query(t, 0, "rollback", "--dry-run")
	sameTree(t, home, current)
	query(t, 0, "rollback")
	sameTree(t, home, before)
	query(t, 1, "rollback")
	query(t, 0, "update", "--guidance", "required")
	query(t, 0, "update", "--guidance", "off")
	query(t, 0, "rollback")
	if string(readLocal(t, home, ".codex/AGENTS.md")) != docs.Guidance {
		t.Fatal("missing rule after rollback")
	}
}

func TestOptInCodexSessionHook(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shell hook adapter on Windows")
	}
	home := filepath.Join(sandbox(t), "developer's folder")
	t.Setenv("HOME", home)
	writeLocal(t, home, ".codex/AGENTS.md", []byte("team"))
	base := tree(t, home)
	r := query(t, 0, "install", "--tool", "codex")
	if r.Plan.Guidance[0].Status != "blocked" {
		t.Fatal("should not write an automatic hook")
	}
	installed := tree(t, home)
	r = query(t, 0, "update", "--tool", "codex", "--codex-hook")
	if r.Plan.Guidance[0].Method != "session-start" || !strings.Contains(r.Plan.Guidance[0].Reason, "/hooks") {
		t.Fatal(r)
	}
	var cfg struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, Command string }
		}
	}
	if err := json.Unmarshal(readLocal(t, home, ".codex/hooks.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	hook := cfg.Hooks["SessionStart"][0].Hooks[0]
	if hook.Type != "command" || !strings.Contains(hook.Command, "developer'\"'\"'s folder") || !strings.HasSuffix(hook.Command, "/dev-workflows' guidance") {
		t.Fatal(hook)
	}
	query(t, 0, "rollback")
	sameTree(t, home, installed)
	query(t, 0, "uninstall")
	sameTree(t, home, base)
}

func TestPartialUninstallPreservesDependenciesAndExtraFiles(t *testing.T) {
	home := sandbox(t)
	query(t, 0, append([]string{"install"}, allTools...)...)
	installed := tree(t, home)
	for _, args := range [][]string{
		{"uninstall", "--tool", "codex"}, {"uninstall", "--tool", "claude-code", "--pack", "core"},
		{"uninstall", "--tool", "codex", "--pack", "quality"},
	} {
		query(t, 1, args...)
		sameTree(t, home, installed)
	}
	r := query(t, 0, "uninstall", "--tool", "cursor", "--pack", "quality")
	if r.Plan.Removed != 2 || len(r.Plan.Entries) != 1 {
		t.Fatal("should remove only the selected receipt and binding")
	}
	query(t, 0, "doctor")
	query(t, 0, "uninstall", "--tool", "codex", "--pack", "quality")
	query(t, 0, "doctor")
	query(t, 0, "uninstall", "--tool", "cursor")
	query(t, 0, "uninstall", "--tool", "codex")
	if got := query(t, 0, "doctor"); len(got.Plan.Entries) != 5 || got.Plan.Manager.Status != "installed" {
		t.Fatal("lost remaining client")
	}
	extra := ".claude/skills/report-progress/local-notes.md"
	writeLocal(t, home, extra, []byte("keep me"))
	query(t, 0, "uninstall", "--tool", "claude-code")
	if string(readLocal(t, home, extra)) != "keep me" {
		t.Fatal("deleted user notes")
	}
	query(t, 1, "install", "--tool", "claude-code")
}

func TestProtectedPathsAndDamagedRecordsAbortAllChanges(t *testing.T) {
	home := sandbox(t)
	r := query(t, 0, append([]string{"install"}, allTools...)...)
	query(t, 0, "update", "--guidance", "off")
	query(t, 0, "update", "--guidance", "auto")
	for _, name := range []string{
		".agents/skills/report-progress/SKILL.md", ".claude/skills/assess-project/SKILL.md",
		".codex/AGENTS.md", ".claude/rules/dev-workflows.md", cursorPlugin + "/rules/dev-workflows.mdc",
		cursorPlugin + "/.cursor-plugin/plugin.json", ".dev-workflows/installs/codex/core.json",
		".dev-workflows/state.json", ".dev-workflows/previous.json", r.Plan.Manager.Path,
	} {
		t.Run(name, func(t *testing.T) {
			saved := readLocal(t, home, name)
			writeLocal(t, home, name, []byte("manual edit"))
			defer writeLocal(t, home, name, saved)
			edited := tree(t, home)
			for _, cmd := range []string{"doctor", "update", "rollback", "uninstall"} {
				query(t, 1, cmd)
				sameTree(t, home, edited)
			}
		})
	}
	query(t, 0, "doctor")
}

func TestIndependentManagerAndPreexistingExecutable(t *testing.T) {
	home := sandbox(t)
	r := query(t, 0, "install", "--manager-only", "--dry-run")
	path := r.Plan.Manager.Path
	if r.Plan.Count != 4 || len(r.Plan.Entries) != 0 {
		t.Fatal(r.Plan)
	}
	empty(t, home)
	writeLocal(t, home, path, []byte("another application"))
	base := tree(t, home)
	query(t, 1, "install", "--manager-only")
	query(t, 1, "install", "--tool", "cursor")
	sameTree(t, home, base)
	if err := os.Remove(filepath.Join(home, path)); err != nil {
		t.Fatal(err)
	}
	writeLocal(t, home, ".zshrc", []byte("# do not edit"))
	base = tree(t, home)
	query(t, 0, "install", "--manager-only")
	if got := query(t, 0, "doctor"); len(got.Plan.Entries) > 0 || got.Plan.Manager.Status != "installed" {
		t.Fatal("manager-only diagnostic should not require client skills")
	}
	if got := query(t, 0, "install", "--manager-only"); len(got.Plan.Changes) > 0 {
		t.Fatal("manager reinstalled")
	}
	query(t, 0, "uninstall")
	sameTree(t, home, base)
}

func TestUnsupportedLifecycleArgumentsAreReadOnly(t *testing.T) {
	home := sandbox(t)
	for _, args := range [][]string{
		{"install", "--guidance", "on"}, {"update", "--guidance", ""}, {"install", "--codex-hook", "--guidance", "off"},
		{"install", "--manager-only", "--tool", "cursor"}, {"install", "--manager-only", "--pack", "all"},
		{"rollback", "--version", "0.1.2"}, {"rollback", "--tool", "cursor"}, {"recover", "--pack", "all"},
		{"update", "--version", "0.1.2"}, {"update", "--version", "latest"}, {"update", "--scope", "project"},
		{"uninstall", "--force"}, {"uninstall", "--guidance", "off"}, {"guidance", "--pack", "quality"},
	} {
		query(t, 2, args...)
	}
	for _, args := range [][]string{
		{"install", "--tool", "cursor", "--codex-hook"}, {"update"}, {"uninstall"}, {"recover"}, {"rollback"},
	} {
		query(t, 1, args...)
	}
	empty(t, home)
}

func TestCustomProfilesAndLinksAreNeverFollowed(t *testing.T) {
	home := sandbox(t)
	custom := t.TempDir()
	t.Setenv("CODEX_HOME", custom)
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	args := []string{"install", "--tool", "codex", "--tool", "claude-code"}
	query(t, 1, append(args, "--guidance", "required")...)
	empty(t, home)
	r := query(t, 0, args...)
	for _, g := range r.Plan.Guidance {
		if g.Status != "blocked" {
			t.Fatal(g)
		}
	}
	query(t, 0, "uninstall")
	empty(t, home)
	empty(t, custom)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if err := os.Symlink(custom, filepath.Join(home, ".local")); err != nil {
		t.Skip(err)
	}
	before := tree(t, home)
	r = query(t, 0, args...)
	if !r.Plan.Manager.Shadowed || r.Plan.Manager.Activation != "" {
		t.Fatal(r.Plan.Manager)
	}
	query(t, 0, "uninstall")
	sameTree(t, home, before)
	empty(t, custom)
	if err := os.Symlink(custom, filepath.Join(home, ".dev-workflows")); err != nil {
		t.Fatal(err)
	}
	before = tree(t, home)
	query(t, 1, args...)
	sameTree(t, home, before)
	empty(t, custom)
}

func TestStandaloneCursorAndClaudeBackedCursorLifecycle(t *testing.T) {
	for _, provider := range []string{"cursor", "claude-code"} {
		t.Run(provider, func(t *testing.T) {
			home := sandbox(t)
			query(t, 0, "install", "--tool", provider, "--tool", "cursor", "--pack", "all")
			d := query(t, 0, "doctor", "--tool", "cursor")
			for _, e := range d.Plan.Entries {
				if string(e.Source) != provider {
					t.Fatal(e.Source)
				}
			}
			query(t, 0, "update", "--tool", "cursor")
			query(t, 0, "uninstall")
			empty(t, home)
		})
	}
}

func TestFormerlyOwnedDirectoryCanBeReusedByUser(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--tool", "codex", "--tool", "claude-code")
	query(t, 0, "uninstall", "--tool", "claude-code")
	userDir := filepath.Join(home, ".claude/rules")
	if err := os.MkdirAll(userDir, 0755); err != nil {
		t.Fatal(err)
	}
	query(t, 0, "uninstall")
	empty(t, userDir)
}

func TestRollbackPreflightsReactivatedRules(t *testing.T) {
	for _, tc := range []struct{ tool, occupied string }{
		{"codex", ".codex/AGENTS.override.md"},
		{"cursor", cursorPlugin + "/README.md"},
		{"claude-code", ".claude/rules/dev-workflows.md"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			home := sandbox(t)
			query(t, 0, "install", "--tool", tc.tool)
			query(t, 0, "update", "--guidance", "off")
			writeLocal(t, home, tc.occupied, []byte("owned by the user"))
			baseline := tree(t, home)
			for _, args := range [][]string{{"rollback", "--dry-run"}, {"rollback"}} {
				if q := query(t, 1, args...); q.Applied || q.Plan.Conflicts == 0 {
					t.Fatal("restored over a conflicting rule")
				}
				sameTree(t, home, baseline)
			}
			query(t, 0, "doctor")
		})
	}
}

func TestRollbackPreservesNewlyCreatedRuleDirectory(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--tool", "claude-code")
	query(t, 0, "update", "--guidance", "off")
	dir := filepath.Join(home, ".claude/rules")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	query(t, 0, "rollback")
	query(t, 0, "doctor")
	query(t, 0, "uninstall")
	empty(t, dir)
}

func TestMissingManagerStateBlocksAllModifications(t *testing.T) {
	home := sandbox(t)
	r := query(t, 0, append([]string{"install"}, allTools...)...)
	for _, name := range []string{".dev-workflows/state.json", r.Plan.Manager.Path} {
		if err := os.Remove(filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
		now := tree(t, home)
		for _, args := range [][]string{{"doctor"}, {"uninstall", "--dry-run"}, {"uninstall"}, {"install", "--manager-only"}, {"update"}, {"rollback"}} {
			if q := query(t, 1, args...); q.Applied || q.Plan.Conflicts == 0 {
				t.Fatal(args)
			}
			sameTree(t, home, now)
		}
	}
}

func TestUnrelatedFilesInReceiptFoldersDoNotRegisterClients(t *testing.T) {
	home := sandbox(t)
	notes := []string{".dev-workflows/installs/claude-code/.DS_Store", ".dev-workflows/shared/cursor/README.md", ".dev-workflows/installs/codex/notes.json"}
	for _, name := range notes {
		writeLocal(t, home, name, []byte("keep"))
	}
	before := tree(t, home)
	query(t, 0, "install", "--manager-only")
	query(t, 0, "doctor")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
	query(t, 0, append([]string{"install"}, allTools...)...)
	query(t, 0, "uninstall", "--tool", "claude-code", "--tool", "cursor")
	if r := query(t, 0, "doctor"); len(r.Plan.Entries) != 5 {
		t.Fatal("phantom registration")
	}
	query(t, 0, "update")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestPackOnlySelectionUsesInstalledTools(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--tool", "claude-code", "--tool", "cursor", "--pack", "quality", "--guidance", "off")
	query(t, 0, "install", "--tool", "codex", "--pack", "design", "--guidance", "off")
	before := tree(t, home)
	query(t, 1, "uninstall", "--pack", "quality", "--tool", "codex")
	query(t, 1, "update", "--pack", "product")
	sameTree(t, home, before)
	for _, args := range [][]string{{"update", "--pack", "quality", "--guidance", "auto"}, {"uninstall", "--tool", "all", "--pack", "quality"}} {
		q := query(t, 0, args...)
		if len(q.Plan.Entries) != 2 || len(q.Plan.Guidance) != 2 {
			t.Fatal(q.Plan.Entries, q.Plan.Guidance)
		}
		for _, entry := range q.Plan.Entries {
			if entry.Tool == "codex" || entry.Pack != "quality" {
				t.Fatal("wrong target")
			}
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".codex/AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("unexpected codex rule")
	}
	query(t, 0, "doctor")
}
