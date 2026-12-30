package install

import (
	"encoding/json"
	"runtime"
	"testing"
)

func TestPreviousManagerMustMatchThisPlatform(t *testing.T) {
	var platforms map[string][]string
	if err := json.Unmarshal(managerPins013, &platforms); err != nil || len(platforms) != 6 {
		t.Fatal("invalid 0.1.3 manager list", err)
	}
	for name, hashes := range platforms {
		if len(hashes) == 0 {
			t.Fatal(name)
		}
		for _, hash := range hashes {
			if len(hash) != 64 || previousManager(hash) != (name == runtime.GOOS+"-"+runtime.GOARCH) {
				t.Fatal(name, hash)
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
	s.Version = "0.1.3"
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
	s.CursorVersion = "0.1.3"
	if _, err = readState(c, encode(s)); err == nil {
		t.Fatal("client-less plugin version accepted")
	}
}
