package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func console(t *testing.T, input string, code int, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if got := RunConsole(args, strings.NewReader(input), &out, &out, true); got != code {
		t.Fatalf("%v returned %d (want %d)\n%s", args, got, code, out.String())
	}
	return out.String()
}

func TestMutationsConfirmSamePlanAndCancelSafely(t *testing.T) {
	home := sandbox(t)
	cancelCheck := func(cmd ...string) {
		t.Helper()
		before := tree(t, home)
		for _, input := range []string{"", "\n", "q\n", "dev-workflows uninstall --yes\n", "y yes\n"} {
			out := console(t, input, 0, cmd...)
			containsAll(t, out, "即将执行 "+cmd[0], "预览结束", "已取消")
			sameTree(t, home, before)
		}
		out := console(t, "y\n", 0, append(cmd, "--dry-run")...)
		if strings.Contains(out, "即将执行") {
			t.Fatal("preview prompted")
		}
		console(t, "", 2, append(cmd, "--yes", "--dry-run")...)
		sameTree(t, home, before)
	}
	cancelCheck("install", "--tool", "cursor")
	containsAll(t, console(t, "y\n", 0, "install", "--tool", "cursor"), "本次复核 4/4")
	console(t, "", 0, "install", "--tool", "codex", "--yes")
	cancelCheck("update", "--guidance", "off")
	console(t, "y\n", 0, "update", "--guidance", "off")
	cancelCheck("optimize")
	containsAll(t, console(t, "n\n", 0, "optimize"), "取代上一份", "拟移除", "已取消")
	cancelCheck("rollback")
	console(t, "y\n", 0, "rollback")
	cancelCheck("uninstall")
	containsAll(t, console(t, "y\n", 0, "uninstall"), "已核对变更")
	empty(t, home)
}

func TestSessionHandshakeOnlyFollowsVerifiedInstall(t *testing.T) {
	home := sandbox(t)
	base := []string{"setup", "--tool", "codex", "--shell-setup"}
	for _, args := range [][]string{nil, {"--help"}, {"--dry-run"}, {"--dry-run", "--json"}} {
		console(t, "q\n", 0, append(base, args...)...)
		empty(t, home)
	}
	console(t, "y\n", SessionReady, base...)
	current := tree(t, home)
	console(t, "y\n", SessionReady, base...)
	console(t, "q\n", 0, base...)
	console(t, "", 0, append(base, "--yes", "--json")...)
	sameTree(t, home, current)
	console(t, "c off\ny\n", 0, base...)
	query(t, 0, "uninstall")
	empty(t, home)
	writeLocal(t, home, ".agents/skills/report-progress/SKILL.md", []byte("personal"))
	before := tree(t, home)
	console(t, "", 1, append(base, "--yes")...)
	sameTree(t, home, before)
}

