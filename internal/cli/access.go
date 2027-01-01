package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dev-workflows/internal/install"
)

// A child process can't inspect a parent shell's aliases, another shell's
// startup files at runtime, or an unrelated desktop process's environment.
type commandAccess struct {
	PrivateOnly       bool     `json:"privateOnly,omitempty"`
	ActivationPending bool     `json:"activationPending,omitempty"`
	Environment       string   `json:"environment,omitempty"`
	Startup           []string `json:"startup,omitempty"`
	Script            string   `json:"script"`
	IDETerminal       string   `json:"ideTerminal"`
	Launchers         []string `json:"ideLaunchers,omitempty"`
	Lookup            string   `json:"lookup"`
	Path              string   `json:"path,omitempty"`
	Child             string   `json:"childProcess"`
	NewTerminal       string   `json:"newTerminal"`
	IDE               string   `json:"ide"`
}

func inspectAccess(p install.Plan) *commandAccess {
	a := &commandAccess{Lookup: "missing", Child: "not-run", NewTerminal: "unverified", IDE: "unverified", Script: "unverified", IDETerminal: "unverified"}
	if m := p.Manager; m != nil {
		if p.Conflicts == 0 && m.Status == "installed" {
			a.PrivateOnly = m.Mode == "off" && m.EntryState != "compat" && m.Resolved == ""
			for _, entry := range m.Entries {
				switch entry.Mode {
				case "zsh", "zsh-login", "bash", "bash-login", "pwsh", "powershell", "user-path", "environment":
					a.Startup = append(a.Startup, entry.Mode)
				case "ide-vscode", "ide-cursor":
					a.Launchers = append(a.Launchers, entry.Path)
				}
			}
		}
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
func (r *result) checkCommand(home *os.Root, shellPath string) (err error) {
	a := r.Access
	// A label identifies where the caller ran the probe, not a simulated
	// environment. Never infer success in any other terminal or application.
	defer func() {
		var scope *string
		switch a.Environment {
		case "terminal":
			scope = &a.NewTerminal
		case "script":
			scope = &a.Script
		case "ide-terminal":
			scope = &a.IDETerminal
		case "ide":
			scope = &a.IDE
		}
		if scope != nil {
			*scope = "failed"
			if err == nil && a.Child == "passed" {
				*scope = "passed"
			}
		}
	}()
	if a.Lookup == "conflict" {
		return fmt.Errorf("已保留同名入口，未执行该程序。请使用私有管理器完整路径运行 doctor 检查安装")
	}
	if a.PrivateOnly {
		return fmt.Errorf("未启用短命令。请用完整路径运行 doctor，或先预览 update --command-mode recommended --dry-run")
	}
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
	fmt.Fprintln(w, "命令可用性")
	if a.ActivationPending {
		fmt.Fprintln(w, "  当前终端 · 启用时会核对命令及子进程，请看安装脚本末尾的结果。")
	} else {
		fmt.Fprintln(w, "  当前进程 PATH · "+label)
		fmt.Fprintln(w, "  独立子进程 · "+map[string]string{"not-run": "未执行", "passed": "通过", "failed": "失败"}[a.Child])
	}
	if len(a.Startup) > 0 {
		fmt.Fprintln(w, "  已登记的启动方式 · "+strings.Join(a.Startup, "、")+"（独立窗口需另测）")
	}
	for _, name := range a.Launchers {
		fmt.Fprintf(w, "  已登记 IDE 启动脚本 · ~/%s（完全退出编辑器后使用）\n", name)
	}
	labelFor := func(state string) string {
		if state == "passed" {
			return "本次通过"
		}
		if state == "failed" {
			return "本次未通过"
		}
		return "待验证"
	}
	fmt.Fprintf(w, "  新终端 %s · 独立脚本 %s · IDE 集成终端 %s · IDE 进程任务 %s\n", labelFor(a.NewTerminal), labelFor(a.Script), labelFor(a.IDETerminal), labelFor(a.IDE))
	if a.PrivateOnly {
		fmt.Fprintln(w, "  当前仅提供私有管理器完整路径，使用技能无需启用短命令。")
		return
	}
	if a.Lookup != "conflict" && a.Lookup != "unverified" {
		fmt.Fprintln(w, "  各环境使用各自的 PATH。请在目标环境运行 dev-workflows doctor --check-command。")
		if a.Environment != "" {
			fmt.Fprintln(w, "  仅核对本次运行环境（"+a.Environment+"），未启动其他终端或编辑器。")
		}
		if a.Lookup == "missing" && !a.ActivationPending && (len(a.Startup) > 0 || len(a.Launchers) > 0) {
			fmt.Fprintln(w, "  入口已登记。仅保留系统 PATH 的任务请使用管理器完整路径，或由管理器 exec -- 启动。")
		}
	}
}
