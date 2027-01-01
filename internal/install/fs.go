package install

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// All paths inside a plan use forward slashes relative to the open home.
// Reject directory symlinks even when their targets stay inside that root.
func inspect(home *os.Root, name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return nil, fmt.Errorf("非法相对路径 %q", name)
	}
	p := ""
	var info fs.FileInfo
	var err error
	for _, part := range strings.Split(name, "/") {
		p = path.Join(p, part)
		info, err = home.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s 是符号链接，请核实其来源", p)
		}
		if p != name && !info.IsDir() {
			return nil, fmt.Errorf("%s 应为目录", p)
		}
	}
	return info, nil
}

func matches(home *os.Root, name string, want []byte) error {
	fi, err := inspect(home, name)
	if err != nil {
		return err
	}
	if fi == nil {
		return fmt.Errorf("%s 缺失", name)
	}
	if !fi.Mode().IsRegular() || fi.Size() != int64(len(want)) {
		return fmt.Errorf("%s 类型或内容有变化", name)
	}
	f, err := home.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	got, err := io.ReadAll(io.LimitReader(f, int64(len(want)+1)))
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s 内容有变化", name)
	}
	return nil
}

type file struct {
	name string
	data []byte
}

type image struct {
	Data []byte      `json:"data"`
	Mode fs.FileMode `json:"mode"`
}

// Never open a pipe, device or link as managed content. Bound the read even
// if a file grows between inspection and opening.
func readImage(home *os.Root, name string) (*image, error) {
	fi, err := inspect(home, name)
	if err != nil || fi == nil {
		return nil, err
	}
	limit := int64(1 << 20)
	switch {
	case name == managerPath() || name == oldManagerPath() || isNativeEntry(name):
		limit = 64 << 20
	case name == previousPath || name == pendingPath:
		limit = 128 << 20
	default:
		// Only generated scratch names are used here, never a directory scan.
		if strings.HasPrefix(path.Base(name), ".dev-workflows-") && strings.HasSuffix(name, ".tmp") {
			limit = 128 << 20
		}
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, fmt.Errorf("%s 类型或大小异常", name)
	}
	f, err := home.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	got, err := f.Stat()
	if err != nil || !os.SameFile(fi, got) {
		return nil, fmt.Errorf("%s 读取时被替换", name)
	}
	data, err := io.ReadAll(io.LimitReader(f, fi.Size()+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != fi.Size() {
		return nil, fmt.Errorf("%s 读取时已变化", name)
	}
	return &image{data, fi.Mode().Perm()}, nil
}

type created struct {
	name string
	info fs.FileInfo
	data []byte
}

// Track exclusively created directories and scratch files. Undo never
// removes a tree or a concurrently replaced or modified file.
type transaction struct {
	root    *os.Root
	journal []created
}

func (tx *transaction) mkdir(dir string, exclusive bool) error {
	if dir == "." {
		return nil
	}
	fi, err := inspect(tx.root, dir)
	if err != nil {
		return err
	}
	if fi != nil {
		if exclusive || !fi.IsDir() {
			return fmt.Errorf("%s 已存在，停止写入", dir)
		}
		return nil
	}
	if err := tx.mkdir(path.Dir(dir), false); err != nil {
		return err
	}
	if err := tx.root.Mkdir(dir, 0700); err != nil {
		return err
	}
	fi, err = tx.root.Lstat(dir)
	if err != nil {
		return err
	}
	tx.journal = append(tx.journal, created{name: dir, info: fi})
	return nil
}

func (tx *transaction) write(item file) error {
	if err := tx.mkdir(path.Dir(item.name), false); err != nil {
		return err
	}
	out, err := tx.root.OpenFile(item.name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	fi, err := out.Stat()
	if err != nil {
		out.Close()
		return err
	}
	n, werr := out.Write(item.data)
	tx.journal = append(tx.journal, created{item.name, fi, item.data[:n]})
	return errors.Join(werr, out.Close())
}

func (tx *transaction) undo() error {
	var errs []error
	for i := len(tx.journal) - 1; i >= 0; i-- {
		e := tx.journal[i]
		info, err := inspect(tx.root, e.name)
		if err == nil && info == nil {
			continue
		}
		if err == nil && !os.SameFile(e.info, info) {
			err = fmt.Errorf("%s 已被替换", e.name)
		}
		if err == nil && !info.IsDir() {
			err = matches(tx.root, e.name, e.data)
		}
		if err == nil {
			err = tx.root.Remove(e.name)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("回滚保留 %s，需检查（%w）", e.name, err))
		}
	}
	return errors.Join(errs...)
}
