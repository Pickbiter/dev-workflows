package install

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// An open named mutex handle gives us a process-lifetime exclusion token.
// The exclusive creation check does not require a thread-affine wait.
func lock(home *os.Root) (func(), error) {
	name, err := syscall.UTF16PtrFromString("Local\\dev-workflows-" + digest([]byte(strings.ToLower(home.Name()))))
	if err != nil {
		return nil, err
	}
	create := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	h, _, e := create.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, e
	}
	closeHandle := func() { syscall.CloseHandle(syscall.Handle(h)) }
	if e == syscall.ERROR_ALREADY_EXISTS {
		closeHandle()
		return nil, fmt.Errorf("其他安装正在进行")
	}
	return closeHandle, nil
}
