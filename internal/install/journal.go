package install

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

type undoLog struct {
	Format        int       `json:"format"`
	Command       string    `json:"command"`
	Steps         []step    `json:"steps"`
	Created       []string  `json:"created,omitempty"`
	Token         string    `json:"token,omitempty"`
	Targets       []target  `json:"targets,omitempty"`
	GuidanceTools []Tool    `json:"guidanceTools,omitempty"`
	Profiles      Profiles  `json:"profiles,omitempty"`
	UserPath      *pathEdit `json:"userPath,omitempty"`
}

type target struct {
	Tool Tool   `json:"tool"`
	Pack string `json:"pack"`
}

func (b *batch) encodePending() []byte {
	return encode(undoLog{Format: 1, Profiles: b.profiles, UserPath: b.pathEdit, Command: b.command, Steps: b.steps, Created: b.created, Token: b.token})
}

type pins map[string]map[string]bool

func (m pins) add(name, hash string) {
	if m[name] == nil {
		m[name] = map[string]bool{}
	}
	m[name][hash] = true
}

// Neither an edited journal nor a forged relative path can turn recovery
// into a general-purpose file writer. Rebuild the finite set of targets,
// including every historical receipt, from the executable.
func (profiles Profiles) allowedFiles(home string, c skills.Catalog) pins {
	m := pins{managerPath(): {}, statePath: {}, previousPath: {}}
	add := func(f file) { m.add(f.name, digest(f.data)) }
	for _, t := range adapters.Tools {
		for _, pack := range c.Packs() {
			for _, src := range adapters.Tools {
				if t != src && (t != adapters.Cursor || src == adapters.Cursor) {
					continue
				}
				if src != t && !profiles.shareable(src) {
					continue
				}
				files, r := profiles.payload(c, t, src, pack)
				add(r)
				for _, f := range files {
					add(f)
				}
				if t != src {
					add(binding(t, src, pack))
				}
				for version := range legacy {
					if version < "0.1.5" && !profiles.shareable(src) {
						continue
					}
					rec, old := profiles.oldReceipt(version, t, src, pack, files)
					add(old)
					for name, sha := range rec.SHA256 {
						m.add(name, sha)
					}
				}
			}
		}
	}
	for _, method := range []string{"agents-md", "user-rule", "local-plugin", "session-start"} {
		for _, version := range []string{c.Version, "0.1.7", "0.1.6", "0.1.5", "0.1.4", "0.1.3"} {
			for _, f := range profiles.guidance(home, version, method) {
				add(f)
			}
		}
	}
	add(activation())
	add(oldActivation())
	add(activationFor("0.1.6"))
	add(activationFor("0.1.7"))
	for _, f := range storedEntries("0.1.7") {
		if f.data != nil {
			add(f)
		}
	}
	if f := launcherFor(baseDir+"/bin", "0.1.7"); f.data != nil {
		add(f)
	}
	for _, f := range legacyCommandFiles() {
		add(f)
	}
	for _, f := range commandFiles() {
		if f.data != nil {
			add(f)
		} else {
			m[f.name] = map[string]bool{}
		}
	}
	if f := sessionBin(); f.data != nil {
		add(f)
	} else {
		m[f.name] = map[string]bool{}
	}
	return m
}

