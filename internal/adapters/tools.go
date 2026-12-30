// Package adapters describes local, user-scoped discovery. It never starts an
// IDE, runs a command from PATH, or parses a user's private settings.
package adapters

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

type Tool string

const (
	Codex  Tool = "codex"
	Claude Tool = "claude-code"
	Cursor Tool = "cursor"
)

// Order matters: Cursor can share a previously planned user skill root.
var Tools = []Tool{Codex, Claude, Cursor}

func (t Tool) Root() string {
	switch t {
	case Codex:
		return ".agents/skills"
	case Claude:
		return ".claude/skills"
	case Cursor:
		return ".cursor/skills"
	}
	panic("unrecognized adapter")
}

func (t Tool) Prefix() string {
	if t == Codex {
		return "$"
	}
	return "/"
}

type Client struct {
	Tool       Tool   `json:"tool"`
	Detected   bool   `json:"detected"`
	Selected   bool   `json:"selected"`
	Registered bool   `json:"registered"`
	Evidence   string `json:"evidence,omitempty"`
	Version    string `json:"version,omitempty"`
	Root       string `json:"root"`
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Detect reports hints only. A profile directory is neither proof of a
// functioning client nor proof of successful registration.
func Detect(home string, t Tool) Client {
	c := Client{Tool: t, Root: t.Root()}
	var bins, dirs []string
	switch t {
	case Codex:
		bins = []string{"codex"}
		dirs = []string{".codex"}
	case Claude:
		bins = []string{"claude"}
		dirs = []string{".claude"}
	case Cursor:
		bins = []string{"cursor", "cursor-agent"}
		dirs = []string{".cursor"}
	}
	for _, exe := range bins {
		if f, err := exec.LookPath(exe); err == nil {
			c.Detected = true
			c.Evidence = f
			break
		}
	}
	if runtime.GOOS == "darwin" {
		switch t {
		case Cursor:
			pkg := "/Applications/Cursor.app/Contents/Resources/app/package.json"
			var m struct{ Version string }
			if b, err := os.ReadFile(pkg); err == nil && json.Unmarshal(b, &m) == nil {
				c.Detected = true
				c.Version = m.Version
				c.Evidence = pkg
			}
		case Codex:
			if !c.Detected && exists("/Applications/Codex.app") {
				c.Detected = true
				c.Evidence = "/Applications/Codex.app"
			}
		case Claude:
			code := filepath.Join(home, "Library", "Application Support", "Claude", "claude-code")
			if !c.Detected && exists(code) {
				c.Detected = true
				c.Evidence = code
			}
		}
	}
	for _, d := range dirs {
		candidate := filepath.Join(home, d)
		if !c.Detected && exists(candidate) {
			c.Detected = true
			c.Evidence = candidate
		}
	}
	return c
}
