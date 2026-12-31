// Package install builds the exact same read-only plan for install previews,
// doctor and actual installation. Only Apply can change the filesystem.
package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"slices"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

type Tool = adapters.Tool

type Entry struct {
	Tool           Tool     `json:"tool"`
	Pack           string   `json:"pack"`
	Source         Tool     `json:"source"`
	Root           string   `json:"root"`
	Skills         []string `json:"skills"`
	State          string   `json:"state"`
	Problem        string   `json:"problem,omitempty"`
	Add            []string `json:"add,omitempty"`
	ReceiptVersion string   `json:"receiptVersion,omitempty"`
	Repair         string   `json:"repair,omitempty"`
	dirs           []string
	files          []file
	verify         []file
}

type Plan struct {
	UserPath      string            `json:"userPathAction,omitempty"`
	Profiles      Profiles          `json:"profiles,omitempty"`
	Registered    map[Tool][]string `json:"-"` // complete input inventory, even for a scoped plan
	Incomplete    bool              `json:"-"`
	Optimizations []Opportunity     `json:"optimizations,omitempty"`
	Entries       []Entry           `json:"entries"`
	// Count is the number of new files, including receipts.
	Count      int        `json:"newFiles"`
	Conflicts  int        `json:"conflicts"`
	Updated    int        `json:"updatedFiles"`
	Removed    int        `json:"removedFiles"`
	Changes    []Change   `json:"changes,omitempty"`
	Manager    *Manager   `json:"manager,omitempty"`
	Guidance   []Guidance `json:"guidance,omitempty"`
	Problems   []string   `json:"problems,omitempty"`
	Checkpoint string     `json:"checkpoint,omitempty"`
	Pending    string     `json:"pending,omitempty"`
	catalog    skills.Catalog
	batch      *batch
}

// A receipt is immutable per tool and pack. Reconstruct the expected paths
// from the embedded catalog; never trust paths from a local receipt.
type receipt struct {
	Version string            `json:"version"`
	Tool    Tool              `json:"tool"`
	Pack    string            `json:"pack"`
	Source  Tool              `json:"source"`
	SHA256  map[string]string `json:"sha256"`
}

func marker(tool Tool, pack string) string {
	return path.Join(".dev-workflows", "installs", string(tool), pack+".json")
}

func bindingPath(tool Tool, pack string) string {
	return path.Join(".dev-workflows", "shared", string(tool), pack+".json")
}

// A shared pack has no local skill files in the consumer's directory.
// Keep its choice of provider independent from the content receipt. Merely
// seeing a provider's skills cannot tell us what the consumer selected.
func binding(tool, src Tool, pack string) file {
	data, _ := json.Marshal(struct {
		Tool   Tool   `json:"tool"`
		Pack   string `json:"pack"`
		Source Tool   `json:"source"`
	}{tool, pack, src})
	return file{bindingPath(tool, pack), append(data, '\n')}
}

// HasRegistration also finds a consumer whose entire receipt directory
// is missing. The caller must still validate each record before use.
func HasRegistration(home *os.Root, t Tool, packs []string) bool {
	for _, pack := range packs {
		if fi, err := inspect(home, marker(t, pack)); err != nil || fi != nil {
			return true
		}
		if t == adapters.Cursor {
			if fi, err := inspect(home, bindingPath(t, pack)); err != nil || fi != nil {
				return true
			}
		}
	}
	return false
}

func payload(c skills.Catalog, t, src Tool, pack string) (files []file, record file) {
	return Profiles(nil).payload(c, t, src, pack)
}
func (roots Profiles) payload(c skills.Catalog, t, src Tool, pack string) (files []file, record file) {
	sums := make(map[string]string)
	for _, s := range c.InPack(pack) {
		base := path.Join(roots.SkillRoot(src), s.Name)
		if src == adapters.Codex {
			files = append(files, file{path.Join(base, "agents", "openai.yaml"), s.CodexUI()})
		}
		files = append(files, file{path.Join(base, "SKILL.md"), s.Body})
	}
	for _, f := range files {
		sums[f.name] = fmt.Sprintf("%x", sha256.Sum256(f.data))
	}
	doc, _ := json.MarshalIndent(receipt{c.Version, t, pack, src, sums}, "", "  ")
	return files, file{marker(t, pack), append(doc, '\n')}
}

type planner struct {
	profiles  Profiles
	releasing map[string]bool
	home      *os.Root
	catalog   skills.Catalog
	aliases   aliasIndex
	history   bool
	// A source may be shared before it exists on disk, but only if its own
	// preflight succeeded in this same transaction.
	ready map[Tool]map[string]bool
}

func (b *planner) registered(t Tool, pack string) (bool, error) {
	fi, err := inspect(b.home, marker(t, pack))
	return fi != nil, err
}