func loadLog(home *os.Root, c skills.Catalog, raw []byte, pending bool) (undoLog, error) {
	var log undoLog
	if err := decode(raw, &log); err != nil {
		return log, err
	}
	if log.Format != 1 || len(log.Steps) == 0 || !slices.Contains([]string{"install", "uninstall", "update", "optimize", "rollback"}, log.Command) || (!pending && log.Command != "update" && log.Command != "optimize") {
		return log, fmt.Errorf("不支持的恢复记录")
	}
	if err := log.Profiles.verify(home); err != nil {
		return log, err
	}
	if err := validateDirs(c, log.Created, log.Profiles); err != nil {
		return log, err
	}
	for _, t := range log.Targets {
		if !slices.Contains(adapters.Tools, t.Tool) || !slices.Contains(c.Packs(), t.Pack) {
			return log, fmt.Errorf("恢复范围无效")
		}
	}
	for i, t := range log.GuidanceTools {
		if slices.Contains(log.GuidanceTools[:i], t) || !slices.ContainsFunc(log.Targets, func(k target) bool { return k.Tool == t }) {
			return log, fmt.Errorf("恢复约定范围无效")
		}
	}
	if (pending && (len(log.Token) != 26 || strings.Trim(log.Token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "")) || (!pending && log.Token != "") {
		return log, fmt.Errorf("恢复记录的临时文件标识无效")
	}
	valid := log.Profiles.allowedFiles(home.Name(), c)
	seen := map[string]bool{}
	newParents := map[string]bool{}
	for _, d := range log.Steps {
		if _, ok := valid[d.Path]; !ok || seen[d.Path] || (d.Path == previousPath && !pending) || (d.Before == nil && d.After == "") {
			return log, fmt.Errorf("恢复记录目标无效 %q", d.Path)
		}
		seen[d.Path] = true
		if d.Before == nil {
			parents(d.Path, func(dir string) { newParents[dir] = true })
		}
		if isNativeEntry(d.Path) {
			if (d.Before != nil && (!sameMode(d.Before.Mode, 0700) || !trustedLauncher(hashOf(d.Before)))) || (d.After != "" && (!sameMode(d.AfterMode, 0700) || !trustedLauncher(d.After))) {
				return log, fmt.Errorf("无法恢复未登记的原生命令入口")
			}
			continue
		}
		if d.Path == sessionBin().name && ((d.Before != nil && !sameMode(d.Before.Mode, 0700)) || (d.After != "" && !sameMode(d.AfterMode, 0700))) {
			return log, fmt.Errorf("转发器权限异常")
		}
		for mode, entry := range commandFiles() {
			if d.Path == entry.name && ((d.Before != nil && !sameMode(d.Before.Mode, entryMode(mode))) || (d.After != "" && !sameMode(d.AfterMode, entryMode(mode)))) {
				return log, fmt.Errorf("管理命令入口权限不符")
			}
		}
		if d.Before != nil && d.Before.Mode != d.Before.Mode.Perm() {
			return log, fmt.Errorf("%s 文件模式无效", d.Path)
		}
		switch d.Path {
		case activation().name:
			if (d.Before != nil && (!sameMode(d.Before.Mode, 0600) || !valid[d.Path][hashOf(d.Before)])) || (d.After != "" && (!sameMode(d.AfterMode, 0600) || !valid[d.Path][d.After])) {
				return log, fmt.Errorf("终端启用文件校验失败")
			}
		case statePath:
			if d.Before != nil {
				if _, err := readState(c, d.Before.Data); err != nil {
					return log, err
				}
			}
		case previousPath:
			if d.Before != nil {
				if _, err := loadLog(home, c, d.Before.Data, false); err != nil {
					return log, err
				}
			}
		case oldManagerPath():
			// A migration changes the signed-off historical executable to a
			// registered Unix forwarder. Rollback performs the inverse transition.
			if d.Before != nil && !valid[d.Path][hashOf(d.Before)] && !previousManager(hashOf(d.Before)) ||
				d.After != "" && !valid[d.Path][d.After] && !previousManager(d.After) {
				return log, fmt.Errorf("旧管理器或兼容入口来源未知")
			}
		case managerPath():
			// Only this executable or a pinned prior release may be restored.
			if d.Before != nil {
				exe, err := executable()
				if err != nil || (digest(exe) != hashOf(d.Before) && !previousManager(hashOf(d.Before))) || !sameMode(d.Before.Mode, 0700) {
					return log, fmt.Errorf("需要使用与原管理器一致的发布包恢复")
				}
			}
		default:
			if d.Before != nil && !valid[d.Path][hashOf(d.Before)] || d.After != "" && !valid[d.Path][d.After] {
				return log, fmt.Errorf("%s 恢复内容与发布清单不符", d.Path)
			}
		}
	}
	for _, dir := range log.Created {
		if !newParents[dir] {
			return log, fmt.Errorf("恢复目录与变更不符 %s", dir)
		}
	}
	if e := log.UserPath; e != nil {
		if !e.Proof.valid() || !validStoredMode(c.Version, "user-path") {
			return log, fmt.Errorf("未知的用户 PATH 记录")
		}
		// Require a matching index transition. A recovered suffix must
		// belong to the registered user, never a path from journal data.
		var prior *pathProof
		if !seen[statePath] {
			return log, fmt.Errorf("用户 PATH 缺少登记变更")
		}
		for _, s := range log.Steps {
			if s.Path == statePath && s.Before != nil {
				state, err := readState(c, s.Before.Data)
				if err != nil {
					return log, err
				}
				prior = state.UserPath
			}
		}
		if e.Remove && (prior == nil || *prior != e.Proof) || !e.Remove && prior != nil {
			return log, fmt.Errorf("用户 PATH 与原登记不符")
		}
	}
	return log, nil
}

// Capture only an actual update. A repeated update must not destroy the
// last usable checkpoint. Later independent edits invalidate that checkpoint.
func (p *Plan) checkpoint(prev *image) error {
	b := p.batch
	if len(b.steps) == 0 || b.command == "doctor" {
		return nil
	}
	if b.command == "update" || b.command == "optimize" {
		log := undoLog{Format: 1, Profiles: b.profiles, UserPath: b.pathEdit, Command: b.command, Steps: b.steps, Created: b.created}
		for _, e := range p.Entries {
			log.Targets = append(log.Targets, target{e.Tool, e.Pack})
		}
		// The shared provider/consumer closure applies only to pack files.
		// Never extend rule ownership or validation to the other client.
		for _, g := range p.Guidance {
			log.GuidanceTools = append(log.GuidanceTools, g.Tool)
		}
		raw := encode(log)
		p.Checkpoint = "save"
		return p.stage(previousPath, prev, &image{raw, 0600})
	}
	if prev != nil {
		p.Checkpoint = "discard"
		return p.stage(previousPath, prev, nil)
	}
	return nil
}

func (p *Plan) restore(log undoLog, source *image, recovering bool) error {
	b := p.batch
	b.recovering = recovering
	if err := p.restoreUserPath(log.UserPath, recovering); err != nil {
		return err
	}
	if recovering {
		b.pending = source
		b.token = log.Token
		p.Pending = log.Command
		if err := p.removeScratch(step{Path: pendingPath, After: hashOf(source)}, log.Token); err != nil {
			return err
		}
		for _, s := range log.Steps {
			if err := p.removeScratch(s, log.Token); err != nil {
				return err
			}
		}
	} else {
		p.Checkpoint = "restore"
	}
	for i := len(log.Steps) - 1; i >= 0; i-- {
		step := log.Steps[i]
		im, err := readImage(b.root, step.Path)
		if err != nil {
			return err
		}
		if recovering && sameImage(im, step.Before) {
			continue
		}
		if hashOf(im) != step.After || (im != nil && !sameMode(im.Mode, step.AfterMode)) {
			return fmt.Errorf("%s 在操作之后有变化，停止恢复", step.Path)
		}
		if im != nil {
			// A local checksum alone cannot confer ownership of either
			// the manager or a pre-existing file in the metadata directory.
			switch step.Path {
			case managerPath():
				if !p.knownManager(step.After) {
					return fmt.Errorf("%s 无法确认管理器来源", step.Path)
				}
			case statePath:
				if _, err := readState(p.catalog, im.Data); err != nil {
					return err
				}
			case previousPath:
				if _, err := loadLog(b.root, p.catalog, im.Data, false); err != nil {
					return err
				}
			}
		}
		if err := p.stage(step.Path, im, step.Before); err != nil {
			return err
		}
	}
	// Restoring an entry can claim a name that was free at upgrade time
	// but now belongs to a different command. Recheck after confirmation.
	for _, step := range b.steps {
		if step.next != nil && step.Before == nil && (step.Path == sessionBin().name ||
			step.Path == activation().name || commandEntryPath(step.Path)) {
			b.protectNames = true
		}
	}
	if b.protectNames && recovering {
		// An interrupted operation may have restored some of the entries
		// already. Accept only exact files that are still registered.
		if im, err := readImage(b.root, statePath); err == nil && im != nil {
			if current, err := readState(p.catalog, im.Data); err == nil {
				for _, name := range current.commandNames() {
					f := launcherFor(path.Dir(name), current.Version)
					if name == managerPathFor(current.Version) {
						f.data = nil
					}
					if _, err := verifyEntry(b.root, f, 0700, current.Manager); err == nil {
						b.ownedNames = append(b.ownedNames, name)
					}
				}
			}
		}
	}
	b.cleanup = log.Created
	if !recovering {
		return p.stage(previousPath, source, nil)
	}
	// commit removes the journal last, after verifying every restored file.
	p.Changes = append(p.Changes, Change{pendingPath, "remove"})
	p.Removed++
	return nil
}

// A killed process may have flushed the staged file but not yet renamed
// or unlinked it. Check the one name reserved for this target and operation.
// Never glob other hidden files, even under our own metadata directory.
func (p *Plan) removeScratch(s step, token string) error {
	name := scratch(s.Path, token)
	im, err := readImage(p.batch.root, name)
	if err != nil || im == nil {
		return err
	}
	ok := len(im.Data) == 0 || hashOf(im) == s.After || (s.Before != nil && bytes.HasPrefix(s.Before.Data, im.Data))
	if !ok && (s.Path == managerPath() || s.Path == oldManagerPath() || isNativeEntry(s.Path)) {
		exe, err := executable()
		ok = err == nil && digest(exe) == s.After && bytes.HasPrefix(exe, im.Data)
	}
	if !ok {
		return fmt.Errorf("%s 临时内容无法核实，保留现场", name)
	}
	return p.stage(name, im, nil)
}

func (p *Plan) knownManager(hash string) bool {
	if im, err := readImage(p.batch.root, statePath); err == nil && im != nil {
		if s, err := readState(p.catalog, im.Data); err == nil && s.Manager == hash {
			return true
		}
	}
	// A first installation can stop between placing the executable and
	// writing state.json. The same release still identifies its own bytes.
	exe, err := executable()
	return previousManager(hash) || (err == nil && digest(exe) == hash)
}

// Re-enter the same activation preflight as install. A rule restored from
// a snapshot may be shadowed, or its old plugin name may now belong to
// somebody else. Do not replay old directory ownership over such changes.
func (p *Plan) rollbackTarget(log *undoLog, current state) error {
	b := p.batch
	if !maps.Equal(current.Profiles, log.Profiles) {
		return fmt.Errorf("回滚快照的配置目录与当前登记不一致")
	}
	b.ownedNames = current.commandNames()
	wanted := current
	if log.Command == "optimize" {
		// The reverse transaction verifies the standalone layout after
		// restoring it. Do not reuse directories later created by the user.
		for i := range p.Entries {
			e := &p.Entries[i]
			if e.Tool != adapters.Cursor {
				continue
			}
			e.Source, e.Root = e.Tool, e.Tool.Root()
			for _, name := range e.Skills {
				dir := e.Root + "/" + name
				fi, err := inspect(b.root, dir)
				if err != nil {
					return err
				}
				if fi != nil {
					return fmt.Errorf("回滚目标 %s 已存在，保留现场", dir)
				}
			}
		}
	}
	var index *image
	for i := range log.Steps {
		d := &log.Steps[i]
		if d.Path != statePath {
			continue
		}
		index = d.Before
		if index == nil {
			return nil
		} // pre-manager installation
		s, err := readState(p.catalog, index.Data)
		if err != nil {
			return err
		}
		if !maps.Equal(s.Profiles, current.Profiles) {
			return fmt.Errorf("不能通过回滚切换配置目录")
		}
		wanted = s
	}
	for _, t := range log.GuidanceTools {
		method := wanted.Guidance[t]
		if method == "" || method == "blocked" {
			continue
		}
		files := b.profiles.guidance(b.root.Name(), wanted.guidanceVersion(t), method)
		owned := current.Guidance[t] == method
		if err := b.profiles.availableGuidance(b.root, t, method, owned, files); err != nil {
			return fmt.Errorf("无法还原 %s 协作约定（%w）", t, err)
		}
		if method == "agents-md" {
			if err := b.guard(b.profiles.override(), ""); err != nil {
				return err
			}
		}
		if method == "local-plugin" && !owned {
			b.dirs = append(b.dirs, pluginDir)
		}
	}
	// Include directories created by the inverse change in *its* pending
	// journal, so an interrupted rollback can itself be recovered.
	missing := map[string]bool{}
	for _, d := range log.Steps {
		if d.After != "" || d.Before == nil {
			continue
		}
		var inspectErr error
		parents(d.Path, func(dir string) {
			if inspectErr != nil {
				return
			}
			fi, err := inspect(b.root, dir)
			if err != nil {
				inspectErr = err
				return
			}
			if fi == nil {
				missing[dir] = true
			}
		})
		if inspectErr != nil {
			return inspectErr
		}
	}
	for dir := range missing {
		// Never re-create a user's personal command directory if they
		// removed it after disabling a launcher. Old releases did own some.
		for _, f := range wanted.commandNames() {
			if path.Dir(f) == dir && !strings.HasPrefix(dir, baseDir+"/") && !slices.Contains(wanted.Dirs, dir) {
				return fmt.Errorf("原个人命令目录 ~/%s 已移除，未重新创建", dir)
			}
		}
		b.created = append(b.created, dir)
	}
	slices.Sort(b.created)
	if index != nil {
		wanted.Dirs = slices.DeleteFunc(wanted.Dirs, func(dir string) bool {
			return !missing[dir] && !slices.Contains(current.Dirs, dir)
		})
		index.Data = encode(wanted)
	}
	return nil
}
