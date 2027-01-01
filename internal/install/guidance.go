package install

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"dev-workflows/docs"
	"dev-workflows/internal/adapters"
)

const pluginDir = ".cursor/plugins/local/dev-workflows-guidance"
const overridePath = ".codex/AGENTS.override.md"

type Guidance struct {
	Tool    Tool     `json:"tool"`
	Method  string   `json:"method,omitempty"`
	Status  string   `json:"status"`
	Runtime string   `json:"runtime"`
	Paths   []string `json:"paths,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

var methods = map[Tool]string{
	adapters.Codex:  "agents-md",
	adapters.Claude: "user-rule",
	adapters.Cursor: "local-plugin",
}

func validMethod(t Tool, method string) bool {
	return methods[t] != "" && (method == methods[t] || method == "blocked" || (t == adapters.Codex && method == "session-start"))
}

func guidanceFiles(home, version, method string) []file {
	switch method {
	case "agents-md":
		return []file{{".codex/AGENTS.md", []byte(docs.Guidance)}}
	case "user-rule":
		return []file{{".claude/rules/dev-workflows.md", []byte(docs.Guidance)}}
	case "local-plugin":
		manifest, _ := json.MarshalIndent(map[string]string{
			"name": "dev-workflows-guidance", "version": version, "description": "研发协作约定",
		}, "", "  ")
		rule := "---\ndescription: 研发协作约定\nalwaysApply: true\n---\n\n" + docs.Guidance
		return []file{
			{pluginDir + "/rules/dev-workflows.mdc", []byte(rule)},
			{pluginDir + "/.cursor-plugin/plugin.json", append(manifest, '\n')},
		}
	case "session-start":
		// An explicit opt-in only. Quote a fixed absolute path, ignore stdin
		// and use neither PATH nor project-provided executables.
		bin := filepath.Join(home, managerPathFor(version))
		cmd := "'" + strings.ReplaceAll(bin, "'", "'\"'\"'") + "' guidance"
		raw, _ := json.MarshalIndent(map[string]any{"hooks": map[string]any{"SessionStart": []any{
			map[string]any{"hooks": []any{map[string]string{"type": "command", "command": cmd}}},
		}}}, "", "  ")
		return []file{{".codex/hooks.json", append(raw, '\n')}}
	}
	return nil
}

func (profiles Profiles) override() string {
	return profiles.profile(adapters.Codex) + "/AGENTS.override.md"
}

func (profiles Profiles) availableGuidance(home *os.Root, t Tool, method string, owned bool, files []file) error {
	var absent []string
	var profile, env string
	switch t {
	case adapters.Codex:
		profile, env = profiles.profile(t), "CODEX_HOME"
		if method == "agents-md" {
			absent = append(absent, profiles.override())
		}
		if method == "session-start" && runtime.GOOS == "windows" {
			return fmt.Errorf("此平台不自动配置 SessionStart")
		}
	case adapters.Claude:
		profile, env = profiles.profile(t), "CLAUDE_CONFIG_DIR"
	case adapters.Cursor:
		if !owned {
			absent = append(absent, pluginDir)
		}
	}
	if env != "" {
		if custom := os.Getenv(env); custom != "" && filepath.Clean(custom) != filepath.Join(home.Name(), profile) {
			return fmt.Errorf("%s 指向自定义目录，请核实当前配置后手工加载约定", env)
		}
	}
	if !owned {
		for _, f := range files {
			absent = append(absent, f.name)
		}
	}
	for _, name := range absent {
		fi, err := inspect(home, name)
		if err != nil {
			return err
		}
		if fi != nil {
			return fmt.Errorf("已有 %s，保留原状", name)
		}
	}
	return nil
}

func (s state) guidanceVersion(t Tool) string {
	if t == adapters.Codex && s.HookVersion != "" {
		return s.HookVersion
	}
	if t == adapters.Cursor && s.CursorVersion != "" {
		return s.CursorVersion
	}
	return s.Version
}

func (p *Plan) guidance(s *state, t Tool, preference string, hook bool) error {
	root := p.batch.root
	g := Guidance{Tool: t, Runtime: "unverified", Status: "off"}
	defer func() { p.Guidance = append(p.Guidance, g) }()
	prior := s.Guidance[t]
	owned := prior != "" && prior != "blocked"
	if !owned && (preference == "off" || (preference == "" && prior == "")) {
		delete(s.Guidance, t)
		return nil
	}
	method := methods[t]
	if owned {
		method = prior
	}
	if hook && t == adapters.Codex {
		if owned && method != "session-start" {
			return fmt.Errorf("已启用 AGENTS.md，请先显式停用再切换")
		}
		method = "session-start"
	}
	g.Method = method
	version := s.guidanceVersion(t)
	if !owned {
		version = p.catalog.Version
	}
	files := p.batch.profiles.guidance(root.Name(), version, method)
	for _, f := range files {
		g.Paths = append(g.Paths, f.name)
	}
	if owned {
		for _, f := range files {
			if err := matches(root, f.name, f.data); err != nil {
				g.Status = "conflict"
				g.Reason = err.Error()
				return err
			}
		}
		if preference == "off" {
			for _, f := range files {
				if err := p.change(f.name, f.data, nil); err != nil {
					return err
				}
			}
			delete(s.Guidance, t)
			if t == adapters.Codex {
				s.HookVersion = ""
			}
			if t == adapters.Cursor {
				s.CursorVersion = ""
			}
			g.Status = "remove"
			return nil
		}
		// Only migrate the plugin for an explicitly selected client. A
		// partial upgrade must leave other clients' entries byte-for-byte intact.
		if p.batch.command == "update" && version != p.catalog.Version && (method == "local-plugin" || method == "session-start") {
			migrated := p.batch.profiles.guidance(root.Name(), p.catalog.Version, method)
			for i, f := range files {
				if err := p.change(f.name, f.data, migrated[i].data); err != nil {
					return err
				}
			}
			if method == "session-start" {
				s.HookVersion = ""
			} else {
				s.CursorVersion = ""
			}
			g.Status = "update"
		} else {
			for _, f := range files {
				if err := p.batch.guard(f.name, digest(f.data)); err != nil {
					return err
				}
			}
		}
	}
	err := p.batch.profiles.availableGuidance(root, t, method, owned, files)
	if err == nil && !owned && preference == "" {
		err = fmt.Errorf("此前未能启用，可运行 %s 重新预检", p.Manager.Command(fmt.Sprintf("update --tool %s --guidance auto --dry-run", t)))
	}
	if err != nil {
		g.Status = "blocked"
		g.Reason = err.Error()
		if !owned {
			s.Guidance[t] = "blocked"
		}
		if preference == "required" || hook && t == adapters.Codex || (owned && p.batch.command == "doctor") {
			return fmt.Errorf("%s 协作约定不可用（%w）", t, err)
		}
		return nil
	}
	if method == "agents-md" {
		if err := p.batch.guard(p.batch.profiles.override(), ""); err != nil {
			return err
		}
	}
	if owned {
		if g.Status != "update" {
			g.Status = "installed"
		}
	} else {
		if method == "local-plugin" {
			p.batch.dirs = append(p.batch.dirs, pluginDir)
		}
		for _, f := range files {
			if err := p.change(f.name, nil, f.data); err != nil {
				return err
			}
		}
		s.Guidance[t] = method
		g.Status = "create"
	}
	switch method {
	case "session-start":
		g.Reason = "需在 Codex /hooks 中审阅并信任，管理器不会代为授权"
	case "local-plugin":
		g.Reason = "本地插件须获客户端策略允许，重载窗口后核对规则"
	}
	return nil
}
