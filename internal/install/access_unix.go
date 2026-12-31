//go:build !windows

package install

import (
	"io/fs"
	"os"
	"syscall"
)

func ownedDirectory(home *os.Root, name string) bool {
	fi, err := inspect(home, name)
	return err == nil && fi != nil && privateDir(fi)
}

func privateDir(info fs.FileInfo) bool {
	owner, ok := info.Sys().(*syscall.Stat_t)
	return ok && owner.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0022 == 0 && info.Mode().Perm()&0300 == 0300
}
