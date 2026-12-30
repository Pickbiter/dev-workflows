package install

import (
	"fmt"
	"io"
	"os"
	"slices"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

// A recommendation is read-only. Only optimize can change an established
// source. Never treat an independently managed Codex or Claude skill as a
// disposable copy.
type Opportunity struct {
	Pack     string `json:"pack"`
	Provider Tool   `json:"provider"`
}

func (roots Profiles) opportunities(home *os.Root, c skills.Catalog, reg inventory, packs []string) []Opportunity {
	var out []Opportunity
	for _, pack := range c.Packs() {
		if len(packs) > 0 && !slices.Contains(packs, pack) {
			continue
		}
		if reg[key{adapters.Cursor, pack}] != adapters.Cursor {
			continue
		}
		_, cursor := payload(c, adapters.Cursor, adapters.Cursor, pack)
		if matches(home, cursor.name, cursor.data) != nil {
			continue
		}
		for _, provider := range []Tool{adapters.Codex, adapters.Claude} {
			if !roots.shareable(provider) || reg[key{provider, pack}] != provider {
				continue
			}
			_, receipt := payload(c, provider, provider, pack)
			if matches(home, receipt.name, receipt.data) == nil {
				out = append(out, Opportunity{pack, provider})
				break
			}
		}
	}
	return out
}

// A custom file in the standalone skill directory would become invisible or
// collide with the new provider. Preserve the entire pack in that situation.
func checkStandalone(home *os.Root, dir string, empty bool) error {
	fi, err := inspect(home, dir)
	if err != nil {
		return err
	}
	if fi == nil || !fi.IsDir() {
		return fmt.Errorf("缺少独立技能目录 %s", dir)
	}
	f, err := home.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	entries, err := f.ReadDir(2)
	// ReadDir(2) may return io.EOF on an empty directory.
	if err != nil && err != io.EOF {
		return err
	}
	if empty && len(entries) == 0 || !empty && len(entries) == 1 && entries[0].Name() == "SKILL.md" {
		return nil
	}
	return fmt.Errorf("%s 存在其他内容，保留独立技能", dir)
}

func (p *Plan) optimize(reg inventory, s state, previous *image, req Request) error {
	if s.Manager == "" {
		return fmt.Errorf("请先用当前版本安装或升级管理器")
	}
	b, c := p.batch, p.catalog
	if err := p.manager(&s, true); err != nil {
		return err
	}
	if err := p.commandEntry(&s, "", true, false); err != nil {
		return err
	}
	if err := p.session(&s, true); err != nil {
		return err
	}
	// Validate all potential pairs before deriving changes. A hand-edited
	// receipt must be reported as a conflict, not simply evade optimization.
	selected := map[key]bool{}
	for k, source := range reg {
		if k.tool != adapters.Cursor || source != k.tool || len(req.Packs) > 0 && !slices.Contains(req.Packs, k.pack) {
			continue
		}
		for _, provider := range []Tool{adapters.Codex, adapters.Claude} {
			owner := key{provider, k.pack}
			if b.profiles.shareable(provider) && reg[owner] == provider {
				selected[owner] = true
				selected[k] = true
			}
		}
	}
	q := b.profiles.build(b.root, c, adapters.Tools, nil, true, selected)
	p.Entries, p.Conflicts = q.Entries, q.Conflicts
	if p.Conflicts > 0 {
		return nil
	}
	for _, e := range p.Entries {
		if e.State != "ok" {
			return fmt.Errorf("%s / %s 登记不完整，请先运行 %s", e.Tool, e.Pack, p.Manager.Command("doctor"))
		}
	}
	p.Optimizations = b.profiles.opportunities(b.root, c, reg, req.Packs)
	if len(p.Optimizations) == 0 {
		return nil
	}
	var changed []Entry
	b.releasing = map[string]bool{}
	for _, op := range p.Optimizations {
		// Both complete receipts and every skill body just matched the same
		// embedded release. Bind only these two clients to the checkpoint.
		for _, e := range p.Entries {
			if e.Pack != op.Pack {
				continue
			}
			switch e.Tool {
			case op.Provider:
				for _, f := range e.verify {
					if err := b.guard(f.name, digest(f.data)); err != nil {
						return err
					}
				}
			case adapters.Cursor:
				for _, name := range e.Skills {
					dir := adapters.Cursor.Root() + "/" + name
					if err := checkStandalone(b.root, dir, false); err != nil {
						return err
					}
					b.releasing[dir] = true
				}
				files, old := payload(c, adapters.Cursor, adapters.Cursor, op.Pack)
				_, next := payload(c, adapters.Cursor, op.Provider, op.Pack)
				link := binding(adapters.Cursor, op.Provider, op.Pack)
				if err := p.change(link.name, nil, link.data); err != nil {
					return err
				}
				if err := p.change(old.name, old.data, next.data); err != nil {
					return err
				}
				for _, f := range files {
					if err := p.change(f.name, f.data, nil); err != nil {
						return err
					}
				}
				reg[key{e.Tool, e.Pack}] = op.Provider
				e.Source, e.Root, e.State = op.Provider, op.Provider.Root(), "share"
			default:
				continue
			}
			changed = append(changed, e)
		}
	}
	p.Entries = changed
	old := encode(s)
	if err := b.directories(c, reg, &s, true); err != nil {
		return err
	}
	if err := p.change(statePath, old, encode(s)); err != nil {
		return err
	}
	return p.checkpoint(previous)
}
