// Package cli implements the user-scoped dev-workflows manager.
package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"dev-workflows/docs"
	"dev-workflows/internal/adapters"
	"dev-workflows/internal/install"
	"dev-workflows/skills"
)

// Only bundled, sourced launchers request this handshake. A regular
// success code (including preview, help, cancel) must not source a file.
const SessionReady = 10

const usage = `dev-workflows · 用户级研发工作流管理器

在解压目录使用 ./dev-workflows，PowerShell 使用 .\dev-workflows.exe。
用 source ./setup.zsh、source ./setup.bash 或 PowerShell 的 . .\setup.ps1
安装，可在当前终端启用下列短命令。已有同名入口时请使用完整路径。

  dev-workflows setup   [--tool 工具] [--pack 名称] [--yes | --dry-run]
  dev-workflows list    [--pack 名称] [--json]
  dev-workflows install [--tool 工具] [--pack 名称] [--guidance 模式] [--manager-only]
  dev-workflows update  [--tool 工具] [--pack 名称] [--version 目标] [--guidance 模式]
  dev-workflows optimize [--pack 名称] [--dry-run]
  dev-workflows rollback
  dev-workflows recover
  dev-workflows uninstall [--tool 工具] [--pack 名称]
  dev-workflows doctor  [--scope user] [--tool 工具] [--pack 名称] [--check-command] [--json]
  dev-workflows exec -- 程序 [参数...]  仅为本次子进程补充命令目录，保留参数和退出码
  dev-workflows guidance [--json]
  dev-workflows version [--json]

--tool  可重复。codex、claude-code、cursor。all 自动选择找到程序的客户端，配置目录仅作提示。
        省略时安装选择 all，诊断优先检查已登记的客户端。
        显式指定一个或多个客户端时，可在客户端安装前准备其技能目录。
--pack  可重复。core、product、design、engineering、quality 或 all。
        setup 推荐全部技能，install 默认仅 core。选装自动带上 core。
        诊断默认核对 core 和已登记包。
setup   显示范围，确认后安装并复核。--yes 跳过交互，--dry-run 只预览。
--profile-mode standard|custom  仅 setup/install 可显式选择标准或当前自定义配置。
        自定义位置须是主目录内已有的个人目录。已登记的客户端不自动迁移。
--command-mode 适用于 setup/install/update。recommended 推荐入口，temporary 仅临时，
        auto 复用安全命令目录，off 停用附加入口。具体入口可用逗号组合或重复指定。
        zsh、zsh-login、bash、bash-login、pwsh、powershell 只新建缺失的启动文件。可选已有
        个人目录 local-bin、tools-bin、scripts-bin、commands。Linux 可选 environment，
        Windows 可选 user-path（须明确确认）。不改已有启动文件或系统 PATH。
--ide-launcher vscode|cursor|all|off  仅在私有目录创建或移除可选的编辑器启动脚本。
--environment terminal|script|ide-terminal|ide  标明本次 doctor --check-command 所在环境。
--check-command 仅 doctor。验证当前进程查找结果，实际启动已核实的命令检查版本。
        建议在新终端、脚本和 IDE 的独立进程任务中分别执行。
optimize  仅整理当前版本的 Cursor 独立副本，支持回滚。
--scope user  仅支持用户级。所有写入命令支持 --dry-run，只预览，不写入。
--guidance auto|keep|required|off  新客户端默认 auto，已登记客户端默认保持原状。
        keep 保留现状、不新增。off 停用并移除未被修改的托管约定。
--yes   交互终端写入前确认。--yes 跳过确认，不能与 --dry-run 同用。
        非交互管道及 --json 沿用脚本行为。setup 需确认或显式指定 --yes。
--codex-hook  显式选择独立 SessionStart 钩子，需在 Codex 自行审阅信任。
--manager-only  只安装管理器。常规 install、update 自动包含管理器。
update  用当前发布包升级已登记范围，自动包含共享依赖。不会下载其他版本。
rollback  撤回最近一次有效升级或整理。recover 用于处理被中断的操作。
uninstall  不指定范围时移除全部已登记内容，包括管理器。先用 --dry-run。
--json     输出结构化结果。退出码 0 成功、1 冲突或环境异常、2 用法错误。

  ./dev-workflows install --scope user --tool all --pack all --dry-run
  ./dev-workflows install --tool codex --pack engineering --pack quality
  ./dev-workflows doctor --tool codex
  ./dev-workflows update --version 0.1.8 --guidance auto --dry-run

仅支持本机用户级安装，不修改业务项目。`

