package install

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestPreviousManagerMustMatchThisPlatform(t *testing.T) {
	for version, raw := range map[string][]byte{"0.1.3": managerPins013, "0.1.4": managerPins014, "0.1.5": managerPins015, "0.1.6": managerPins016, "0.1.7": managerPins017} {
		var platforms map[string][]string
		if err := json.Unmarshal(raw, &platforms); err != nil || len(platforms) != 6 {
			t.Fatal(version, err)
		}
		for name, hashes := range platforms {
			if len(hashes) != 3 {
				t.Fatal(name)
			}
			for _, hash := range hashes {
				here := name == runtime.GOOS+"-"+runtime.GOARCH
				if len(hash) != 64 || previousManager(hash) != here || pinnedManager(version, hash) != here {
					t.Fatal(version, name, hash)
				}
				other := "0.1.4"
				if version == other {
					other = "0.1.3"
				}
				if pinnedManager(other, hash) {
					t.Fatal("pin accepted under the wrong version")
				}
			}
		}
	}
	if previousManager(digest([]byte("local executable"))) {
		t.Fatal("unknown binary accepted")
	}
}

func TestLegacyManagerWithUnknownBuildIsPreserved(t *testing.T) {
	home, c := lifecycleFixture(t)
	runPlan(t, home, c, Request{Command: "install", ManagerOnly: true})
	raw, err := home.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	s, err := readState(c, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := home.MkdirAll(".local/bin", 0700); err != nil {
		t.Fatal(err)
	}
	if err := home.Rename(managerPath(), oldManagerPath()); err != nil {
		t.Fatal(err)
	}
	s.Version = "0.1.3"
	s.Session = false
	put(t, home, statePath, string(encode(s)))
	before := snapshot(t, home)
	for _, cmd := range []string{"install", "optimize", "update", "uninstall"} {
		p := Prepare(home, c, Request{Command: cmd, ManagerOnly: cmd == "install"})
		if p.Conflicts == 0 || p.Apply(home) == nil {
			t.Fatal("unexpected write", cmd)
		}
		unchanged(t, home, before)
	}
	if p := Prepare(home, c, Request{Command: "doctor"}); p.Conflicts != 0 || p.Manager.Version != s.Version {
		t.Fatal(p.Problems)
	}
	unchanged(t, home, before)
	s.CommandMode = "bin"
	if _, err = readState(c, encode(s)); err == nil {
		t.Fatal("legacy index cannot claim a new command entry")
	}
	s.CommandMode = ""
	s.Version = c.Version
	s.Session = true
	s.CursorVersion = "0.1.3"
	if _, err = readState(c, encode(s)); err == nil {
		t.Fatal("client-less plugin version accepted")
	}
}
