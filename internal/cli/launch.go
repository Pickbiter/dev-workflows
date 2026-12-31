package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"dev-workflows/internal/install"
	"dev-workflows/skills"
)

// A process with its own PATH cannot see unrelated terminal state.
// Start only the program explicitly supplied after --, without a shell.
func runChild(args []string, c skills.Catalog, in io.Reader, out, stderr io.Writer) int {
	if len(args) < 2 || args[0] != "--" || args[1] == "" {
		fmt.Fprintln(stderr, "用法 · dev-workflows exec -- 程序 [参数...]")
		return 2
	}
	command, err := childCommand(args[1:], c)
	if err == nil {
		command.Stdin, command.Stdout, command.Stderr = in, out, stderr
		err = command.Run()
	}
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return exit.ExitCode()
	}
	fmt.Fprintln(stderr, "无法启动或完成任务 ·", err)
	return 1
}

func childCommand(args []string, c skills.Catalog) (*exec.Cmd, error) {
	dir, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		return nil, fmt.Errorf("无法核对用户目录")
	}
	home, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	defer home.Close()
	plan := install.Prepare(home, c, install.Request{Command: "doctor", ManagerOnly: true})
	entry, appendDir, err := plan.ChildEntry(home)
	if err != nil {
		return nil, err
	}
	program := args[0]
	if program == "dev-workflows" || runtime.GOOS == "windows" && strings.EqualFold(program, "dev-workflows.exe") {
		program = entry
	}
	cmd := exec.Command(program, args[1:]...)
	if appendDir {
		path := os.Getenv("PATH")
		if path != "" {
			path += string(os.PathListSeparator)
		}
		cmd.Env = append(os.Environ(), "PATH="+path+filepath.Dir(entry))
	}
	return cmd, nil
}
