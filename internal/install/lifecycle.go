package install

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

type Request struct {
	ProfileMode    string
	Command        string
	Tools          []Tool
	Packs          []string
	Guidance       string
	CodexHook      bool
	ManagerOnly    bool
	CommandMode    string
	RecommendFresh bool
	ShellConflict  bool
	IDELauncher    string
}

// Prepare never creates a directory, acquires a lock, launches a client,
// or edits a profile. Preview and execution share the exact same plan.
func Prepare(home *os.Root, c skills.Catalog, req Request) Plan {
	p := Plan{catalog: c}
	p.start(home, req.Command)
	p.conflict(p.prepare(req))
	if p.Conflicts == 0 && len(p.batch.steps) > 0 && (!p.batch.recovering || p.batch.protectNames) {
		p.conflict(p.batch.checkTargets(true))
	}
	return p
}

func (p *Plan) prepare(req Request) error {
	b, c := p.batch, p.catalog
	home := b.root
	b.shellConflict, b.ideLauncher = req.ShellConflict, req.IDELauncher
	if req.IDELauncher != "" && (!ValidIDELauncher(req.IDELauncher) || req.Command != "install" && req.Command != "update") {
		return fmt.Errorf("IDE 启动入口仅支持安装或升级时选择 vscode、cursor、all 或 off")
	}
	if mode := req.CommandMode; mode != "" {
		if !ValidCommandMode(mode) {
			return fmt.Errorf("当前系统不支持命令入口 %q", mode)
		}
		if req.Command != "install" && req.Command != "update" {
			return fmt.Errorf("仅安装和升级可以更改命令入口")
		}
	}
	pending, err := readImage(home, pendingPath)
	if err != nil {
		return err
	}
	if pending != nil {
		log, err := loadLog(home, c, pending.Data, true)
		if err != nil {
			return fmt.Errorf("%s 异常（%w）", pendingPath, err)
		}
		p.Pending = log.Command
		if req.Command != "recover" {
			return fmt.Errorf("上次 %s 未完成，请在原解压目录运行 %s", log.Command, BundleCommand("recover --dry-run"))
		}
		b.profiles = log.Profiles
		p.Profiles = log.Profiles
		return p.restore(log, pending, true)
	}
	if req.Command == "recover" {
		return fmt.Errorf("没有待恢复的操作")
	}
	previous, err := readImage(home, previousPath)
	if err != nil {
		return err
	}
	var log undoLog
	if previous != nil {
		log, err = loadLog(home, c, previous.Data, false)
		if err != nil {
			return fmt.Errorf("%s 异常（%w）", previousPath, err)
		}
		p.Checkpoint = "available"
	}
	im, err := readImage(home, statePath)
	if err != nil {
		return err
	}
	var raw []byte
	if im != nil {
		raw = im.Data
	}
	s, err := readState(c, raw)
	if err != nil {
		return fmt.Errorf("%s 异常（%w）", statePath, err)
	}
	reg, err := inventoryOf(home, c, s)
	if err != nil {
		p.Incomplete = errors.Is(err, errMissingRecord)
		return err
	}
	p.Registered = reg.index(c)
	was := reg.tools()
	if err := p.bindProfiles(&s, req, was); err != nil {
		return err
	}
	if s.Version != c.Version && req.Command != "doctor" && req.Command != "update" && req.Command != "uninstall" {
		return fmt.Errorf("已安装 %s，请在新版解压目录运行 %s。如需回滚旧快照，请使用原版管理器", s.Version, BundleCommand("update --dry-run"))
	}
	if req.Command == "optimize" {
		return p.optimize(reg, s, previous, req)
	}
	if req.Command == "rollback" {
		if previous == nil {
			return fmt.Errorf("没有可回滚的升级快照")
		}
		if im == nil {
			return fmt.Errorf("管理器登记缺失，不能回滚")
		}
		if err := p.validateCurrent(reg, s, log); err != nil {
			return err
		}
		if err := p.rollbackTarget(&log, s); err != nil {
			return err
		}
		return p.restore(log, previous, false)
	}
	if req.Command == "update" || req.Command == "uninstall" {
		if len(req.Tools) == 0 {
			for _, t := range was {
				if len(req.Packs) == 0 || slices.ContainsFunc(req.Packs, func(pack string) bool { return reg[key{t, pack}] != "" }) {
					req.Tools = append(req.Tools, t)
				}
			}
		}
		if len(req.Tools) == 0 && im == nil {
			return fmt.Errorf("没有已登记的安装，请在解压目录运行 %s", BundleCommand("setup"))
		}
		selected, err := reg.selectPacks(req)
		if err != nil {
			return err
		}
		q := b.profiles.build(home, c, adapters.Tools, nil, true, selected)
		p.Entries, p.Conflicts = q.Entries, q.Conflicts
		if p.Conflicts > 0 {
			return nil
		}
		if err := p.managePacks(reg); err != nil {
			return err
		}
	} else if !req.ManagerOnly {
		q := b.profiles.build(home, c, req.Tools, req.Packs, req.Command == "doctor", nil)
		p.Entries, p.Conflicts = q.Entries, q.Conflicts
		if req.Command == "doctor" {
			p.Count = q.Count
			for i := range p.Entries {
				e := &p.Entries[i]
				if e.State == "missing" && legacyBinding(*e) {
					e.State = "ok"
					e.Repair = ""
					e.Add = nil
					p.Count--
				}
			}
		} else if p.Conflicts == 0 {
			if err := p.addSkills(); err != nil {
				return err
			}
			for _, e := range p.Entries {
				reg[key{e.Tool, e.Pack}] = e.Source
			}
		}
	}
	if req.CodexHook && !slices.Contains(req.Tools, adapters.Codex) {
		return fmt.Errorf("--codex-hook 需要选择已安装或待安装的 codex")
	}
	keep := req.Command != "uninstall" || len(reg) > 0
	// A legacy partial uninstall must not introduce a manager or profile.
	managed := im != nil || req.Command == "install" || req.Command == "update"
	p.conflict(p.manager(&s, keep && managed))
	if req.RecommendFresh && req.CommandMode == "" && im == nil && req.Command == "install" {
		req.CommandMode = "recommended"
	}
	p.conflict(p.commandEntry(&s, req.CommandMode, keep && managed, im == nil && managed))
	p.conflict(p.session(&s, keep && managed))
	if s.Guidance[adapters.Codex] == "session-start" && !slices.Contains(req.Tools, adapters.Codex) && keep && req.Command != "doctor" {
		if req.Command == "update" && s.Version != c.Version {
			s.HookVersion = s.guidanceVersion(adapters.Codex)
		}
		if s.HookVersion != "" && !slices.Contains(s.modes(), "local-bin") {
			return fmt.Errorf("旧版 Codex 钩子仍依赖原管理器路径，请在升级范围中包含 codex")
		}
	}
	if req.Command == "update" && s.Version != c.Version && s.Guidance[adapters.Cursor] == "local-plugin" && !slices.Contains(req.Tools, adapters.Cursor) {
		s.CursorVersion = s.guidanceVersion(adapters.Cursor)
	}
	for _, t := range req.Tools {
		pref := req.Guidance
		if req.Command == "install" && pref == "" && !slices.Contains(was, t) {
			pref = "auto"
		}
		// keep suppresses the default auto on a new client. An empty
		// preference retains the established state, including blocked rules.
		if pref == "keep" {
			pref = ""
		}
		if req.CodexHook && t == adapters.Codex {
			pref = "required"
		}
		if req.Command == "uninstall" && !slices.Contains(reg.tools(), t) {
			pref = "off"
		}
		p.conflict(p.guidance(&s, t, pref, req.CodexHook))
	}
	if req.Command == "doctor" && p.Conflicts == 0 && len(req.Tools) > 0 {
		p.Optimizations = b.profiles.opportunities(home, c, reg, req.Packs)
	}
	if p.Conflicts > 0 || req.Command == "doctor" {
		return nil
	}
	if req.Command == "update" {
		s.Version = c.Version
	}
	s.Packs = reg.index(c)
	for t := range s.Profiles {
		if len(s.Packs[t]) == 0 {
			delete(s.Profiles, t)
		}
	}
	if err := b.directories(c, reg, &s, keep && managed); err != nil {
		return err
	}
	var next []byte
	if keep && managed {
		next = encode(s)
	}
	if err := p.change(statePath, raw, next); err != nil {
		return err
	}
	return p.checkpoint(previous)
}

