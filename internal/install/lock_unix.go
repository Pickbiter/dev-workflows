//go:build !windows

package install

import (
	"fmt"
	"os"
	"syscall"
)

// Lock the open directory, not a file the installer might remove. Closing
// the descriptor (including on process exit) always releases the lock.
func lock(home *os.Root) (func(), error) {
	f, err := home.Open(".")
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("无法独占用户目录，其他安装可能正在进行（%w）", err)
	}
	return func() { f.Close() }, nil
}
