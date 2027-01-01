package cli

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestRecommendedCoversIndependentPathsAndMissingStartupFiles(t *testing.T) {
	home := unixProfile(t)
	primeVersionProbe(t)
	for _, name := range []string{"bin", ".local/bin"} {
		if err := os.MkdirAll(filepath.Join(home, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeLocal(t, home, ".profile", []byte("personal\n"))
	writeLocal(t, home, ".zshrc", nil)
	baseline := tree(t, home)
	t.Setenv("PATH", strings.Join([]string{filepath.Join(home, "bin"), filepath.Join(home, ".local/bin"), os.Getenv("PATH")}, ":"))
	out := wizard(t, "y\n", "--tool", "codex")
	containsAll(t, out, "~/.local/bin/dev-workflows", "~/bin/dev-workflows", "待验证")
	r := query(t, 0, "doctor")
	if _, err := os.Stat("/bin/bash"); err == nil && (!slices.Contains(r.Access.Startup, "bash") || slices.Contains(r.Access.Startup, "bash-login")) {
		t.Fatal(r.Access)
	}
	if slices.Contains(r.Access.Startup, "zsh") {
		t.Fatal("overwrote existing empty file")
	}
	if _, err := os.Lstat(filepath.Join(home, ".bash_profile")); !os.IsNotExist(err) {
		t.Fatal("would shadow .profile")
	}
	for _, dir := range []string{"bin", ".local/bin"} {
		t.Setenv("PATH", filepath.Join(home, dir))
		r := query(t, 0, "doctor", "--check-command", "--environment", "script")
		if r.Access.Path != dir+"/dev-workflows" || r.Access.Child != "passed" || r.Access.Script != "passed" {
			t.Fatal(r.Access)
		}
	}
	query(t, 0, "uninstall")
	sameTree(t, home, baseline)
}

func TestProtectNamesAcrossLoginAndIndependentPaths(t *testing.T) {
	for _, name := range []string{"bin", "tools/bin", "scripts/bin", "commands", ".local/bin"} {
		t.Run(name, func(t *testing.T) {
			home := sandbox(t)
			file := "dev-workflows"
			if runtime.GOOS == "windows" {
				file += ".bat"
			}
			foreign := filepath.Join(home, name, file)
			writeLocal(t, home, name+"/"+file, []byte("#!/bin/sh\nprintf invoked > sentinel\n"))
			if err := os.Chmod(foreign, 0700); err != nil {
				t.Fatal(err)
			}
			other := ".local/bin"
			if name == other {
				other = "bin"
			}
			if err := os.MkdirAll(filepath.Join(home, other), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Join(home, other))
			before := tree(t, home)
			r := query(t, 0, "setup", "--yes", "--command-mode", "recommended", "--tool", "codex")
			m := r.Plan.Manager
			if !m.Shadowed || m.Mode != "off" || len(m.Entries) > 0 || m.Activation != "" || r.Access.Lookup != "conflict" || m.Conflict == "" {
				t.Fatal(m, r.Access)
			}
			if _, err := os.Stat(filepath.Join(home, m.Path)); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{".dev-workflows/bin", ".dev-workflows/shell", ".bashrc", ".bash_profile", ".zshrc", ".zprofile", other + "/dev-workflows"} {
				if _, err := os.Lstat(filepath.Join(home, f)); !os.IsNotExist(err) {
					t.Fatal("registration survived conflict", f)
				}
			}
			t.Setenv("PATH", filepath.Join(home, other)+string(os.PathListSeparator)+filepath.Dir(foreign))
			r = query(t, 1, "doctor", "--check-command", "--environment", "terminal")
			if r.Access.Child != "not-run" || r.Access.NewTerminal != "failed" || r.Access.Lookup != "conflict" {
				t.Fatal(r.Access)
			}
			query(t, 0, "uninstall")
			sameTree(t, home, before)
			empty(t, ".")
		})
	}
}

func TestConflictSurvivesRepeatedSetupAndUpdatesUntilNameIsFree(t *testing.T) {
	home := unixProfile(t)
	file := "bin/dev-workflows"
	writeLocal(t, home, file, []byte("private\n"))
	query(t, 0, "setup", "--tool", "codex", "--yes")
	protected := tree(t, home)
	for _, mode := range []string{"recommended", "auto", "temporary"} {
		for _, op := range [][]string{{"setup", "--tool", "codex"}, {"update"}} {
			args := append(op, "--command-mode", mode)
			for _, flags := range [][]string{{"--dry-run"}, {"--yes"}} {
				r := query(t, 0, append(args, flags...)...)
				m := r.Plan.Manager
				if !m.Shadowed || m.Mode != "off" || m.Activation != "" || len(r.Plan.Changes) != 0 {
					t.Fatal(args, m)
				}
				sameTree(t, home, protected)
			}
		}
	}
	query(t, 1, "update", "--command-mode", "zsh")
	sameTree(t, home, protected)
	if err := os.Remove(filepath.Join(home, file)); err != nil {
		t.Fatal(err)
	}
	r := query(t, 0, "update", "--command-mode", "recommended")
	if r.Plan.Manager.Activation == "" || r.Plan.Manager.Shadowed {
		t.Fatal(r.Plan.Manager)
	}
	query(t, 0, "rollback")
	if m := query(t, 0, "doctor").Plan.Manager; m.Mode != "off" || m.Activation != "" {
		t.Fatal(m)
	}
}

func TestPerEnvironmentCommandProbeOnlyLabelsCaller(t *testing.T) {
	home := sandbox(t)
	primeVersionProbe(t)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	query(t, 0, "install", "--manager-only")
	base := tree(t, home)
	for _, args := range [][]string{{"doctor", "--check-command", "--environment="}, {"doctor", "--check-command", "--environment", "script", "--environment", "ide"}, {"doctor", "--environment", "script"}, {"doctor", "--environment", "unknown", "--check-command"}, {"setup", "--environment", "ide", "--yes"}, {"setup", "--shell-conflict", "--yes"}} {
		query(t, 2, args...)
	}
	for _, label := range []string{"terminal", "script", "ide-terminal", "ide"} {
		for _, ok := range []bool{true, false} {
			code, want := 1, "failed"
			t.Setenv("PATH", t.TempDir())
			if ok {
				code, want = 0, "passed"
				t.Setenv("PATH", filepath.Join(home, ".dev-workflows/bin"))
			}
			r := query(t, code, "doctor", "--check-command", "--environment", label)
			a := r.Access
			if a.Environment != label || ok != (a.Child == "passed") {
				t.Fatal(a)
			}
			for k, v := range map[string]string{"terminal": a.NewTerminal, "script": a.Script, "ide-terminal": a.IDETerminal, "ide": a.IDE} {
				if k == label && v != want || k != label && v != "unverified" {
					t.Fatal(label, a)
				}
			}
		}
	}
	sameTree(t, home, base)
}

func TestPrivateModeAdvisesOnlyUsableCommands(t *testing.T) {
	sandbox(t)
	installed := call(t, 0, "install", "--manager-only", "--command-mode", "off")
	for _, text := range []string{installed, call(t, 0, "doctor"), call(t, 1, "doctor", "--check-command")} {
		containsAll(t, text, "私有管理器完整路径")
		if strings.Contains(text, "运行 dev-workflows doctor --check-command") {
			t.Fatal(text)
		}
	}
	if a := query(t, 0, "doctor").Access; !a.PrivateOnly || a.Lookup != "missing" {
		t.Fatal(a)
	}
}

func TestDisableEntryIsNeverReportedBeforeCommit(t *testing.T) {
	home := sandbox(t)
	query(t, 0, "install", "--manager-only")
	before := tree(t, home)
	for _, args := range [][]string{{"uninstall"}, {"update", "--command-mode", "off"}} {
		preview := query(t, 0, append(args, "--dry-run")...)
		if preview.Applied || preview.Plan.Manager.EntryState != "disable-planned" {
			t.Fatal(preview)
		}
		for _, out := range []string{call(t, 0, append(args, "--dry-run")...), console(t, "q\n", 0, args...)} {
			containsAll(t, out, "确认后将停用附加命令入口", "尚未变更")
			if strings.Contains(out, "附加命令入口已停用") {
				t.Fatal(out)
			}
			sameTree(t, home, before)
		}
	}
	done := console(t, "y\n", 0, "uninstall")
	if strings.Count(done, "附加命令入口已停用") != 1 || strings.Index(done, "附加命令入口已停用") < strings.Index(done, "单独输入 y") {
		t.Fatal(done)
	}
	empty(t, home)
}

// Simulate a personal edit made after the uninstall preview was shown.
type editOnConfirmation func()

func (edit editOnConfirmation) Read(buf []byte) (int, error) {
	edit()
	return copy(buf, "y\n"), io.EOF
}

func TestFailedDeactivationDoesNotClaimSuccess(t *testing.T) {
	home := sandbox(t)
	r := query(t, 0, "install", "--manager-only")
	script := r.Plan.Manager.Activation
	confirmation := editOnConfirmation(func() { writeLocal(t, home, script, []byte("manual edit")) })
	var out bytes.Buffer
	if status := RunConsole([]string{"uninstall"}, confirmation, &out, &out, true); status != 1 {
		t.Fatal(status, out.String())
	}
	containsAll(t, out.String(), "确认后将停用", "未完成入口停用")
	if strings.Contains(out.String(), "附加命令入口已停用") || string(readLocal(t, home, script)) != "manual edit" {
		t.Fatal(out.String())
	}
}

func TestOptionalIDELaunchersAreOwnedAndReversible(t *testing.T) {
	home := sandbox(t)
	for _, f := range []string{".config/Code/User/settings.json", ".config/Cursor/User/settings.json", ".vscode/tasks.json", ".cursor/settings.json"} {
		writeLocal(t, home, f, []byte("keep\n"))
	}
	original := tree(t, home)
	for _, flags := range [][]string{{"--ide-launcher", "code"}, {"--ide-launcher", "cursor", "--ide-launcher", "vscode"}, {"--command-mode", "ide-vscode"}} {
		query(t, 2, append([]string{"install", "--manager-only"}, flags...)...)
	}
	for _, mode := range []string{"temporary", "off"} {
		query(t, 1, "setup", "--yes", "--tool", "codex", "--ide-launcher", "all", "--command-mode", mode)
	}
	out := wizard(t, "i all\nq\n", "--tool", "codex", "--command-mode", "auto")
	containsAll(t, out, "VS Code 启动脚本", "Cursor 启动脚本")
	sameTree(t, home, original)
	wizard(t, "i all\ny\n", "--tool", "codex", "--command-mode", "auto")
	r := query(t, 0, "doctor")
	launchers := r.Access.Launchers
	if len(launchers) != 2 || r.Access.IDE != "unverified" {
		t.Fatal(r.Access)
	}
	for _, path := range launchers {
		raw := string(readLocal(t, home, path))
		if !strings.HasPrefix(path, ".dev-workflows/launchers/") || !strings.Contains(raw, "exec --") || !strings.Contains(raw, "manager") || strings.Contains(raw, "settings.json") || strings.Contains(raw, "@EXE@") {
			t.Fatal(path, raw)
		}
	}
	both := tree(t, home)
	query(t, 0, "update", "--ide-launcher", "cursor")
	only := query(t, 0, "doctor").Access.Launchers
	if len(only) != 1 || !strings.Contains(only[0], "Cursor") {
		t.Fatal(only)
	}
	query(t, 0, "rollback")
	sameTree(t, home, both)
	query(t, 0, "update", "--ide-launcher", "off")
	if len(query(t, 0, "doctor").Access.Launchers) != 0 {
		t.Fatal("IDE entries remain")
	}
	query(t, 0, "uninstall")
	sameTree(t, home, original)
	writeLocal(t, home, launchers[0], []byte("personal"))
	personal := tree(t, home)
	query(t, 1, "install", "--manager-only", "--ide-launcher", "all")
	sameTree(t, home, personal)
	query(t, 0, "install", "--manager-only", "--ide-launcher", "cursor")
	writeLocal(t, home, launchers[1], []byte("edited"))
	edited := tree(t, home)
	for _, cmd := range []string{"doctor", "uninstall", "update"} {
		query(t, 1, cmd)
		sameTree(t, home, edited)
	}
}
