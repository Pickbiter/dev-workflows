package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

func wizard(t *testing.T, input string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if code := RunWithInput(append([]string{"setup"}, args...), strings.NewReader(input), &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	return out.String()
}

func containsAll(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %s", part, text)
		}
	}
}

func TestSetupPreviewsWithoutWrites(t *testing.T) {
	home := sandbox(t)
	for _, input := range []string{"", "\n", "q\n", "T ALL\np 3,4\ng off\nc off\nd\nn\n", "t auto\np\n", "t\n3\np all\nd\nq\n", "d\nc\ng\n?\ny notyet\nq\n"} {
		out := wizard(t, input, "--tool", "codex")
		containsAll(t, out, "安装预览", "12 项技能", "讨论需求", "设计用户交互", "已取消")
		empty(t, home)
	}
	for _, args := range [][]string{
		{"setup"}, {"setup", "--yes", "--dry-run"}, {"install", "--yes", "--dry-run"}, {"setup", "--command-mode", "bin", "--yes"},
		{"setup", "--manager-only"}, {"optimize", "--tool", "cursor"}, {"optimize", "--guidance", "off"},
		{"doctor", "--command-mode", "auto"},
	} {
		query(t, 2, args...)
	}
	preview := query(t, 0, "setup", "--tool", "claude-code", "--dry-run")
	if preview.Applied || !preview.DryRun || len(preview.Plan.Entries) != 5 || len(preview.Verification) > 0 {
		t.Fatal("incorrect preview")
	}
	empty(t, home)
	empty(t, ".")
}

func TestSetupReplansAndVerifiesTheExactSelection(t *testing.T) {
	home := sandbox(t)
	out := wizard(t, "t 9\np xxx\nt 1，3,1\np\nengineering 5\ng off\nc off\nd\ny\n", "--tool", "claude-code")
	containsAll(t, out, "无法识别", "9 项技能", "~/.agents/skills/implement-feature/SKILL.md", "9/9", "$report-progress", "重载窗口", "未启用")
	if strings.Contains(out, "12/12") {
		t.Fatal("incorrect postflight")
	}
	checked := query(t, 0, "doctor")
	if len(checked.Verification) != 2 || checked.Verification[0].Tool != "codex" || checked.Verification[1].Tool != "cursor" {
		t.Fatal(checked.Verification)
	}
	for _, v := range checked.Verification {
		if v.Runtime != "unverified" || v.Verified != 9 || v.Total != 9 || v.Guidance != "off" {
			t.Fatal(v)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); !os.IsNotExist(err) {
		t.Fatal("unselected client written")
	}
	query(t, 1, "doctor", "--tool", "codex", "--pack", "all")
	empty(t, ".")
}

func TestSetupYesAllAndLegacyCoreDefault(t *testing.T) {
	home := sandbox(t)
	r := query(t, 0, "setup", "--tool", "codex", "--tool", "claude-code", "--tool", "cursor", "--yes")
	if !r.Applied || r.Command != "setup" || len(r.Verification) != 3 {
		t.Fatal(r)
	}
	for _, item := range r.Verification {
		if item.Verified != 12 || item.Total != 12 || item.Guidance != "installed" || item.Runtime != "unverified" {
			t.Fatal(item)
		}
	}
	c, err := skills.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := query(t, 0, "doctor").Plan
	if err := checkInstall(*p, c, adapters.Tools, c.Packs()); err != nil {
		t.Fatal(err)
	}
	p.Entries = p.Entries[:len(p.Entries)-1]
	if checkInstall(*p, c, adapters.Tools, c.Packs()) == nil {
		t.Fatal("silent scope loss")
	}
	before := tree(t, home)
	containsAll(t, wizard(t, "t all\ny\n"), "12/12", "/report-progress", "无需变更")
	sameTree(t, home, before)
	query(t, 0, "uninstall")
	empty(t, home)
	small := query(t, 0, "install", "--tool", "codex")
	if len(small.Verification) != 1 || small.Verification[0].Total != 4 {
		t.Fatal("install must keep core default")
	}
}

func TestSetupExistingRulesAndConflictsStayPersonal(t *testing.T) {
	home := sandbox(t)
	personal := []byte("keep me\n")
	writeLocal(t, home, ".codex/AGENTS.md", personal)
	before := tree(t, home)
	out := wizard(t, "y\nq\n", "--tool", "codex", "--guidance", "required")
	containsAll(t, out, "暂不能安装", "取消")
	sameTree(t, home, before)
	out = wizard(t, "g auto\ny\n", "--tool", "codex", "--guidance", "required")
	containsAll(t, out, "12/12", "已跳过", "AGENTS.md")
	if !bytes.Equal(readLocal(t, home, ".codex/AGENTS.md"), personal) {
		t.Fatal("personal guidance overwritten")
	}
	query(t, 0, "uninstall")
	sameTree(t, home, before)
	writeLocal(t, home, ".agents/skills/report-progress/SKILL.md", personal)
	original := tree(t, home)
	out = wizard(t, "t 2\np 1\ny\n", "--tool", "codex")
	containsAll(t, out, "暂不能安装", "4/4", "/report-progress")
	query(t, 0, "uninstall")
	sameTree(t, home, original)
}

func TestCustomProfileAndUnselectedClientsAreVisible(t *testing.T) {
	home := sandbox(t)
	elsewhere := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", elsewhere)
	out := wizard(t, "l standard\ny\n", "--tool", "claude-code")
	containsAll(t, out, "CLAUDE_CONFIG_DIR", "12/12", "已跳过", "标准")
	if _, err := os.Stat(filepath.Join(home, ".claude/skills/report-progress/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	empty(t, elsewhere)
	out = call(t, 0, "doctor")
	containsAll(t, out, "未纳入本次范围", "未验证")
	old := tree(t, home)
	preview := query(t, 0, "setup", "--tool", "claude-code", "--dry-run")
	if !reflect.DeepEqual(old, tree(t, home)) || len(preview.Plan.Changes) > 0 {
		t.Fatal("rewrite")
	}
}
