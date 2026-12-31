package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"dev-workflows/internal/install"
)

// A child process can't inspect a parent shell's aliases, another shell's
// startup files at runtime, or an unrelated desktop process's environment.
type commandAccess struct {
	Lookup      string `json:"lookup"`
	Path        string `json:"path,omitempty"`
	Child       string `json:"childProcess"`
	NewTerminal string `json:"newTerminal"`
	IDE         string `json:"ide"`
}

func inspectAccess(p install.Plan) *commandAccess {
	a := &commandAccess{Lookup: "missing", Child: "not-run", NewTerminal: "unverified", IDE: "unverified"}
	if m := p.Manager; m != nil {
		switch {
		case p.Conflicts > 0:
			a.Lookup = "unverified"
		case m.Shadowed:
			a.Lookup = "conflict"
		case m.Status == "installed" && m.OnPath && m.Resolved != "":
			a.Lookup = "available"
			a.Path = m.Resolved
		}
	}
	return a
}

// Probe only after the regular doctor has verified the state, files, modes
// and release. Never execute a stranger's program to find out who owns it.
func (r *result) checkCommand(home *os.Root, shellPath string) error {
	a := r.Access
	if a.Lookup == "missing" && r.Status == "installed" {
		return fmt.Errorf("安装文件已通过检查，但当前进程的 PATH 未找到命令。可继续使用完整路径，或在目标环境启用命令后重试，无需重装")
	}
	if a.Lookup != "available" || r.Status != "installed" {
		return fmt.Errorf("当前进程无法通过 PATH 找到已核对的本版命令。请按上方提示启用，在目标终端或 IDE 内重试")
	}
	a.Child = "failed"
	cmdPath, err := install.LookCommand()
	if err != nil || !filepath.IsAbs(cmdPath) || !install.SameCommandPath(cmdPath, filepath.Join(home.Name(), a.Path)) {
		return fmt.Errorf("实际命令路径无法与登记一致，未启动子进程")
	}
	if shellPath != "" && (!filepath.IsAbs(shellPath) || !install.SameCommandPath(shellPath, cmdPath)) {
		a.Child = "not-run"
		return fmt.Errorf("当前终端解析的入口与 PATH 不一致，未运行该命令")
	}
	if err := r.Plan.CheckExecutable(home, a.Path); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, cmdPath, "version", "--json")
	raw, err := child.Output()
	if err != nil {
		return fmt.Errorf("启动已登记命令失败（%w）", err)
	}
	var reply struct{ Command, Version string }
	if json.Unmarshal(raw, &reply) != nil || reply.Command != "version" || reply.Version != r.Version {
		return fmt.Errorf("子进程未返回已安装版本 %s", r.Version)
	}
	a.Child = "passed"
	return nil
}

func (a commandAccess) print(w io.Writer) {
	label := map[string]string{"available": "已找到", "missing": "未找到", "conflict": "已有其他同名命令", "unverified": "未核实"}[a.Lookup]
	if a.Path != "" {
		label += " · ~/" + a.Path
	}
	fmt.Fprintln(w, "  当前进程 PATH · "+label)
	fmt.Fprintln(w, "  独立子进程 · "+map[string]string{"not-run": "未执行", "passed": "通过", "failed": "失败"}[a.Child])
	fmt.Fprintln(w, "  其他终端和 IDE 的环境未验证。请在目标环境运行 dev-workflows doctor --check-command。")
}
