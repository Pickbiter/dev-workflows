package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"dev-workflows/internal/cli"
	"dev-workflows/internal/install"
)

func main() {
	if target, err := install.NativeTarget(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	} else if target != "" {
		command := exec.Command(target, os.Args[1:]...)
		command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := command.Run(); err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				os.Exit(exit.ExitCode())
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	info, err := os.Stdin.Stat()
	null, _ := os.Stat(os.DevNull)
	interactive := err == nil && info.Mode()&os.ModeCharDevice != 0 && (null == nil || !os.SameFile(info, null))
	os.Exit(run(runtime.GOOS, interactive, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(platform string, interactive bool, args []string, input io.Reader, stdout, stderr io.Writer) int {
	// A console opened by double-clicking the executable would disappear
	// immediately on exit. Keep the normal CLI behavior for pipes and flags.
	if platform != "windows" || len(args) > 0 || !interactive {
		return cli.RunConsole(args, input, stdout, stderr, interactive)
	}
	in := bufio.NewReader(input)
	code := cli.RunWithInput([]string{"setup", "--shell-setup"}, in, stdout, stderr)
	if code == cli.SessionReady {
		fmt.Fprint(stdout, "输入 y 在此窗口打开临时 PowerShell 并启用 dev-workflows，回车关闭。")
		reply, _ := in.ReadString('\n')
		if runtime.GOOS == "windows" && strings.EqualFold(strings.TrimSpace(reply), "y") {
			ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
			if !filepath.IsAbs(ps) {
				return 1
			}
			shell := exec.Command(ps, "-NoProfile", "-NoExit", "-Command", `. "$HOME\.dev-workflows\shell\activate.ps1"`)
			shell.Stdin, shell.Stdout, shell.Stderr = input, stdout, stderr
			if err := shell.Run(); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		}
		return 0
	}
	fmt.Fprint(stdout, "按回车关闭窗口。")
	_, _ = in.ReadString('\n')
	return code
}