type options struct {
	ideLauncher, environment string
	shellConflict            bool
	profileMode              string
	command                  string
	tools, packs             []string
	dryRun, json             bool
	guidance, target         string
	codexHook, managerOnly   bool
	commandMode              string
	yes                      bool
	shellSetup               bool
	checkCommand             bool
	shellPath                string
	confirm                  func(result) error
}

type result struct {
	Access       *commandAccess `json:"commandAccess,omitempty"`
	Status       string         `json:"status,omitempty"`
	Verification []verification `json:"verification,omitempty"`
	cancelled    bool
	interactive  bool
	Command      string              `json:"command"`
	Version      string              `json:"version"`
	Scope        string              `json:"scope,omitempty"`
	Home         string              `json:"home,omitempty"`
	DryRun       bool                `json:"dryRun,omitempty"`
	Applied      bool                `json:"applied,omitempty"`
	Clients      []adapters.Client   `json:"clients,omitempty"`
	Catalog      []skills.Skill      `json:"skills,omitempty"`
	Planned      map[string][]string `json:"planned,omitempty"`
	Plan         *install.Plan       `json:"plan,omitempty"`
	Error        string              `json:"error,omitempty"`
	Guidance     string              `json:"guidance,omitempty"`
	Installed    []install.Version   `json:"installed,omitempty"`
}

