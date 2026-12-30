package install

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"

	"dev-workflows/internal/adapters"
	"go.yaml.in/yaml/v3"
)

// The regular directory and receipt checks cover <root>/<name>/SKILL.md.
// Index other public names once per visible root, including nested skills
// whose parent directory differs from the name declared in front matter.
type aliasIndex map[string]map[string]string

func (idx aliasIndex) check(home *os.Root, e *Entry, profiles Profiles) error {
	roots := []string{profiles.SkillRoot(e.Tool)}
	switch e.Tool {
	case adapters.Codex:
		roots = append(roots, profiles.profile(e.Tool)+"/skills")
	case adapters.Cursor:
		roots = append(roots, adapters.Codex.Root(), adapters.Claude.Root(), ".codex/skills")
	}
	for _, root := range roots {
		names, loaded := idx[root]
		if !loaded {
			var err error
			names, err = scanAliases(home, root)
			if err != nil {
				return fmt.Errorf("无法核对技能目录 %s（%w）", root, err)
			}
			idx[root] = names
		}
		for _, name := range e.Skills {
			if file, ok := names[name]; ok {
				return fmt.Errorf("发现同名技能 %s，来源 %s，保留原状", name, file)
			}
		}
	}
	return nil
}

func scanAliases(home *os.Root, root string) (map[string]string, error) {
	names := make(map[string]string)
	dir, err := inspect(home, root)
	if err != nil || dir == nil {
		return names, err
	}
	if !dir.IsDir() {
		return nil, fmt.Errorf("%s 应为目录", root)
	}
	pending := []string{root}
	seen := map[string]bool{}
	var walkRoot string
	visit := func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			// A visible link can explicitly expose a hidden target directory.
			// Ordinary hidden children still do not appear in the client.
			if seen[file] || file != walkRoot && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			seen[file] = true
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 && !strings.HasPrefix(d.Name(), ".") {
			target, err := linkedDirectory(home, file)
			if err != nil {
				return err
			}
			if target != "" && !seen[target] {
				pending = append(pending, target)
			}
			return nil
		}
		// Do not open file symlinks, pipes, sockets or devices as skills.
		if d.Name() != "SKILL.md" || !d.Type().IsRegular() {
			return nil
		}
		fi, err := inspect(home, file)
		if err != nil {
			return err
		}
		if fi == nil || !fi.Mode().IsRegular() {
			return nil
		}
		f, err := home.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		name, err := skillName(f, path.Base(path.Dir(file)))
		if err != nil {
			return fmt.Errorf("%s（%w）", file, err)
		}
		if name != "" && file != root+"/"+name+"/SKILL.md" && names[name] == "" {
			names[name] = file
		}
		return nil
	}
	for len(pending) > 0 {
		walkRoot, pending = pending[0], pending[1:]
		if seen[walkRoot] {
			continue
		}
		if err := fs.WalkDir(home.FS(), walkRoot, visit); err != nil {
			return nil, err
		}
	}
	return names, nil
}

var descriptionLine = regexp.MustCompile(`(?m)^(?:description|"description"|'description')[ \t]*:.*$`)

// A client may accept an unquoted ": " in a description. Retry with only
// the top-level description replaced, preserving quoted keys, folded names
// and the absence of a name. Nested keys must never become public names.
func declaredName(header []byte) (string, bool) {
	var meta struct {
		Name string `yaml:"name"`
	}
	if yaml.Unmarshal(header, &meta) == nil {
		return strings.TrimSpace(meta.Name), true
	}
	if descriptionLine.Match(header) {
		meta.Name = ""
		if yaml.Unmarshal(descriptionLine.ReplaceAll(header, []byte("description: ''")), &meta) == nil {
			return strings.TrimSpace(meta.Name), true
		}
	}
	for _, line := range bytes.Split(header, []byte{'\n'}) {
		if !bytes.HasPrefix(line, []byte("name:")) {
			continue
		}
		meta.Name = ""
		if yaml.Unmarshal(line, &meta) == nil {
			return strings.TrimSpace(meta.Name), true
		}
	}
	return "", false
}

// A line containing an indented "---" can be text inside a YAML block.
func endsInBlock(header []byte) bool {
	var doc yaml.Node
	if yaml.Unmarshal(header, &doc) != nil {
		return false
	}
	node := &doc
	for len(node.Content) > 0 {
		node = node.Content[len(node.Content)-1]
	}
	return node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
}

// Only the initial YAML document is metadata. A missing name falls back
// to the skill directory.
func skillName(r io.Reader, fallback string) (string, error) {
	const maxHeader = 256 << 10
	input := &io.LimitedReader{R: r, N: maxHeader + 1}
	reader := bufio.NewReader(input)
	var header bytes.Buffer
	triedPadded := false
	for first := true; ; first = false {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		if first {
			if strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")) != "---" {
				return "", nil
			}
		} else {
			end := strings.TrimRight(line, " \r\t\n") == "---"
			if !end && !triedPadded && strings.TrimSpace(line) == "---" {
				triedPadded = true
				end = !endsInBlock(header.Bytes())
			}
			if end {
				name, valid := declaredName(header.Bytes())
				if valid && name == "" {
					name = strings.TrimSpace(fallback)
				}
				return name, nil
			}
			header.WriteString(line)
		}
		if input.N == 0 && reader.Buffered() == 0 {
			return "", fmt.Errorf("技能元数据超过 %d KiB，无法核实名称", maxHeader>>10)
		}
		if err == io.EOF {
			return "", nil
		}
	}
}
