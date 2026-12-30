// Package skills embeds the portable source files in the distributable CLI.
package skills

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

//go:embed catalog.json */SKILL.md
var assets embed.FS

type Skill struct {
	Name    string `json:"name"`
	Pack    string `json:"pack"`
	Mode    string `json:"mode"`
	Context string `json:"context"` // Initial source of evidence, not a host permission.
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Prompt  string `json:"prompt"`
	Body    []byte `json:"-"`
}

type Catalog struct {
	Version string              `json:"version"`
	Skills  []Skill             `json:"skills"`
	Planned map[string][]string `json:"planned"`
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
var version = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func validContext(mode, context string) bool {
	switch mode {
	case "read-only", "draft":
		return context == "conversation" || context == "documents" || context == "repository"
	case "test":
		return context == "execution"
	case "implement":
		return context == "implementation"
	default:
		return false
	}
}

func Load() (Catalog, error) {
	var c Catalog
	data, err := assets.ReadFile("catalog.json")
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}
	if !version.MatchString(c.Version) {
		return c, fmt.Errorf("无效的版本 %q", c.Version)
	}
	seen := make(map[string]bool)
	for i := range c.Skills {
		s := &c.Skills[i]
		if !identifier.MatchString(s.Name) || len(s.Name) > 64 || seen[s.Name] || !identifier.MatchString(s.Pack) {
			return c, fmt.Errorf("技能标识无效或重复 %q", s.Name)
		}
		seen[s.Name] = true
		if !validContext(s.Mode, s.Context) {
			return c, fmt.Errorf("%s 的操作模式 %q 与默认上下文 %q 无效或不匹配", s.Name, s.Mode, s.Context)
		}
		if n := utf8.RuneCountInString(s.Summary); n < 25 || n > 64 || s.Title == "" || s.Prompt == "" {
			return c, fmt.Errorf("%s 的菜单元数据不完整", s.Name)
		}
		s.Body, err = assets.ReadFile(s.Name + "/SKILL.md")
		if err != nil {
			return c, err
		}
		// The maintained sources use a strict two-key subset of YAML.
		header := "---\nname: " + s.Name + "\ndescription: "
		_, rest, found := bytes.Cut(s.Body, []byte(header))
		desc, body, complete := bytes.Cut(rest, []byte("\n---\n"))
		if !found || !complete || !bytes.HasPrefix(s.Body, []byte(header)) ||
			len(bytes.TrimSpace(desc)) == 0 || utf8.RuneCount(desc) > 1024 ||
			bytes.ContainsAny(desc, "<>\n\r") || len(bytes.TrimSpace(body)) == 0 || !utf8.Valid(s.Body) {
			return c, fmt.Errorf("%s 的 SKILL.md 格式或名称不正确", s.Name)
		}
	}
	for _, names := range c.Planned {
		for _, name := range names {
			if seen[name] || len(name) > 64 || !identifier.MatchString(name) {
				return c, fmt.Errorf("计划项无效或重复 %q", name)
			}
			seen[name] = true
		}
	}
	return c, nil
}

// Packs preserves catalog order. The first pack is the baseline for any install.
func (c Catalog) Packs() []string {
	var packs []string
	seen := map[string]bool{}
	for _, s := range c.Skills {
		if !seen[s.Pack] {
			packs = append(packs, s.Pack)
			seen[s.Pack] = true
		}
	}
	return packs
}

func (c Catalog) InPack(pack string) []Skill {
	var out []Skill
	for _, s := range c.Skills {
		if s.Pack == pack {
			out = append(out, s)
		}
	}
	return out
}

// CodexUI serializes only UI metadata. Explicit and implicit invocation keep
// their native defaults. JSON quoted strings are valid YAML double-quoted scalars.
func (s Skill) CodexUI() []byte {
	var b strings.Builder
	b.WriteString("interface:\n")
	for _, field := range [][2]string{
		{"display_name", s.Title}, {"short_description", s.Summary},
		{"default_prompt", "$" + s.Name + " " + s.Prompt},
	} {
		v, _ := json.Marshal(field[1])
		fmt.Fprintf(&b, "  %s: %s\n", field[0], v)
	}
	return []byte(b.String())
}
