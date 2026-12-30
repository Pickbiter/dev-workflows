package adapters

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDiscoverKnownClientsOutsidePATH(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tt := range []struct {
		platform   string
		tool       Tool
		file, kind string
	}{
		{"darwin", Codex, "Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex", "bundled-cli"},
		{"darwin", Codex, "Applications/Codex.app/Contents/MacOS/Codex", "application"},
		{"darwin", Claude, "Library/Application Support/Claude/claude-code/1/claude", "application"},
		{"darwin", Cursor, "Applications/Cursor.app/Contents/Resources/app/package.json", "application"},
		{"windows", Claude, "AppData/Roaming/npm/claude.cmd", "cli"},
		{"windows", Codex, "AppData/Local/Microsoft/WindowsApps/codex.exe", "cli"},
		{"windows", Cursor, "AppData/Local/Programs/cursor/Cursor.exe", "application"},
		{"linux", Cursor, ".local/share/cursor/cursor", "application"},
		{"linux", Cursor, "bin/cursor-agent", "cli"},
		{"linux", Codex, ".local/bin/codex", "cli"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			if runtime.GOOS == "windows" && tt.platform != "windows" {
				t.Skip("Windows cannot emulate Unix execute bits")
			}
			home := t.TempDir()
			path := filepath.Join(home, tt.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(`{"version":"3.5"}`), 0700); err != nil {
				t.Fatal(err)
			}
			if tt.platform == "darwin" && tt.tool == Cursor {
				bin := filepath.Join(home, "Applications/Cursor.app/Contents/MacOS/Cursor")
				if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(bin, []byte("cursor"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			got := detect(home, tt.tool, tt.platform, t.TempDir())
			if !got.Detected || got.Kind != tt.kind || got.Evidence == "" || got.Selected {
				t.Fatalf("%+v", got)
			}
			if tt.platform == "darwin" && tt.tool == Cursor && got.Version != "3.5" {
				t.Fatal(got)
			}
		})
	}
}

func TestBundledCLIRequiresExecutableAndNeverOpensCustomSettings(t *testing.T) {
	home, apps := t.TempDir(), t.TempDir()
	t.Setenv("PATH", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	file := filepath.Join(apps, "ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\necho started > ran\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	if got := detect(home, Codex, "darwin", apps); got.Detected || got.CustomProfile != "CODEX_HOME" {
		t.Fatal(got)
	}
	if err := os.Mkdir(filepath.Join(home, ".codex"), 0700); err != nil {
		t.Fatal(err)
	}
	if got := detect(home, Codex, "darwin", apps); got.Kind != "profile" {
		t.Fatal(got)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(file, 0700); err != nil {
		t.Fatal(err)
	}
	if got := detect(home, Codex, "darwin", apps); got.Kind != "bundled-cli" || got.Evidence != file {
		t.Fatal(got)
	}
	if _, err := os.Stat("ran"); !os.IsNotExist(err) {
		t.Fatal("must not run any client")
	}
}
