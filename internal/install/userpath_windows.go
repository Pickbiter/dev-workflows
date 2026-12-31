package install

import (
	"fmt"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
)

var advapi = syscall.NewLazyDLL("advapi32.dll")
var pathName, _ = syscall.UTF16PtrFromString("Path")
var environmentKey, _ = syscall.UTF16PtrFromString("Environment")

// Never point a disposable HOME/USERPROFILE at the signed-in user's registry.
func environmentHandle(home string, access uint32) (syscall.Handle, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return 0, err
	}
	defer token.Close()
	actual, err := token.GetUserProfileDirectory()
	if err != nil || !SameCommandPath(actual, home) {
		return 0, fmt.Errorf("当前用户与主目录不一致，未触碰注册表")
	}
	var key syscall.Handle
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, environmentKey, 0, access, &key)
	return key, err
}

func queryPath(key syscall.Handle) (userValue, error) {
	var kind uint32
	buf := make([]uint16, 32768)
	n := uint32(len(buf) * 2)
	err := syscall.RegQueryValueEx(key, pathName, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &n)
	if err == syscall.ERROR_FILE_NOT_FOUND {
		return userValue{}, nil
	}
	if err != nil {
		return userValue{}, err
	}
	if kind != syscall.REG_SZ && kind != syscall.REG_EXPAND_SZ || n < 2 || n%2 != 0 {
		return userValue{}, fmt.Errorf("用户 PATH 类型或编码异常，保留原值")
	}
	raw := syscall.UTF16ToString(buf[:n/2])
	check, err := syscall.UTF16FromString(raw)
	if err != nil || !slices.Equal(buf[:n/2], check) {
		return userValue{}, fmt.Errorf("无法无损读取用户 PATH")
	}
	return userValue{kind, raw}, nil
}

func readUserPath(home string) (userValue, error) {
	key, err := environmentHandle(home, syscall.KEY_QUERY_VALUE)
	if err != nil {
		return userValue{}, err
	}
	defer syscall.RegCloseKey(key)
	return queryPath(key)
}

func applyUserPath(home string, edit pathEdit) error {
	key, err := environmentHandle(home, syscall.KEY_QUERY_VALUE|syscall.KEY_SET_VALUE)
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(key)
	from, err := queryPath(key)
	if err != nil {
		return err
	}
	to, err := edit.transform(from, pathDir(home))
	if err != nil {
		return err
	}
	var code uintptr
	if to.kind == 0 {
		code, _, _ = advapi.NewProc("RegDeleteValueW").Call(uintptr(key), uintptr(unsafe.Pointer(pathName)))
	} else {
		raw, err := syscall.UTF16FromString(to.raw)
		if err != nil {
			return err
		}
		code, _, _ = advapi.NewProc("RegSetValueExW").Call(uintptr(key), uintptr(unsafe.Pointer(pathName)), 0, uintptr(to.kind), uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)*2))
		runtime.KeepAlive(raw)
	}
	if code != 0 {
		return syscall.Errno(code)
	}
	// Notify the interactive shell. Already-running apps may still need to exit.
	syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(environmentKey)), 2, 500, 0)
	return nil
}
