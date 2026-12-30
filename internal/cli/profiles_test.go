package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCustomProfilesRequireExplicitSelectionAndRemainBound(t *testing.T) {
	home := sandbox(t)
	claude, codex := "profiles/工作 Claude/.claude", "profiles/codex-work"
	for _, name := range []string{claude + "/settings.json", codex + "/config.toml", ".codex/AGENTS.md", ".claude/rules/dev-workflows.md", ".claude/settings.json"} {
		writeLocal(t, home, name, []byte("user content"))
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, claude))
	t.Setenv("CODEX_HOME", filepath.Join(home, codex))
	before := tree(t, home)
	opts := []string{"--tool", "codex", "--tool", "claude-code"}
	out := wizard(t, "y\nq\n", opts...)
	containsAll(t, out, "l custom", "l standard", "取消")
	if strings.Contains(out, `\n`) {
		t.Fatal("profile options need real line breaks", out)
	}
	query(t, 1, "setup", "--tool", "claude-code", "--yes")
	query(t, 1, "setup", "--tool", "claude-code", "--dry-run")
	query(t, 2, "setup", "--profile-mode", "unknown", "--dry-run")
	query(t, 2, "install", "--manager-only", "--profile-mode", "custom")
	preview := query(t, 0, append([]string{"setup", "--dry-run", "--profile-mode", "custom"}, opts...)...)
	if preview.Clients[0].Root != ".agents/skills" || preview.Clients[1].Root != claude+"/skills" {
		t.Fatal(preview.Clients)
	}
	sameTree(t, home, before)
	out = wizard(t, "l custom\nd\ny\n", opts...)
	containsAll(t, out, "~/.agents/skills", "~/"+claude+"/skills/report-progress/SKILL.md", "~/"+codex+"/AGENTS.md", "~/"+claude+"/rules/dev-workflows.md", "本次复核 12/12")
	if strings.Contains(out, `\n`) {
		t.Fatal("profile roots need real line breaks", out)
	}
	r := query(t, 0, "doctor")
	if len(r.Verification) != 2 || r.Status != "installed" || !reflect.DeepEqual(preview.Plan.Profiles, r.Plan.Profiles) {
		t.Fatal(r.Verification)
	}
	saved := tree(t, home)
	query(t, 1, "install", "--tool", "claude-code", "--profile-mode", "standard")
	query(t, 0, "update", "--guidance", "off")
	query(t, 0, "rollback")
	sameTree(t, home, saved)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "other"))
	for _, cmd := range []string{"doctor", "update", "uninstall", "optimize"} {
		r := query(t, 1, cmd)
		if !strings.Contains(r.Error, "CLAUDE_CONFIG_DIR") {
			t.Fatal(r.Error)
		}
		sameTree(t, home, saved)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, claude))
	query(t, 0, "uninstall", "--tool", "codex")
	if r := query(t, 0, "doctor"); len(r.Plan.Profiles) != 1 || r.Plan.Profiles["claude-code"] != claude {
		t.Fatal(r.Plan.Profiles)
	}
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestCustomClaudeIsNotACursorProvider(t *testing.T) {
	home := sandbox(t)
	writeLocal(t, home, "profiles/claude/settings.json", []byte("{}"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "profiles/claude"))
	before := tree(t, home)
	r := query(t, 0, "install", "--tool", "claude-code", "--tool", "cursor", "--profile-mode", "custom")
	if len(r.Plan.Entries) != 2 || r.Plan.Entries[1].Source != "cursor" {
		t.Fatal(r.Plan.Entries)
	}
	if q := query(t, 0, "optimize", "--dry-run"); len(q.Plan.Changes) > 0 {
		t.Fatal(q.Plan.Changes)
	}
	query(t, 0, "install", "--tool", "codex")
	query(t, 0, "optimize")
	query(t, 0, "rollback")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}

func TestPersonalOrUnsafeCustomDirectoryNeverWritten(t *testing.T) {
	home := sandbox(t)
	outside := t.TempDir()
	for _, dir := range []string{".ssh", "work/.git", "safe", "nested/user", "profiles/shared", ".dev-workflows/shell"} {
		writeLocal(t, home, dir+"/sample", []byte("personal"))
	}
	writeLocal(t, home, "safe/commands/report-progress.md", []byte("personal"))
	writeLocal(t, home, "nested/user/skills/another/SKILL.md", []byte("---\nname: report-progress\n---\n"))
	dirs := []string{"relative", outside, home}
	for _, dir := range []string{"missing", ".ssh", "work", "safe", "nested/user", ".dev-workflows/shell"} {
		dirs = append(dirs, filepath.Join(home, dir))
	}
	if os.Symlink(outside, filepath.Join(home, "link")) == nil {
		dirs = append(dirs, filepath.Join(home, "link"))
	}
	before := tree(t, home)
	for _, dir := range dirs {
		t.Setenv("CLAUDE_CONFIG_DIR", dir)
		query(t, 1, "setup", "--tool", "claude-code", "--profile-mode", "custom", "--yes")
		sameTree(t, home, before)
		empty(t, outside)
	}
	t.Setenv("CODEX_HOME", filepath.Join(home, "profiles"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "profiles/shared"))
	query(t, 1, "install", "--tool", "codex", "--tool", "claude-code", "--profile-mode", "custom")
	sameTree(t, home, before)
}
