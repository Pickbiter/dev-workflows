package install

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

func parents(name string, visit func(string)) {
	for d := path.Dir(name); d != "."; d = path.Dir(d) {
		visit(d)
	}
}

// Never pass a directory from a local state file directly to rmdir.
func validateDirs(c skills.Catalog, dirs []string, profiles Profiles) error {
	valid := map[string]bool{}
	add := func(name string) { parents(name, func(d string) { valid[d] = true }) }
	add(managerPath())
	add(activation().name)
	add(sessionBin().name)
	for _, file := range commandFiles() {
		add(file.name)
	}
	add(statePath)
	add(bindingPath(adapters.Cursor, "core"))
	for _, t := range adapters.Tools {
		add(marker(t, "core"))
		for _, s := range c.Skills {
			name := path.Join(profiles.SkillRoot(t), s.Name, "SKILL.md")
			if t == adapters.Codex {
				name = path.Join(profiles.SkillRoot(t), s.Name, "agents", "openai.yaml")
			}
			add(name)
		}
		for _, f := range profiles.guidance("", c.Version, methods[t]) {
			add(f.name)
		}
	}
	for _, dir := range dirs {
		if !valid[dir] || profiles.anchor(dir) {
			return fmt.Errorf("未知的目录登记 %q", dir)
		}
	}
	return nil
}

// Remember only missing parents of new files. A pre-existing empty
// .claude/rules or .local/bin must survive an install/uninstall cycle.
func (b *batch) directories(c skills.Catalog, reg inventory, s *state, keep bool) error {
	add := map[string]bool{}
	for _, d := range b.steps {
		if d.Before == nil {
			parents(d.Path, func(dir string) { add[dir] = true })
		}
	}
	if keep {
		add[baseDir] = true
	}
	for dir := range add {
		info, err := inspect(b.root, dir)
		if err != nil {
			return err
		}
		if info == nil {
			b.created = append(b.created, dir)
			if !slices.Contains(s.Dirs, dir) {
				s.Dirs = append(s.Dirs, dir)
			}
		}
	}
	slices.Sort(b.created)
	slices.Sort(s.Dirs)
	// Release ownership as soon as a directory no longer has managed
	// children. It may be recreated by the user before a later uninstall.
	retained := map[string]bool{}
	mark := func(name string) { parents(name, func(dir string) { retained[dir] = true }) }
	if keep {
		mark(managerPathFor(s.Version))
		if s.Session {
			mark(activation().name)
			if s.Version >= "0.1.6" {
				mark(sessionBin().name)
			}
		}
		entries := storedEntries(s.Version)
		for _, mode := range s.modes() {
			if entry, ok := entries[mode]; ok {
				mark(entry.name)
			}
		}
		mark(statePath)
		for k, source := range reg {
			mark(marker(k.tool, k.pack))
			if source != k.tool {
				mark(bindingPath(k.tool, k.pack))
				continue
			}
			for _, skill := range c.InPack(k.pack) {
				dir := path.Join(b.profiles.SkillRoot(k.tool), skill.Name)
				mark(path.Join(dir, "SKILL.md"))
				if k.tool == adapters.Codex {
					mark(path.Join(dir, "agents", "openai.yaml"))
				}
			}
		}
		for _, method := range s.Guidance {
			for _, f := range b.profiles.guidance(b.root.Name(), s.Version, method) {
				mark(f.name)
			}
		}
	}
	s.Dirs = slices.DeleteFunc(s.Dirs, func(dir string) bool {
		if retained[dir] {
			return false
		}
		b.cleanup = append(b.cleanup, dir)
		return true
	})
	// Prior installers exclusively created skill directories but did not
	// record parents. Remove those directories only if empty.
	for _, step := range b.steps {
		if step.next != nil || !strings.HasSuffix(step.Path, "/SKILL.md") {
			continue
		}
		dir := path.Dir(step.Path)
		if path.Dir(dir) == adapters.Codex.Root() {
			b.cleanup = append(b.cleanup, dir+"/agents")
		}
		b.cleanup = append(b.cleanup, dir)
	}
	return nil
}
