package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime"

	"dev-workflows/internal/cli"
)

func main() {
	info, err := os.Stdin.Stat()
	interactive := err == nil && info.Mode()&os.ModeCharDevice != 0
	os.Exit(run(runtime.GOOS, interactive, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(platform string, interactive bool, args []string, input io.Reader, stdout, stderr io.Writer) int {
	// A console opened by double-clicking the executable would disappear
	// immediately on exit. Keep the normal CLI behavior for pipes and flags.
	if platform != "windows" || len(args) > 0 || !interactive {
		return cli.RunWithInput(args, input, stdout, stderr)
	}
	in := bufio.NewReader(input)
	code := cli.RunWithInput([]string{"setup"}, in, stdout, stderr)
	fmt.Fprint(stdout, "按回车关闭窗口。")
	_, _ = in.ReadString('\n')
	return code
}