func parse(args []string, c skills.Catalog) (options, error) {
	o := options{command: args[0]}
	set := flag.NewFlagSet(o.command, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	scope := "user"
	switch o.command {
	case "setup", "install", "doctor", "update", "uninstall", "rollback", "recover", "optimize":
		set.StringVar(&scope, "scope", "user", "")
		if o.command == "doctor" {
			set.BoolVar(&o.checkCommand, "check-command", false, "")
			set.StringVar(&o.shellPath, "shell-path", "", "")
			set.Func("environment", "", func(v string) error {
				if o.environment != "" || !slices.Contains([]string{"terminal", "script", "ide", "ide-terminal"}, v) {
					return errors.New("请选择一个运行环境，terminal、script、ide-terminal 或 ide")
				}
				o.environment = v
				return nil
			})
		} else {
			set.BoolVar(&o.dryRun, "dry-run", false, "")
			set.BoolVar(&o.yes, "yes", false, "")
		}
		if o.command == "rollback" || o.command == "recover" || o.command == "optimize" {
			break
		}
		set.Func("tool", "", func(v string) error {
			if v != "all" && !slices.Contains(adapters.Tools, adapters.Tool(v)) {
				return fmt.Errorf("未知工具 %q", v)
			}
			o.tools = append(o.tools, v)
			return nil
		})
		if o.command == "setup" {
			set.BoolVar(&o.shellSetup, "shell-setup", false, "")
			set.BoolVar(&o.shellConflict, "shell-conflict", false, "")
		}
		if o.command == "install" {
			set.BoolVar(&o.managerOnly, "manager-only", false, "")
		}
		if o.command == "update" {
			set.StringVar(&o.target, "version", c.Version, "")
		}
		if o.command == "setup" || o.command == "install" {
			set.Func("profile-mode", "", func(v string) error {
				if v != "standard" && v != "custom" {
					return fmt.Errorf("未知配置目录模式 %q", v)
				}
				o.profileMode = v
				return nil
			})
		}
		if o.command == "install" || o.command == "update" || o.command == "setup" {
			set.Func("ide-launcher", "", func(v string) error {
				if !install.ValidIDELauncher(v) || o.ideLauncher != "" {
					return fmt.Errorf("请单独选择 vscode、cursor、all 或 off")
				}
				o.ideLauncher = v
				return nil
			})
			set.Func("command-mode", "", func(v string) error {
				if v == "" {
					return errors.New("缺少命令入口")
				}
				if o.commandMode != "" {
					v = o.commandMode + "," + v
				}
				if !install.ValidCommandMode(v) {
					if !slices.Contains([]string{"zsh", "zsh-login", "bash", "bash-login", "pwsh", "powershell", "user-path", "environment"}, v) {
						return fmt.Errorf("未知命令入口或选项不能组合 %q", v)
					}
				}
				o.commandMode = v
				return nil
			})
			set.BoolVar(&o.codexHook, "codex-hook", false, "")
			set.Func("guidance", "", func(value string) error {
				if !slices.Contains([]string{"auto", "keep", "required", "off"}, value) {
					return fmt.Errorf("未知的协作约定模式 %q", value)
				}
				o.guidance = value
				return nil
			})
		}
	case "list", "version", "guidance":
	default:
		return o, fmt.Errorf("未知命令 %q", o.command)
	}
	if slices.Contains([]string{"list", "setup", "optimize", "install", "doctor", "update", "uninstall"}, o.command) {
		set.Func("pack", "", func(v string) error {
			if v != "all" && !slices.Contains(c.Packs(), v) {
				return fmt.Errorf("无可安装能力包 %q", v)
			}
			o.packs = append(o.packs, v)
			return nil
		})
	}
	set.BoolVar(&o.json, "json", false, "")
	if err := set.Parse(args[1:]); err != nil {
		return o, err
	}
	if o.environment != "" && !o.checkCommand {
		return o, errors.New("--environment 仅用于 --check-command，请选择 terminal、script、ide-terminal 或 ide")
	}
	if o.shellConflict && !o.shellSetup {
		return o, errors.New("仅限安装脚本传递当前终端的同名命令状态")
	}
	if o.shellPath != "" && !o.checkCommand {
		return o, errors.New("--shell-path 仅用于 --check-command")
	}
	if o.yes && o.dryRun {
		return o, errors.New("--yes 不能与 --dry-run 同时使用")
	}
	if set.NArg() != 0 {
		return o, fmt.Errorf("未识别的参数 %q", set.Arg(0))
	}
	if scope != "user" {
		return o, fmt.Errorf("当前只支持 --scope user，收到 %q", scope)
	}
	if len(o.tools) > 1 && slices.Contains(o.tools, "all") {
		return o, errors.New("--tool all 不能和指定工具混用")
	}
	if o.managerOnly && (len(o.tools) > 0 || len(o.packs) > 0 || o.guidance != "" || o.codexHook || o.profileMode != "") {
		return o, errors.New("--manager-only 不能与工具、能力包或协作约定选项混用")
	}
	if o.codexHook && (o.guidance == "off" || o.guidance == "keep") {
		return o, errors.New("--codex-hook 与 --guidance off/keep 不能同时使用")
	}
	if o.command == "update" && o.target != c.Version {
		return o, fmt.Errorf("此发布包仅提供 %s，请在目标版本的解压目录运行 %s", c.Version, install.BundleCommand("update --dry-run"))
	}
	if slices.Contains([]string{"list", "optimize", "update", "uninstall"}, o.command) && slices.Contains(o.packs, "all") {
		// Update/removal of "all" never implies adding optional packs.
		o.packs = nil
	} else if slices.Contains(o.packs, "all") {
		o.packs = c.Packs()
	}
	if len(o.packs) == 0 && o.command == "install" && !o.managerOnly {
		o.packs = []string{"core"}
	}
	if o.command == "setup" {
		if o.json && !o.dryRun && !o.yes {
			return o, errors.New("setup --json 需同时指定 --dry-run 或 --yes")
		}
		if len(o.packs) == 0 {
			o.packs = c.Packs()
		}
	}
	return o, nil
}

func Run(args []string, stdout, stderr io.Writer) int {
	return RunWithInput(args, os.Stdin, stdout, stderr)
}

func RunWithInput(args []string, input io.Reader, stdout, stderr io.Writer) int {
	return RunConsole(args, input, stdout, stderr, false)
}

// RunConsole prompts only for a real terminal. Existing automation invoking
// the noninteractive CLI (including --json) never waits for an answer.
func RunConsole(args []string, input io.Reader, stdout, stderr io.Writer, interactive bool) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if args[0] == "--version" {
		args[0] = "version"
	}
	c, err := skills.Load()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if args[0] == "exec" && !(len(args) == 2 && (args[1] == "--help" || args[1] == "-h")) {
		return runChild(args[1:], c, input, stdout, stderr)
	}
	if args[0] == "exec" {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	o, err := parse(args, c)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	r := result{Command: o.command, Version: c.Version}
	code := 0
	if err != nil {
		r.Error = err.Error()
		code = 2
		o.json = slices.Contains(args, "--json")
	} else {
		if o.command == "setup" {
			err = r.setup(o, c, input, stdout)
			if r.cancelled {
				return 0
			}
		} else {
			if interactive && !o.dryRun && !o.yes && !o.json && o.command != "doctor" {
				o.confirm = func(view result) error {
					if len(view.Plan.Changes) == 0 && view.Plan.UserPath == "" {
						return nil
					}
					view.DryRun = true
					view.print(stdout)
					fmt.Fprintf(stdout, "即将执行 %s。单独输入 y 确认，其他输入取消 > ", o.command)
					line := bufio.NewScanner(input)
					if !line.Scan() || !strings.EqualFold(strings.TrimSpace(line.Text()), "y") {
						return cancel
					}
					fmt.Fprintln(stdout)
					return nil
				}
			}
			err = r.execute(o, c)
			if err == cancel {
				fmt.Fprintln(stdout, "已取消，未写入任何文件。")
				return 0
			}
		}
		if err != nil {
			r.Error = err.Error()
			code = 1
		}
	}
	if o.json {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		if code != 2 {
			r.print(stdout)
		}
		if r.Error != "" {
			fmt.Fprintln(stderr, "错误 · "+r.Error)
		}
		if code == 2 {
			fmt.Fprintln(stderr, "请在解压目录运行 "+install.BundleCommand("--help")+" 查看用法。")
		}
	}
	if o.shellSetup && code == 0 && !o.json && r.Applied && r.Plan != nil {
		if m := r.Plan.Manager; m != nil && m.Activation != "" && !m.Shadowed {
			return SessionReady
		}
	}
	return code
}

func (r *result) execute(o options, c skills.Catalog) error {
	switch o.command {
	case "version":
		r.Installed = install.Versions(c)
		return nil
	case "guidance":
		r.Guidance = docs.Guidance
		return nil
	case "list":
		for _, s := range c.Skills {
			if len(o.packs) == 0 || slices.Contains(o.packs, s.Pack) {
				r.Catalog = append(r.Catalog, s)
			}
		}
		r.Planned = make(map[string][]string)
		for pack, planned := range c.Planned {
			if len(o.packs) == 0 || slices.Contains(o.packs, pack) {
				r.Planned[pack] = planned
			}
		}
		return nil
	}
	r.DryRun = o.dryRun
	r.Scope = "user"
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home = filepath.Clean(home)
	if !filepath.IsAbs(home) || filepath.Dir(home) == home {
		return fmt.Errorf("无效的用户主目录 %q", home)
	}
	r.Home = home
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	var tools []adapters.Tool
	var registered []adapters.Tool
	auto := len(o.tools) == 0 || slices.Contains(o.tools, "all")
	for _, t := range adapters.Tools {
		if !auto && !slices.Contains(o.tools, string(t)) {
			continue
		}
		client := adapters.Detect(home, t)
		// A recorded installation is diagnosable after the IDE was removed.
		if install.HasRegistration(root, t, c.Packs()) {
			client.Registered = true
			if !auto || (o.command != "update" && o.command != "uninstall") || len(o.packs) == 0 || install.HasRegistration(root, t, o.packs) {
				registered = append(registered, t)
			}
		}
		r.Clients = append(r.Clients, client)
		if !auto || client.Confidence == "strong" || (o.command == "doctor" && client.Registered) {
			tools = append(tools, t)
		}
	}
	if (o.command == "doctor" && len(o.tools) == 0 && (len(registered) > 0 || install.HasState(root))) ||
		(auto && (o.command == "update" || o.command == "uninstall")) {
		tools = registered
	}
	if o.command == "recover" || o.command == "rollback" || o.command == "optimize" || o.managerOnly {
		tools = nil
		r.Clients = nil
	}
	for i, client := range r.Clients {
		r.Clients[i].Selected = slices.Contains(tools, client.Tool)
	}
	if len(tools) == 0 && o.command == "install" && !o.managerOnly {
		return errors.New("未检测到客户端程序，配置目录不会自动勾选。向导输入 t 1,2,3，或用 --tool codex、--tool claude-code 或 --tool cursor 指定目标")
	}
	if r.Command == "setup" && o.profileMode == "" {
		for _, client := range r.Clients {
			if client.Selected && !client.Registered && client.CustomProfile != "" {
				return fmt.Errorf("%s 有自定义目录。先选 l custom 或 l standard，命令行请用 --profile-mode custom 或 standard", client.CustomProfile)
			}
		}
	}
	p := install.Prepare(root, c, install.Request{
		Command: o.command, Tools: tools, Packs: o.packs, Guidance: o.guidance,
		ShellConflict: o.shellConflict, IDELauncher: o.ideLauncher,
		CodexHook: o.codexHook, ManagerOnly: o.managerOnly, CommandMode: o.commandMode, RecommendFresh: r.Command == "setup" && r.interactive, ProfileMode: o.profileMode,
	})
	for i, client := range r.Clients {
		r.Clients[i].Root = p.Profiles.SkillRoot(client.Tool)
	}
	r.Plan = &p
	if o.command == "doctor" {
		r.Status = diagnose(p, c)
		r.Access = inspectAccess(p)
		r.Access.Environment = o.environment
	}
	if p.Conflicts != 0 {
		detail := "请核对列出的路径与来源，保留手工内容"
		if o.command == "install" {
			detail += "。旧版用户请先在新版解压目录运行 " + install.BundleCommand("update --dry-run")
		}
		if len(p.Problems) > 0 {
			detail = strings.Join(p.Problems, "。")
		}
		return fmt.Errorf("发现 %d 处冲突，未写入。%s", p.Conflicts, detail)
	}
	if o.command == "doctor" {
		if r.Status == "not-installed" {
			return fmt.Errorf("未安装。请在解压目录运行 %s", install.BundleCommand("setup"))
		}
		if p.Count != 0 {
			var repairs []string
			for _, e := range p.Entries {
				if e.Repair != "" {
					repairs = append(repairs, "--pack", e.Pack)
				}
			}
			if len(repairs) > 0 {
				args := "install --tool cursor " + strings.Join(repairs, " ") + " --dry-run"
				return fmt.Errorf("登记不完整，先运行 %s 核对补登记范围", p.Manager.Command(args))
			}
			return fmt.Errorf("有未安装的能力包，请在解压目录运行 %s 并附上相同的工具和能力包参数", install.BundleCommand("install --dry-run"))
		}
		r.Verification = verificationFor(p, c, nil)
		if o.checkCommand {
			return r.checkCommand(root, o.shellPath)
		}
		return nil
	}
	if o.dryRun {
		return nil
	}
	if p.UserPath != "" && o.confirm == nil && !o.yes {
		return errors.New("本次需变更 Windows 用户 PATH，请先预览，再在交互终端确认或显式指定 --yes")
	}
	if o.confirm != nil {
		if err := o.confirm(*r); err != nil {
			return err
		}
	}
	if err := p.Apply(root); err != nil {
		if p.Manager != nil && p.Manager.EntryState == "disable-planned" {
			p.Manager.EntryState = "disable-failed"
		}
		return fmt.Errorf("%s 未完成（%w）", o.command, err)
	}
	r.Applied = true
	for i := range p.Entries {
		switch p.Entries[i].State {
		case "missing":
			p.Entries[i].State = "installed"
		case "update":
			p.Entries[i].State = "updated"
		case "share":
			p.Entries[i].State = "shared"
		case "remove":
			p.Entries[i].State = "removed"
		}
	}
	for i := range p.Guidance {
		p.Guidance[i].Status = applied(p.Guidance[i].Status)
	}
	if p.Manager != nil {
		p.Manager.Status = applied(p.Manager.Status)
		if p.Manager.EntryState == "disable-planned" {
			p.Manager.EntryState = "disabled"
		}
		p.Manager.EntryAction = applied(p.Manager.EntryAction)
		for i := range p.Manager.Entries {
			p.Manager.Entries[i].Action = applied(p.Manager.Entries[i].Action)
		}
	}
	if o.command == "install" {
		// Never re-detect or silently narrow the choice to registered clients.
		// Re-read exactly the intended client/pack pairs from disk.
		checked := install.Prepare(root, c, install.Request{Command: "doctor", Tools: tools, Packs: o.packs, ManagerOnly: o.managerOnly})
		r.Verification = verificationFor(checked, c, p.Entries)
		if err := checkInstall(checked, c, tools, o.packs); err != nil {
			return fmt.Errorf("已执行安装，复核未通过（%w），请在解压目录运行 %s 核对所选范围", err, install.BundleCommand("doctor"))
		}
		if p.Manager != nil {
			p.Manager.OnPath = checked.Manager.OnPath
			p.Manager.Shadowed = checked.Manager.Shadowed || o.shellConflict
			if !o.shellConflict {
				p.Manager.Conflict = checked.Manager.Conflict
			}
			p.Manager.Activation = checked.Manager.Activation
			p.Manager.Resolved = checked.Manager.Resolved
		}
		p.Optimizations = checked.Optimizations
		r.Access = inspectAccess(checked)
		r.Access.ActivationPending = o.shellSetup && !o.json && p.Manager != nil && p.Manager.Activation != "" && !p.Manager.Shadowed
		if o.shellConflict {
			r.Access.Lookup = "conflict"
			r.Access.Path = ""
		}
	}
	return nil
}

func applied(status string) string {
	switch status {
	case "create":
		return "installed"
	case "remove":
		return "removed"
	case "update":
		return "updated"
	}
	return status
}

// Diagnose only inspected content. Merely finding a client profile is
// neither a previous installation nor evidence of an upgrade path.
func diagnose(p install.Plan, c skills.Catalog) string {
	switch {
	case p.Pending != "":
		return "interrupted"
	case p.Incomplete:
		return "incomplete"
	case p.Conflicts > 0:
		return "conflict"
	case len(p.Registered) == 0 && (p.Manager == nil || p.Manager.Status == "absent"):
		return "not-installed"
	case p.Count != 0:
		return "incomplete"
	case p.Manager == nil || p.Manager.Status == "absent" || p.Manager.Version != c.Version:
		return "outdated"
	}
	for _, e := range p.Entries {
		if e.ReceiptVersion != "" && e.ReceiptVersion != c.Version {
			return "outdated"
		}
	}
	return "installed"
}
