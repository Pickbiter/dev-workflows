package install

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func privateDir(info fs.FileInfo) bool { return info.Mode().Perm()&0200 != 0 }

// The read-only attribute doesn't prove ownership. Resolve the actual
// owner before relying on any existing per-user command directory.
func ownedDirectory(home *os.Root, name string) bool {
	full, err := syscall.UTF16PtrFromString(filepath.Join(home.Name(), name))
	if err != nil {
		return false
	}
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return false
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return false
	}
	var owner *syscall.SID
	var sd syscall.Handle
	rc, _, _ := advapi.NewProc("GetNamedSecurityInfoW").Call(uintptr(unsafe.Pointer(full)), 1, 1, uintptr(unsafe.Pointer(&owner)), 0, 0, 0, uintptr(unsafe.Pointer(&sd)))
	if rc != 0 || sd == 0 {
		return false
	}
	defer syscall.LocalFree(sd)
	if owner == nil {
		return false
	}
	match, _, _ := advapi.NewProc("EqualSid").Call(uintptr(unsafe.Pointer(owner)), uintptr(unsafe.Pointer(user.User.Sid)))
	return match != 0
}
