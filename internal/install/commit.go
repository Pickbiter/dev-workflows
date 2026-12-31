package install

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
)

// replace stages a complete file in the destination directory. Link gives
// creation O_EXCL semantics; never truncate a destination, including a hard
// link to another user's file. Recheck every path immediately before use.
func replace(root *os.Root, name string, before, after *image) error {
	return replaceStaged(root, name, before, after, rand.Text())
}

func scratch(name, token string) string {
	return path.Join(path.Dir(name), ".dev-workflows-"+token+"-"+digest([]byte(name))[:12]+".tmp")
}

func replaceStaged(root *os.Root, name string, before, after *image, token string) error {
	var tmp string
	if after != nil {
		tmp = scratch(name, token)
		f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer root.Remove(tmp)
		n, err := f.Write(after.Data)
		if err == nil && n != len(after.Data) {
			err = io.ErrShortWrite
		}
		if err == nil {
			err = f.Chmod(after.Mode.Perm())
		}
		if err == nil {
			err = f.Sync()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	got, err := readImage(root, name)
	if err != nil {
		return err
	}
	if !sameImage(got, before) {
		return fmt.Errorf("%s 已被其他操作改变，保留现场", name)
	}
	if after == nil {
		return root.Remove(name)
	}
	if before == nil {
		return root.Link(tmp, name)
	}
	return root.Rename(tmp, name)
}

func (p Plan) commit(home *os.Root) error {
	b := p.batch
	if b.root != home {
		return errors.New("计划与用户目录不一致")
	}
	if len(b.steps) == 0 && !b.recovering {
		return p.verify()
	}
	unlock, err := lock(home)
	if err != nil {
		return err
	}
	defer unlock()
	if !b.recovering {
		if err := b.checkTargets(true); err != nil {
			return err
		}
	} else {
		// A late personal login file must survive interrupted removal too.
		for _, step := range b.steps {
			if step.Path == ".bash_profile" && step.Before == nil && step.next != nil {
				if err := checkLogin(home); err != nil {
					return err
				}
			}
		}
	}
	if err := b.profiles.verify(home); err != nil {
		return err
	}
	pending, err := readImage(home, pendingPath)
	if err != nil {
		return err
	}
	if !sameImage(pending, b.pending) {
		return fmt.Errorf("存在未完成或已变化的操作，请在解压目录运行 %s 核对 %s", BundleCommand("doctor"), pendingPath)
	}
	for _, s := range b.steps {
		actual, err := readImage(home, s.Path)
		if err != nil {
			return err
		}
		if !sameImage(actual, s.Before) {
			return fmt.Errorf("%s 自预检后有变化", s.Path)
		}
	}
	tx := transaction{root: home}
	if !b.recovering {
		if err := tx.mkdir(baseDir, slices.Contains(b.created, baseDir)); err != nil {
			return errors.Join(err, tx.undo())
		}
		b.token = rand.Text()
		pending = &image{b.encodePending(), 0600}
		if err := replaceStaged(home, pendingPath, nil, pending, b.token); err != nil {
			return errors.Join(err, tx.undo())
		}
	}
	var done []step
	abort := func(cause error) error {
		if b.recovering {
			return fmt.Errorf("恢复暂停，保留日志（%w）", cause)
		}
		var restore error
		for i := len(done) - 1; i >= 0; i-- {
			s := done[i]
			restore = errors.Join(restore, replaceStaged(home, s.Path, s.next, s.Before, b.token))
		}
		if restore == nil {
			restore = replace(home, pendingPath, pending, nil)
		}
		if restore != nil {
			return errors.Join(cause, fmt.Errorf("请在原解压目录先运行 %s 核对恢复范围（%w）", BundleCommand("recover --dry-run"), restore))
		}
		return errors.Join(cause, tx.undo())
	}
	for _, dir := range b.created {
		if dir == baseDir {
			continue
		}
		if err := tx.mkdir(dir, true); err != nil {
			return abort(err)
		}
	}
	for _, dir := range b.dirs {
		if slices.Contains(b.created, dir) {
			continue
		}
		if err := tx.mkdir(dir, true); err != nil {
			return abort(err)
		}
	}
	for _, s := range b.steps {
		if s.next != nil {
			if err := tx.mkdir(path.Dir(s.Path), false); err != nil {
				return abort(err)
			}
		}
		if err := replaceStaged(home, s.Path, s.Before, s.next, b.token); err != nil {
			return abort(err)
		}
		done = append(done, s)
	}
	for _, s := range done {
		got, err := readImage(home, s.Path)
		if err != nil {
			return abort(err)
		}
		if !sameImage(got, s.next) {
			return abort(fmt.Errorf("%s 写入后校验失败", s.Path))
		}
	}
	if err := p.verify(); err != nil {
		return abort(err)
	}
	if err := b.replayUserPath(b.pathEdit); err != nil {
		return abort(err)
	}
	if err := replace(home, pendingPath, pending, nil); err != nil {
		if b.pathEdit != nil && !b.recovering {
			undo := b.pathEdit.inverse()
			if reverse := b.replayUserPath(&undo); reverse != nil {
				return errors.Join(err, reverse, fmt.Errorf("保留恢复记录，请核对用户 PATH"))
			}
		}
		return abort(err)
	}
	// Only rmdir known directories, deepest first. An unrelated file left
	// inside a skill or a plugin keeps its directory intact.
	slices.Sort(b.cleanup)
	for i := len(b.cleanup) - 1; i >= 0; i-- {
		dir := b.cleanup[i]
		if fi, err := inspect(home, dir); err == nil && fi != nil && fi.IsDir() {
			_ = home.Remove(dir)
		}
	}
	return nil
}