func TestKeepDoesNotDisableOrIntroduceRules(t *testing.T) {
	home := sandbox(t)
	out := wizard(t, "g keep\ny\n", "--tool", "codex")
	containsAll(t, out, "保留现状", "未启用")
	if _, err := os.Lstat(filepath.Join(home, ".codex/AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	query(t, 0, "update", "--tool", "codex", "--guidance", "auto")
	before := tree(t, home)
	out = wizard(t, "g keep\ny\n", "--tool", "codex")
	containsAll(t, out, "已写入", "无需变更")
	query(t, 0, "update", "--guidance", "keep")
	sameTree(t, home, before)
	out = wizard(t, "g off\nq\n", "--tool", "codex")
	containsAll(t, out, "将停用并移除 1 个托管文件", "~/.codex/AGENTS.md", "清除上次回滚快照")
	sameTree(t, home, before)
	query(t, 2, "install", "--tool", "codex", "--guidance", "keep", "--codex-hook")
	out = wizard(t, "g off\ny\n", "--tool", "codex")
	containsAll(t, out, "已移除", "未启用")
	query(t, 0, "uninstall")
	empty(t, home)
}

func TestScopeIsDistinctFromTotalRegistration(t *testing.T) {
	home := sandbox(t)
	first := query(t, 0, "setup", "--tool", "codex", "--tool", "cursor", "--yes")
	for _, v := range first.Verification {
		if v.Registered != 12 || v.Added != 12 || v.Preserved != 0 {
			t.Fatal(v)
		}
	}
	before := tree(t, home)
	out := wizard(t, "t 1,3\np 4,5\ny\n", "--tool", "codex")
	containsAll(t, out, "本次复核 9/9", "新增 0", "保留未选 3", "已登记总计 12")
	if strings.Contains(out, "12/12") {
		t.Fatal("unselected packs counted as verified")
	}
	for _, cmd := range [][]string{{"setup", "--yes"}, {"doctor"}} {
		r := query(t, 0, append(cmd, "--tool", "codex", "--tool", "cursor", "--pack", "engineering", "--pack", "quality")...)
		if len(r.Verification) != 2 {
			t.Fatal(r)
		}
		for _, v := range r.Verification {
			if v.Verified != 9 || v.Total != 9 || v.Preserved != 3 || v.Added != 0 || v.Registered != 12 {
				t.Fatal(v)
			}
		}
	}
	sameTree(t, home, before)
	query(t, 0, "uninstall")
	query(t, 0, "install", "--tool", "codex")
	r := query(t, 0, "install", "--tool", "codex", "--pack", "engineering", "--pack", "quality")
	if v := r.Verification[0]; v.Added != 5 || v.Registered != 9 || v.Verified != 9 {
		t.Fatal(v)
	}
}

func TestDoctorFreshAndDamagedStates(t *testing.T) {
	home := sandbox(t)
	fakePrograms(t, home, "claude")
	before := tree(t, home)
	for _, args := range [][]string{{"doctor"}, {"doctor", "--tool", "cursor", "--pack", "all"}} {
		r := query(t, 1, args...)
		if r.Status != "not-installed" || !strings.Contains(r.Error, "setup") {
			t.Fatal(r)
		}
		out := call(t, 1, args...)
		if strings.Contains(out, "update --") || strings.Contains(out, "install --") || strings.Count(out, " setup") != 1 {
			t.Fatal(out)
		}
	}
	sameTree(t, home, before)
	query(t, 0, "install", "--manager-only")
	if r := query(t, 0, "doctor"); r.Status != "installed" || len(r.Verification) > 0 {
		t.Fatal(r)
	}
	query(t, 0, "install", "--tool", "codex")
	if r := query(t, 1, "doctor", "--tool", "codex", "--pack", "all"); r.Status != "incomplete" {
		t.Fatal(r)
	}
	writeLocal(t, home, ".agents/skills/report-progress/SKILL.md", []byte("personal"))
	if r := query(t, 1, "doctor"); r.Status != "conflict" {
		t.Fatal(r)
	}
	if err := os.Remove(filepath.Join(home, ".dev-workflows/installs/codex/core.json")); err != nil {
		t.Fatal(err)
	}
	if r := query(t, 1, "doctor"); r.Status != "incomplete" {
		t.Fatal(r)
	}
}

func TestWeakDetectionDoesNotSelectAndRegisteredClientsRemainManageable(t *testing.T) {
	home := sandbox(t)
	writeLocal(t, home, ".claude/settings.json", []byte("{}"))
	fakePrograms(t, home, "codex")
	before := tree(t, home)
	r := query(t, 0, "setup", "--dry-run")
	if r.Clients[1].Confidence != "weak" || r.Clients[1].Selected {
		t.Fatal(r.Clients)
	}
	sameTree(t, home, before)
	fakePrograms(t, home, "claude")
	if r = query(t, 0, "setup", "--dry-run"); r.Clients[1].Confidence != "strong" || !r.Clients[1].Selected {
		t.Fatal(r.Clients)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.Remove(filepath.Join(home, "bin", name)); err != nil {
		t.Fatal(err)
	}
	out := wizard(t, "t 2\ny\n")
	containsAll(t, out, "仅检测到配置目录", "本次复核 12/12")
	if r = query(t, 0, "setup", "--dry-run"); r.Clients[1].Selected || !r.Clients[1].Registered {
		t.Fatal(r.Clients)
	}
	if r = query(t, 0, "doctor"); len(r.Verification) != 1 || r.Verification[0].Tool != "claude-code" {
		t.Fatal(r.Verification)
	}
	query(t, 0, "update")
	query(t, 0, "uninstall")
	sameTree(t, home, before)
}
