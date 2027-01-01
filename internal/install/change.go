package install

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"

	"dev-workflows/internal/adapters"
)

// Only the description of a change is exported. No file bodies or local
// configuration are returned by --json.
type Change struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Steps pin both sides of the change. The persistent undo log contains the
// previous bytes and the expected new digest, never a second copy of a new
// executable and never a user configuration file.
type step struct {
	Path      string      `json:"path"`
	Before    *image      `json:"before"`
	After     string      `json:"after"`
	AfterMode fs.FileMode `json:"afterMode"`
	next      *image
}

type batch struct {
	oldManager       string
	migrating        *image
	shellConflict    bool
	ideLauncher      string
	protectNames     bool
	ownedNames       []string
	pathEdit         *pathEdit
	profiles         Profiles
	releasing        map[string]bool
	root             *os.Root
	command          string
	steps            []step
	dirs             []string
	checks           map[string]string
	recovering       bool
	pending          *image
	token            string
	created, cleanup []string
}

func (p *Plan) start(home *os.Root, command string) {
	p.Count = 0
	p.batch = &batch{root: home, command: command, checks: map[string]string{}}
}

func (p *Plan) conflict(err error) {
	if err != nil {
		p.Conflicts++
		p.Problems = append(p.Problems, err.Error())
	}
}

func (b *batch) guard(name, hash string) error {
	if old, ok := b.checks[name]; ok && old != hash {
		return fmt.Errorf("%s 预期内容不一致", name)
	}
	b.checks[name] = hash
	return nil
}

func (b *batch) check() error {
	for name, want := range b.checks {
		got, err := readImage(b.root, name)
		if err != nil {
			return err
		}
		if hashOf(got) != want {
			return fmt.Errorf("%s 在核对期间发生变化", name)
		}
	}
	return nil
}

func hashOf(im *image) string {
	if im == nil {
		return ""
	}
	return digest(im.Data)
}

func sameMode(got, want fs.FileMode) bool {
	// Windows exposes the read-only attribute, not POSIX execute bits.
	if runtime.GOOS == "windows" {
		return (got & 0200) == (want & 0200)
	}
	return got == want
}

func sameImage(a, b *image) bool {
	if a == nil || b == nil {
		return a == b
	}
	return sameMode(a.Mode, b.Mode) && bytes.Equal(a.Data, b.Data)
}

func (p *Plan) stage(name string, before, after *image) error {
	b := p.batch
	if sameImage(before, after) {
		return b.guard(name, hashOf(after))
	}
	if slices.ContainsFunc(b.steps, func(s step) bool { return s.Path == name }) {
		return fmt.Errorf("%s 有重复的修改计划", name)
	}
	s := step{Path: name, Before: before, After: hashOf(after), next: after}
	if after != nil {
		s.AfterMode = after.Mode
	}
	action := "replace"
	switch {
	case before == nil:
		action = "create"
		p.Count++
	case after == nil:
		action = "remove"
		p.Removed++
	default:
		p.Updated++
	}
	p.Changes = append(p.Changes, Change{name, action})
	b.steps = append(b.steps, s)
	return nil
}

// A nil old value means the target must not exist, even when its content
// would match. Replace only bytes already verified from a trusted source.
func (p *Plan) change(name string, old, next []byte) error {
	im, err := readImage(p.batch.root, name)
	if err != nil {
		return err
	}
	if (im == nil) != (old == nil) || (im != nil && !bytes.Equal(im.Data, old)) {
		return fmt.Errorf("%s 与预期不符，保留原文件", name)
	}
	var after *image
	if next != nil {
		after = &image{next, 0600}
		if im != nil {
			after.Mode = im.Mode
		}
	}
	return p.stage(name, im, after)
}

func (p *Plan) addSkills() error {
	for _, e := range p.Entries {
		p.batch.dirs = append(p.batch.dirs, e.dirs...)
		for _, f := range e.files {
			if err := p.change(f.name, nil, f.data); err != nil {
				return err
			}
		}
		for _, f := range e.verify {
			if err := p.batch.guard(f.name, digest(f.data)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p Plan) verify() error {
	b := p.batch
	if !b.recovering {
		if err := b.checkTargets(false); err != nil {
			return err
		}
	}
	if err := b.check(); err != nil {
		return err
	}
	if b.command != "install" && b.command != "update" && b.command != "rollback" && b.command != "optimize" {
		return nil
	}
	// Re-scan all discovery roots. A concurrent install can add an alias
	// after preflight, including in a different client's compatibility root.
	check := planner{home: b.root, profiles: b.profiles, releasing: b.releasing, catalog: p.catalog, aliases: make(aliasIndex), history: true}
	for _, e := range p.Entries {
		if err := check.collisions(&e); err != nil {
			return err
		}
		if e.Tool == adapters.Cursor && e.Tool != e.Source {
			if ok, err := check.available(e.Source, e.Pack); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("%s 的共享来源已丢失", e.Pack)
			}
		}
	}
	return nil
}
