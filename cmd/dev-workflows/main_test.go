package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestSetupStartsOnlyForWindowsConsoleWithoutArguments(t *testing.T) {
	for _, tt := range []struct {
		platform    string
		interactive bool
		args        []string
		want        string
	}{
		{"windows", true, nil, "安装预览"},
		{"windows", false, nil, "用户级研发工作流管理器"},
		{"windows", true, []string{"help"}, "用户级研发工作流管理器"},
		{"windows", true, []string{"list"}, "技能标识"},
		{"darwin", true, nil, "用户级研发工作流管理器"},
		{"linux", true, nil, "用户级研发工作流管理器"},
	} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("PATH", t.TempDir())
		var w bytes.Buffer
		got := run(tt.platform, tt.interactive, tt.args, strings.NewReader("q\n\n"), &w, &w)
		if got != 0 || !strings.Contains(w.String(), tt.want) || strings.Contains(w.String(), "按回车关闭窗口") != (tt.want == "安装预览") {
			t.Fatalf("%+v exit=%d %s", tt, got, w.String())
		}
		if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
			t.Fatalf("unexpected changes %v %v", entries, err)
		}
	}
}