// Detect orphaned files even if an optional pack lost its receipt.
func (b *planner) present(t Tool, pack string) bool {
	if ok, err := b.registered(t, pack); ok || err != nil {
		return true
	}
	if t == adapters.Cursor {
		if info, err := inspect(b.home, bindingPath(t, pack)); err != nil || info != nil {
			return true
		}
	}
	for _, s := range b.catalog.InPack(pack) {
		if fi, err := inspect(b.home, path.Join(b.profiles.SkillRoot(t), s.Name)); fi != nil || err != nil {
			return true
		}
	}
	return false
}

// The 0.1.1 patch changes the installer, not the portable skill payload.
// Accept a 0.1.0 receipt only when it matches every reconstructed byte,
// including its provider, paths and all expected content digests.
func (b *planner) expected(t, src Tool, pack string) ([]file, file, string, error) {
	c := b.catalog
	files, r := b.profiles.payload(c, t, src, pack)
	if c.Version == "0.1.1" {
		c.Version = "0.1.0"
		_, old := payload(c, t, src, pack)
		if matches(b.home, old.name, old.data) == nil {
			return files, old, c.Version, nil
		}
	}
	if b.history {
		return b.historical(t, src, pack, files, r)
	}
	return files, r, b.catalog.Version, nil
}

func (b *planner) available(t Tool, pack string) (bool, error) {
	if !b.profiles.shareable(t) {
		return false, nil
	}
	if b.ready[t][pack] {
		return true, nil
	}
	ok, err := b.registered(t, pack)
	if err != nil || !ok {
		return false, err
	}
	files, r, _, err := b.expected(t, t, pack)
	if err != nil {
		return false, err
	}
	if err := matches(b.home, r.name, r.data); err != nil {
		return false, err
	}
	for _, f := range files {
		if err := matches(b.home, f.name, f.data); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (b *planner) source(t Tool, pack string, exists bool) (Tool, error) {
	if t != adapters.Cursor {
		return t, nil
	}
	// Keep a previous choice stable, even if another supported client
	// has since been installed.
	if exists {
		for _, src := range adapters.Tools {
			_, r, _, err := b.expected(t, src, pack)
			if err != nil {
				return t, err
			}
			if matches(b.home, r.name, r.data) == nil {
				return src, nil
			}
		}
		return t, fmt.Errorf("%s 不匹配当前版本 %s，保留原状", marker(t, pack), b.catalog.Version)
	}
	link := bindingPath(t, pack)
	if info, err := inspect(b.home, link); err != nil {
		return t, err
	} else if info != nil {
		for _, src := range []Tool{adapters.Codex, adapters.Claude} {
			if matches(b.home, link, binding(t, src, pack).data) == nil {
				return src, nil
			}
		}
		return t, fmt.Errorf("共享来源记录 %s 无效，保留原状", link)
	}
	for _, src := range []Tool{adapters.Codex, adapters.Claude} {
		ok, err := b.available(src, pack)
		if err != nil {
			return t, err
		}
		if ok {
			return src, nil
		}
	}
	return t, nil
}

func (b *planner) collisions(e *Entry) error {
	if err := b.aliases.check(b.home, e, b.profiles); err != nil {
		return err
	}
	var roots []string
	switch e.Tool {
	case adapters.Codex:
		roots = []string{b.profiles.profile(adapters.Codex) + "/skills"}
	case adapters.Cursor:
		roots = []string{".codex/skills"}
		for _, other := range []Tool{adapters.Codex, adapters.Claude, adapters.Cursor} {
			if other == e.Source {
				continue
			}
			if other != adapters.Cursor {
				owned, err := b.available(other, e.Pack)
				if err != nil {
					return err
				}
				if owned {
					continue
				}
			}
			roots = append(roots, other.Root())
		}
	}
	for _, name := range e.Skills {
		var paths []string
		for _, root := range roots {
			paths = append(paths, path.Join(root, name))
		}
		if e.Tool == adapters.Claude || e.Tool == adapters.Cursor {
			paths = append(paths, path.Join(path.Dir(b.profiles.SkillRoot(e.Tool)), "commands", name+".md"))
		}
		for _, p := range paths {
			fi, err := inspect(b.home, p)
			if err != nil {
				return err
			}
			if fi != nil {
				if b.releasing[p] {
					if err := checkStandalone(b.home, p, true); err != nil {
						return err
					}
					continue
				}
				return fmt.Errorf("发现同名入口 %s，请先检查来源", p)
			}
		}
	}
	return nil
}

func (b *planner) inspectPack(e *Entry) error {
	t, pack := e.Tool, e.Pack
	registered, err := b.registered(t, pack)
	if err != nil {
		return err
	}
	src, err := b.source(t, pack, registered)
	if err != nil {
		return err
	}
	e.Source = src
	e.Root = b.profiles.SkillRoot(src)
	if err := b.collisions(e); err != nil {
		return err
	}
	files, r, version, err := b.expected(t, src, pack)
	e.ReceiptVersion = version
	if err != nil {
		return err
	}
	if t == adapters.Cursor {
		link := binding(t, src, pack)
		info, err := inspect(b.home, link.name)
		if err != nil {
			return err
		}
		if info != nil {
			if t == src || matches(b.home, link.name, link.data) != nil {
				return fmt.Errorf("共享来源与 %s 不一致，请核对 %s", r.name, link.name)
			}
			if !registered {
				e.Repair = r.name
			}
		} else if t != src {
			e.files = append(e.files, link)
			if registered {
				e.Repair = link.name
			}
		}
		if t != src {
			e.verify = append(e.verify, link)
		}
	}
	// Recheck both pre-existing and new files after writing. A shared
	// source can change between preflight and registration.
	e.verify = append(e.verify, files...)
	e.verify = append(e.verify, r)
	if registered {
		if err := matches(b.home, r.name, r.data); err != nil {
			return fmt.Errorf("登记与版本 %s 不匹配（%w）", b.catalog.Version, err)
		}
	}
	if t != src {
		provided, owner, _, err := b.expected(src, src, pack)
		if err != nil {
			return err
		}
		e.verify = append(e.verify, owner)
		ok, err := b.available(src, pack)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("共用的 %s 缺少登记 %s", src, marker(src, pack))
		}
		// Both receipts can be authentic yet describe different releases
		// after a partial backup restore. Compare expected bytes, not version
		// labels. A provider planned earlier in this batch need not exist yet.
		if !slices.EqualFunc(files, provided, func(a, b file) bool { return a.name == b.name && bytes.Equal(a.data, b.data) }) {
			return fmt.Errorf("%s 与共享来源 %s 的文件摘要不一致，请核对两个工具的备份", r.name, owner.name)
		}
	} else if registered {
		for _, f := range files {
			if err := matches(b.home, f.name, f.data); err != nil {
				return err
			}
		}
	} else {
		for _, name := range e.Skills {
			dir := path.Join(e.Root, name)
			fi, err := inspect(b.home, dir)
			if err != nil {
				return err
			}
			if fi != nil {
				return fmt.Errorf("%s 已存在且未经本工具登记，保留原状", dir)
			}
			e.dirs = append(e.dirs, dir)
		}
		e.files = files
	}
	if !registered {
		e.files = append(e.files, r)
	}
	e.State = "ok"
	if len(e.files) > 0 {
		e.State = "missing"
		for _, f := range e.files {
			e.Add = append(e.Add, f.name)
		}
	}
	return nil
}

// Build includes core and all registered packs when no explicit packs are
// provided (doctor). Pass ["core"] for a baseline install.
func Build(home *os.Root, c skills.Catalog, tools []Tool, packs []string) Plan {
	return Profiles(nil).build(home, c, tools, packs, false, nil)
}

func (roots Profiles) build(home *os.Root, c skills.Catalog, tools []Tool, packs []string, history bool, scope map[key]bool) Plan {
	b := planner{home: home, profiles: roots, catalog: c, ready: make(map[Tool]map[string]bool), aliases: make(aliasIndex), history: history}
	plan := Plan{catalog: c}
	for _, t := range adapters.Tools {
		if !slices.Contains(tools, t) {
			continue
		}
		b.ready[t] = map[string]bool{}
		// An old shared core without a binding identifies an unmigrated
		// installation. In 0.1.0 an absent optional receipt alone cannot
		// distinguish an intentional subset from a lost registration.
		legacyShared := false
		for _, pack := range c.Packs() {
			if scope != nil {
				if !scope[key{t, pack}] {
					continue
				}
			} else if len(packs) == 0 {
				if pack != "core" && !b.present(t, pack) {
					if legacyShared {
						for _, owner := range []Tool{adapters.Codex, adapters.Claude} {
							if ok, _ := b.registered(owner, pack); ok {
								plan.Entries = append(plan.Entries, Entry{
									Tool: t, Pack: pack, Root: owner.Root(), Source: owner, State: "unknown",
									Problem: "0.1.0 未单独保存共享范围，无法判断是否曾选装此包。请按原选择核对。",
								})
								break
							}
						}
					}
					continue
				}
			} else if pack != "core" && !slices.Contains(packs, pack) {
				continue
			}
			e := Entry{Tool: t, Pack: pack, Source: t, Root: roots.SkillRoot(t)}
			for _, s := range c.InPack(pack) {
				e.Skills = append(e.Skills, s.Name)
			}
			if err := b.inspectPack(&e); err != nil {
				e.State = "conflict"
				e.Problem = err.Error()
				plan.Conflicts++
			} else {
				if pack == "core" && t == adapters.Cursor && e.Source != t && e.ReceiptVersion == "0.1.0" && e.Repair != "" {
					legacyShared = true
				}
				b.ready[t][pack] = true
				plan.Count += len(e.files)
			}
			plan.Entries = append(plan.Entries, e)
		}
	}
	return plan
}

func (p Plan) Apply(home *os.Root) error {
	if p.Conflicts > 0 {
		return fmt.Errorf("存在 %d 处冲突，未写入", p.Conflicts)
	}
	if p.batch == nil {
		p.start(home, "install")
		if err := p.addSkills(); err != nil {
			return err
		}
	}
	return p.commit(home)
}
