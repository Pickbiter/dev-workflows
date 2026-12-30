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
	Tool          Tool   `json:"tool"`
	Confidence    string `json:"confidence"`
	Detected      bool   `json:"detected"`
	Selected      bool   `json:"selected"`
	Registered    bool   `json:"registered"`
	Evidence      string `json:"evidence,omitempty"`
	Version       string `json:"version,omitempty"`
	Kind          string `json:"kind,omitempty"`
	CustomProfile string `json:"customProfile,omitempty"`
	Root          string `json:"root"`
}

// A profile is weaker evidence than a CLI. Never run a detected binary,
// open private settings or infer that a client loaded the skills.
func Detect(home string, t Tool) Client {
	return detect(home, t, runtime.GOOS, "/Applications")
}

func detect(home string, t Tool, platform, apps string) (c Client) {
	c = Client{Tool: t, Root: t.Root()}
	defer func() {
		switch {
		case !c.Detected:
			c.Confidence = "none"
		case c.Kind == "profile":
			c.Confidence = "weak"
		default:
			c.Confidence = "strong"
		}
	}()
	name := map[Tool]string{Codex: "codex", Claude: "claude", Cursor: "cursor"}[t]
	env := map[Tool]string{Codex: "CODEX_HOME", Claude: "CLAUDE_CONFIG_DIR"}[t]
	profile := filepath.Join(home, "."+name)
	if env != "" && os.Getenv(env) != "" && filepath.Clean(os.Getenv(env)) != profile {
		c.CustomProfile = env
	}
	programs := []string{name}
	if t == Cursor {
		programs = append(programs, "cursor-agent")
	}
	for _, prog := range programs {
		if file, err := exec.LookPath(prog); err == nil && filepath.IsAbs(file) {
			c.Detected, c.Evidence, c.Kind = true, file, "cli"
			break
		}
	}
	detectFile := func(file, kind string) {
		if c.Detected {
			return
		}
		st, err := os.Stat(file)
		if err == nil && st.Mode().IsRegular() && (platform == "windows" || st.Mode().Perm()&0111 != 0) {
			c.Detected, c.Evidence, c.Kind = true, file, kind
		}
	}
	detectDirectory := func(dir, kind string) {
		if c.Detected {
			return
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			c.Detected, c.Evidence, c.Kind = true, dir, kind
		}
	}
	// A leftover desktop cache isn't proof of an installed CLI. Only
	// check explicit executable names under known version directories.
	desktopClaude := func(dir string, patterns ...string) {
		if c.Detected {
			return
		}
		for _, pattern := range patterns {
			matches, _ := filepath.Glob(filepath.Join(dir, pattern))
			for _, m := range matches {
				if rel, err := filepath.Rel(dir, m); err == nil && filepath.IsLocal(rel) {
					detectFile(m, "application")
				}
			}
		}
		detectDirectory(dir, "profile")
	}
	// Look only at known application and user installation paths.
	for _, prog := range programs {
		for _, dir := range []string{".local/bin", "bin"} {
			file := filepath.Join(home, dir, prog)
			if platform == "windows" {
				file += ".exe"
			}
			detectFile(file, "cli")
		}
		if platform == "windows" {
			detectFile(filepath.Join(home, "AppData/Roaming/npm", prog+".cmd"), "cli")
			detectFile(filepath.Join(home, "AppData/Local/Microsoft/WindowsApps", prog+".exe"), "cli")
		}
	}
	switch platform {
	case "darwin":
		for _, dir := range []string{apps, filepath.Join(home, "Applications")} {
			switch t {
			case Cursor:
				pkg := filepath.Join(dir, "Cursor.app/Contents/Resources/app/package.json")
				var m struct{ Version string }
				bin := filepath.Join(dir, "Cursor.app/Contents/MacOS/Cursor")
				if st, err := os.Stat(bin); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0 {
					c.Detected, c.Evidence, c.Kind = true, bin, "application"
					if info, err := os.Stat(pkg); err == nil && info.Mode().IsRegular() && info.Size() < 2<<20 {
						if b, err := os.ReadFile(pkg); err == nil && json.Unmarshal(b, &m) == nil {
							c.Version = m.Version
						}
					}
					return c
				}
			case Codex:
				detectFile(filepath.Join(dir, "ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex"), "bundled-cli")
				detectFile(filepath.Join(dir, "Codex.app/Contents/MacOS/Codex"), "application")
			}
		}
		if t == Claude {
			desktopClaude(filepath.Join(home, "Library/Application Support/Claude/claude-code"), "*/claude", "*/*/claude.app/Contents/MacOS/claude")
		}
	case "windows":
		if t == Cursor {
			detectFile(filepath.Join(home, "AppData/Local/Programs/cursor/Cursor.exe"), "application")
		}
		if t == Claude {
			desktopClaude(filepath.Join(home, "AppData/Roaming/Claude/claude-code"), "*/claude.exe", "*/*/claude.exe")
		}
	case "linux":
		if t == Cursor {
			detectFile(filepath.Join(home, ".local/share/cursor/cursor"), "application")
		}
	}
	detectDirectory(profile, "profile")
	return c
}
