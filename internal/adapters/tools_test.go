package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileDetectionAndNames(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	for _, d := range []string{".codex", ".claude", ".cursor"} {
		if err := os.Mkdir(filepath.Join(home, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		tool         Tool
		root, prefix string
	}{
		{Codex, ".agents/skills", "$"}, {Claude, ".claude/skills", "/"}, {Cursor, ".cursor/skills", "/"},
	} {
		c := Detect(home, tc.tool)
		if !c.Detected || c.Root != tc.root || c.Tool.Prefix() != tc.prefix || c.Evidence == "" {
			t.Errorf("bad adapter %+v", c)
		}
	}
}

func TestDetectionNeverRunsPATHExecutables(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", home)
	t.Chdir(home)
	if err := os.WriteFile(filepath.Join(home, "claude"), []byte("#!/bin/sh\necho started > ran\n"), 0700); err != nil {
		t.Fatal(err)
	}
	Detect(home, Claude)
	if _, err := os.Stat(filepath.Join(home, "ran")); !os.IsNotExist(err) {
		t.Fatal("unexpected PATH execution")
	}
}
