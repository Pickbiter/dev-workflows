package install

import (
	"dev-workflows/internal/adapters"
	"testing"
)

func TestOptimizeAndRollbackSurviveInterruption(t *testing.T) {
	for _, op := range []string{"optimize", "rollback"} {
		t.Run(op, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			for _, client := range []Tool{adapters.Cursor, adapters.Codex} {
				runPlan(t, home, c, Request{Command: "install", Tools: []Tool{client}, Packs: []string{"core"}})
			}
			if op == "rollback" {
				runPlan(t, home, c, Request{Command: "optimize"})
			}
			before := snapshot(t, home)
			p := Prepare(home, c, Request{Command: op})
			n := len(p.batch.steps)
			if n < 4 {
				t.Fatal("incomplete transaction", p.Problems)
			}
			for _, stop := range []int{0, n / 2, n} {
				interrupt(t, home, p, stop)
				paused := snapshot(t, home)
				if attempt := Prepare(home, c, Request{Command: "optimize"}); attempt.Conflicts == 0 || attempt.Pending != op {
					t.Fatal("interrupted transaction not detected", attempt.Problems)
				}
				unchanged(t, home, paused)
				runPlan(t, home, c, Request{Command: "recover"})
				unchanged(t, home, before)
			}
		})
	}
}
func TestOptimizeRechecksInputsAtApply(t *testing.T) {
	for _, name := range []string{".agents/skills/report-progress/SKILL.md", ".cursor/skills/report-progress/note.md"} {
		t.Run(name, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			for _, client := range []Tool{adapters.Cursor, adapters.Codex} {
				runPlan(t, home, c, Request{Command: "install", Tools: []Tool{client}, Packs: []string{"core"}})
			}
			plan := Prepare(home, c, Request{Command: "optimize"})
			if plan.Conflicts > 0 {
				t.Fatal(plan.Problems)
			}
			put(t, home, name, "changed after preview")
			before := snapshot(t, home)
			if plan.Apply(home) == nil {
				t.Fatal("accepted changed content")
			}
			unchanged(t, home, before)
		})
	}
}