func legacyBinding(e Entry) bool {
	return e.ReceiptVersion == "0.1.0" && e.Tool == adapters.Cursor && e.Source != e.Tool && e.Repair == bindingPath(e.Tool, e.Pack)
}

func (p *Plan) managePacks(reg inventory) error {
	remove := p.batch.command == "uninstall"
	for i := range p.Entries {
		e := &p.Entries[i]
		if e.State != "ok" && !legacyBinding(*e) {
			return fmt.Errorf("%s / %s 登记不完整，请在解压目录运行 %s 核对 %s", e.Tool, e.Pack, BundleCommand("doctor"), e.Repair)
		}
		k := key{e.Tool, e.Pack}
		if reg[k] != e.Source {
			return fmt.Errorf("%s / %s 来源异常", e.Tool, e.Pack)
		}
		target, record := p.batch.profiles.payload(p.catalog, e.Tool, e.Source, e.Pack)
		old := map[string][]byte{}
		for _, f := range e.verify {
			old[f.name] = f.data
		}
		if e.Source != e.Tool {
			target = nil
			link := binding(e.Tool, e.Source, e.Pack)
			switch {
			case legacyBinding(*e):
				if !remove {
					if err := p.change(link.name, nil, link.data); err != nil {
						return err
					}
				}
			case remove:
				if err := p.change(link.name, link.data, nil); err != nil {
					return err
				}
			default:
				if err := p.batch.guard(link.name, digest(link.data)); err != nil {
					return err
				}
			}
		}
		target = append(target, record)
		for _, f := range target {
			if old[f.name] == nil {
				return fmt.Errorf("缺少 %s 的原始校验内容", f.name)
			}
			next := f.data
			if remove {
				next = nil
			}
			if err := p.change(f.name, old[f.name], next); err != nil {
				return err
			}
		}
		e.State = "ok"
		e.Add = nil
		e.Repair = ""
		if remove {
			delete(reg, k)
			e.State = "remove"
		} else if e.ReceiptVersion != p.catalog.Version {
			e.State = "update"
		}
	}
	return nil
}

