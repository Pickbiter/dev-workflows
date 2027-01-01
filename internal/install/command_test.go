package install

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUserPathRoundTripPreservesRawValueAndType(t *testing.T) {
	const dir = `C:\Users\李 Lee\.dev-workflows\bin`
	for _, v := range []userValue{{}, {1, ""}, {2, ""}, {1, `C:\tools;C:\examples`}, {2, `%USERPROFILE%\bin;;"C:\tools dir";`}, {1, `Z:\bin;;`}} {
		edit, err := planUserPath(v, dir)
		if err != nil || !edit.Proof.valid() {
			t.Fatal(err)
		}
		raw := encode(edit)
		if bytes.Contains(raw, []byte("tools")) || bytes.Contains(raw, []byte("USERPROFILE")) {
			t.Fatal("logged personal PATH")
		}
		var saved pathEdit
		if err = decode(raw, &saved); err != nil || saved != edit {
			t.Fatal(err)
		}
		after, err := saved.transform(v, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := v.raw
		if want != "" && !strings.HasSuffix(want, ";") {
			want += ";"
		}
		if after.raw != want+dir || v.kind != 0 && v.kind != after.kind || v.kind == 0 && after.kind != 2 {
			t.Fatal(after)
		}
		if _, err = edit.transform(after, dir); err == nil {
			t.Fatal("duplicate append")
		}
		original, err := saved.inverse().transform(after, dir)
		if err != nil || v != original {
			t.Fatalf("restore %v %v %v", v, original, err)
		}
		for _, changed := range []userValue{{after.kind, after.raw + ";personal"}, {after.kind, "other;" + after.raw}, {3 - after.kind, after.raw}} {
			if _, err = saved.inverse().transform(changed, dir); err == nil {
				t.Fatal("removed edited value")
			}
		}
		if _, err = edit.inverse().transform(after, dir+"-changed"); err == nil {
			t.Fatal("wrong directory accepted")
		}
	}
}

func TestUserPathRejectsAmbiguity(t *testing.T) {
	const dir = `C:\Users\A\.dev-workflows\bin`
	for _, v := range []userValue{{0, "x"}, {3, "x"}, {1, `"broken`}, {2, dir + `\`}, {2, `X:;"%userprofile%\.dev-workflows\bin"`}, {1, strings.ToUpper(dir)}, {2, strings.Repeat("😀", 16383)}} {
		if _, err := planUserPath(v, dir); err == nil {
			t.Fatal("accepted a duplicate, overlong or ambiguous value")
		}
	}
	for _, suffix := range []string{";", "%TMP%", "\r", "\n", "\"", "\x00"} {
		if _, err := planUserPath(userValue{}, dir+suffix); err == nil {
			t.Fatal(suffix)
		}
	}
	home, c := lifecycleFixture(t)
	// The disposable HOME is not the signed-in Windows account. This must
	// fail before looking up a single value, even on a Windows runner.
	p := Prepare(home, c, Request{Command: "install", ManagerOnly: true, CommandMode: "user-path"})
	if p.Conflicts == 0 || p.Apply(home) == nil {
		t.Fatal("registry operation allowed in disposable HOME")
	}
}

func TestDelayedConfirmationRechecksCommandTargets(t *testing.T) {
	for _, test := range []string{"bin-project", "dedicated-contents", "manager-project", "late-command"} {
		t.Run(test, func(t *testing.T) {
			home, c := lifecycleFixture(t)
			if err := home.MkdirAll("bin", 0700); err != nil {
				t.Fatal(err)
			}
			other := t.TempDir()
			t.Setenv("PATH", filepath.Join(home.Name(), "bin")+string(os.PathListSeparator)+other)
			t.Setenv("PATHEXT", ".EXE;.CMD")
			p := Prepare(home, c, Request{Command: "install", ManagerOnly: true})
			if p.Conflicts != 0 || p.Manager.Mode != "bin" {
				t.Fatal(p.Problems)
			}
			switch test {
			case "bin-project":
				put(t, home, "bin/.git", "user")
			case "dedicated-contents":
				put(t, home, baseDir+"/bin/personal", "personal")
			case "manager-project":
				put(t, home, ".dev-workflows/manager/pyvenv.cfg", "personal")
			case "late-command":
				name := filepath.Join(other, filepath.Base(managerPath()))
				if err := os.WriteFile(name, []byte("mine"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, home)
			if err := p.Apply(home); err == nil {
				t.Fatal("late change missed")
			}
			unchanged(t, home, before)
		})
	}
}

func TestRollbackWillNotExposeExtraCommands(t *testing.T) {
	home, c := lifecycleFixture(t)
	runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
	runPlan(t, home, c, Request{Command: "update", CommandMode: "off"})
	put(t, home, baseDir+"/bin/extra", "mine")
	before := snapshot(t, home)
	p := Prepare(home, c, Request{Command: "rollback"})
	if p.Conflicts == 0 || p.Apply(home) == nil {
		t.Fatal("restored into a foreign command directory")
	}
	unchanged(t, home, before)
}

func TestEditedSessionAndForwarderAreNeverReplaced(t *testing.T) {
	for _, name := range []string{sessionBin().name, activation().name} {
		t.Run(filepath.Base(name), func(t *testing.T) {
			home, c := lifecycleFixture(t)
			runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
			put(t, home, name, "personal")
			before := snapshot(t, home)
			for _, cmd := range []string{"install", "doctor", "update", "uninstall"} {
				p := Prepare(home, c, Request{Command: cmd, ManagerOnly: cmd == "install"})
				if p.Conflicts == 0 || p.Apply(home) == nil {
					t.Fatal(cmd)
				}
				unchanged(t, home, before)
			}
		})
	}
}

func TestStartupFilesOnlyDelegateToActivation(t *testing.T) {
	for mode, entry := range commandFiles() {
		if binMode(mode) || ideMode(mode) || mode == "environment" {
			continue
		}
		content := string(entry.data)
		if strings.Contains(content, "function ") || !strings.Contains(content, "--startup") || !strings.Contains(content, filepath.Base(activation().name)) {
			t.Fatal(mode, content)
		}
		if bytes.Equal(entry.data, legacyCommandFiles()[mode].data) {
			t.Fatal("startup not migrated")
		}
	}
	if runtime.GOOS != "windows" {
		if target, err := NativeTarget(); err != nil || target != "" {
			t.Fatal(target, err)
		}
	} else if !isNativeEntry(sessionBin().name) || !isNativeEntry(commandFiles()["bin"].name) || isNativeEntry(managerPath()) {
		t.Fatal("incorrect native dispatch")
	}
}
