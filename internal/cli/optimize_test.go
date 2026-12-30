package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const standaloneProgress = ".cursor/skills/report-progress/SKILL.md"

func standalone(t *testing.T, provider string) string {
	t.Helper()
	home := sandbox(t)
	query(t, 0, "install", "--tool", "cursor", "--pack", "all")
	original := tree(t, filepath.Join(home, ".cursor"))
	r := query(t, 0, "setup", "--tool", provider, "--yes")
	if len(r.Plan.Optimizations) != 5 {
		t.Fatal(r.Plan.Optimizations)
	}
	sameTree(t, filepath.Join(home, ".cursor"), original)
	return home
}

func TestOptimizeExplicitOnlySupportsRollbackAndNoOp(t *testing.T) {
	for _, provider := range []string{"codex", "claude-code"} {
		t.Run(provider, func(t *testing.T) {
			home := standalone(t, provider)
			before := tree(t, home)
			containsAll(t, call(t, 0, "doctor"), "optimize --dry-run")
			preview := query(t, 0, "optimize", "--dry-run")
			if preview.Plan.Removed != 12 || len(preview.Plan.Optimizations) != 5 {
				t.Fatal("wrong standalone count")
			}
			sameTree(t, home, before)
			got := query(t, 0, "optimize")
			if !reflect.DeepEqual(preview.Plan.Changes, got.Plan.Changes) || got.Plan.Checkpoint != "save" {
				t.Fatal("plan drift")
			}
			after := tree(t, home)
			if _, err := os.Stat(filepath.Join(home, standaloneProgress)); !os.IsNotExist(err) {
				t.Fatal("copy still present")
			}
			for _, e := range query(t, 0, "doctor", "--tool", "cursor", "--pack", "all").Plan.Entries {
				if string(e.Source) != provider || e.State != "ok" {
					t.Fatal(e)
				}
			}
			if strings.Contains(call(t, 0, "doctor"), "optimize --dry-run") {
				t.Fatal("stale suggestions")
			}
			query(t, 1, "uninstall", "--tool", provider)
			containsAll(t, call(t, 0, "optimize"), "没有可合并")
			query(t, 0, "rollback", "--dry-run")
			sameTree(t, home, after)
			query(t, 0, "rollback")
			sameTree(t, home, before)
			query(t, 0, "uninstall")
			empty(t, home)
		})
	}
}
func TestOptimizeScopePrefersCodexAndPreservesOtherPacks(t *testing.T) {
	home := standalone(t, "claude-code")
	query(t, 0, "install", "--tool", "codex", "--pack", "all")
	before := tree(t, home)
	p := query(t, 0, "optimize", "--pack", "quality").Plan
	if len(p.Optimizations) != 1 || p.Optimizations[0].Provider != "codex" || p.Removed != 2 {
		t.Fatal(p.Optimizations)
	}
	readLocal(t, home, standaloneProgress)
	if len(query(t, 0, "doctor").Plan.Optimizations) != 4 {
		t.Fatal("wrong remaining packs")
	}
	query(t, 0, "rollback")
	sameTree(t, home, before)
}
func TestOptimizeProtectsLocalAdditionsAndChangedReceipts(t *testing.T) {
	for _, name := range []string{
		standaloneProgress, ".cursor/skills/report-progress/extra.md", ".agents/skills/report-progress/SKILL.md",
		".dev-workflows/installs/codex/core.json", ".dev-workflows/installs/cursor/core.json",
		".dev-workflows/shared/cursor/core.json", ".cursor/commands/report-progress.md",
	} {
		t.Run(name, func(t *testing.T) {
			home := standalone(t, "codex")
			writeLocal(t, home, name, []byte("personal"))
			before := tree(t, home)
			query(t, 1, "optimize", "--dry-run")
			query(t, 1, "optimize")
			sameTree(t, home, before)
		})
	}
}
func TestOptimizeRollbackStopsOnReusedDirectory(t *testing.T) {
	home := standalone(t, "codex")
	query(t, 0, "optimize")
	writeLocal(t, home, ".cursor/skills/report-progress/my-work.md", []byte("keep"))
	before := tree(t, home)
	query(t, 1, "rollback")
	sameTree(t, home, before)
}
