package skills

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestRejectIncompatibleContexts(t *testing.T) {
	for _, pair := range [][2]string{
		{"", "conversation"}, {"read-only", "execution"}, {"draft", "implementation"},
		{"test", "repository"}, {"implement", "execution"}, {"read-only", ""},
	} {
		if validContext(pair[0], pair[1]) {
			t.Errorf("accepted %v", pair)
		}
	}
}

// Check the actual portable instructions, including what a host can see
// before opening the skill. Model choices are tested separately on clients.
func TestPortableBehavior(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	expect := map[string]struct{ context, intent string }{
		"select-workflow":             {"conversation", "起点"},
		"discuss-requirements":        {"conversation", "需求"},
		"design-interactions":         {"conversation", "交互"},
		"design-user-interfaces":      {"conversation", "视觉"},
		"check-development-readiness": {"documents", "能否开工"},
		"plan-implementation":         {"documents", "实施计划"},
		"write-test-cases":            {"documents", "测试清单"},
		"report-progress":             {"documents", "测试进度"},
		"assess-project":              {"repository", "接手"},
		"review-code":                 {"repository", "审查"},
		"run-tests":                   {"execution", "执行测试"},
		"implement-feature":           {"implementation", "直接开发"},
	}
	if len(c.Skills) != len(expect) {
		t.Fatal("missing behavior coverage")
	}
	for _, s := range c.Skills {
		t.Run(s.Name, func(t *testing.T) {
			want, ok := expect[s.Name]
			if !ok || s.Context != want.context {
				t.Errorf("default context %q, want %q", s.Context, want.context)
			}
			header, body, _ := strings.Cut(string(s.Body), "\n---\n")
			var meta struct{ Description string }
			if err := yaml.Unmarshal([]byte(header), &meta); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(meta.Description, want.intent) || !strings.Contains(s.Summary, want.intent) {
				t.Errorf("missing intent %q in discovery metadata", want.intent)
			}
			for _, rule := range []string{"单项", "复合", "`" + want.context + "`", "`brief`", "`standard`", "`detailed`", "字数", "格式"} {
				if !strings.Contains(body, rule) {
					t.Errorf("missing portable policy %q", rule)
				}
			}
			if want.context == "conversation" || want.context == "documents" {
				if !strings.Contains(body, "不做 `pwd`、`ls`、Git 等例行检查，不扫描工作区") {
					t.Error("missing environment restriction")
				}
			}
			if s.Name == "select-workflow" && !strings.Contains(meta.Description, "交付物") {
				t.Error("routing must exclude clear deliverables before loading the skill")
			}
			if s.Name == "write-test-cases" && (!strings.Contains(meta.Description, "怎么测") || !strings.Contains(body, "NOT_RUN")) {
				t.Error("missing colloquial checklist intent or unexecuted state")
			}
		})
	}
}