func (p *Plan) validateCurrent(reg inventory, s state, log undoLog) error {
	selected := map[key]bool{}
	for _, t := range log.Targets {
		k := key{t.Tool, t.Pack}
		if reg[k] == "" {
			return fmt.Errorf("回滚所需登记丢失 %s / %s", t.Tool, t.Pack)
		}
		selected[k] = true
	}
	q := p.batch.profiles.build(p.batch.root, p.catalog, adapters.Tools, nil, true, selected)
	p.Entries = q.Entries
	for _, e := range q.Entries {
		if e.State != "ok" && !legacyBinding(e) {
			return fmt.Errorf("回滚前核对失败 %s / %s %s", e.Tool, e.Pack, e.Problem)
		}
	}
	// Validate the installed manager and rules even when they did not
	// change during the update. The inverse plan supplies its own checks.
	check := Plan{catalog: p.catalog}
	check.start(p.batch.root, "rollback")
	check.batch.profiles = p.batch.profiles
	if err := check.manager(&s, true); err != nil {
		return err
	}
	if err := check.commandEntry(&s, "", true, false); err != nil {
		return err
	}
	if err := check.session(&s, true); err != nil {
		return err
	}
	for _, t := range log.GuidanceTools {
		if err := check.guidance(&s, t, "", false); err != nil {
			return err
		}
	}
	return nil
}
