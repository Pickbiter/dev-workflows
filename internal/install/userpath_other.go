//go:build !windows

package install

import "errors"

func readUserPath(string) (userValue, error) {
	return userValue{}, errors.New("当前平台不支持 Windows 用户 PATH")
}
func applyUserPath(string, pathEdit) error {
	return errors.New("当前平台不支持 Windows 用户 PATH")
}
