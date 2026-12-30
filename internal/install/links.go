package install

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Resolve links for discovery only. Resolve each component before consuming
// ".." so a link such as team/../reports uses the real parent of team.
// All filesystem operations stay relative to the open home directory.
func linkedDirectory(home *os.Root, link string) (string, error) {
	const sep = string(filepath.Separator)
	parts := strings.Split(filepath.FromSlash(link), sep)
	dir, hops := ".", 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if dir == "." {
				return "", nil
			}
			dir = filepath.Dir(dir)
			continue
		}
		if !filepath.IsLocal(part) {
			return "", nil
		}
		next := filepath.Join(dir, part)
		info, err := home.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			if !info.IsDir() {
				return "", nil
			}
			dir = next
			continue
		}
		hops++
		if hops > 40 {
			return "", nil
		}
		target, err := home.Readlink(next)
		if err != nil {
			return "", err
		}
		target = filepath.FromSlash(target)
		if filepath.IsAbs(target) {
			// Do not clean the target before expanding intermediate links.
			base := filepath.Clean(home.Name())
			if target == base {
				target = "."
			} else {
				var local bool
				target, local = strings.CutPrefix(target, base+sep)
				if !local {
					return "", nil
				}
			}
			dir = "."
		}
		parts = append(strings.Split(target, sep), parts...)
	}
	if dir == "." {
		return "", nil
	}
	return filepath.ToSlash(dir), nil
}
