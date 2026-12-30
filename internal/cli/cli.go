// Package cli implements the user-scoped dev-workflows manager.
package cli

import (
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

const usage = `dev-workflows · 用户级研发工作流管理器

  dev-workflows list    [--pack 名称] [--json]
  dev-workflows install [--tool 工具] [--pack 名称] [--guidance 模式] [--manager-only]
  dev-workflows update  [--tool 工具] [--pack 名称] [--version 目标] [--guidance 模式]
  dev-workflows rollback
  dev-workflows recover
  dev-workflows uninstall [--tool 工具] [--pack 名称]
  dev-workflows doctor  [--scope user] [--tool 工具] [--pack 名称] [--json]
  dev-workflows guidance [--json]
  dev-workflows version [--json]

--tool  可重复。codex、claude-code、cursor。all 选择检测到的客户端。
        省略时安装选择 all，诊断优先检查已登记的客户端。
        显式指定一个或多个客户端时，可在客户端安装前准备其技能目录。
--pack  可重复。core、product、design、engineering、quality 或 all。
        安装默认仅 core，其他包自动带上 core。诊断默认核对 core 和已登记包。
--scope user  仅支持用户级。所有写入命令支持 --dry-run，只预览，不写入。
--guidance auto|required|off  新客户端默认 auto，已登记客户端默认保持原状。
--codex-hook  显式选择独立 SessionStart 钩子，需在 Codex 自行审阅信任。
--manager-only  只安装管理器。常规 install、update 自动包含管理器。
update  用当前发布包升级已登记范围，自动包含共享依赖。不会下载其他版本。
rollback  撤回最近一次有效升级。recover 用于处理被中断的操作。
uninstall  不指定范围时移除全部已登记内容，包括管理器。先用 --dry-run。
--json     输出结构化结果。退出码 0 成功、1 冲突或环境异常、2 用法错误。

  dev-workflows install --scope user --tool all --pack all --dry-run
  dev-workflows install --tool codex --pack engineering --pack quality
  dev-workflows doctor --tool codex
  ./dev-workflows update --version 0.1.3 --guidance auto --dry-run

仅支持本机用户级安装，不修改业务项目。`

type options struct {
	command                string
	tools, packs           []string
	dryRun, json           bool
	guidance, target       string
	codexHook, managerOnly bool
}

type result struct {
	Command   string              `json:"command"`
	Version   string              `json:"version"`
	Scope     string              `json:"scope,omitempty"`
	Home      string              `json:"home,omitempty"`
	DryRun    bool                `json:"dryRun,omitempty"`
	Applied   bool                `json:"applied,omitempty"`
	Clients   []adapters.Client   `json:"clients,omitempty"`
	Catalog   []skills.Skill      `json:"skills,omitempty"`
	Planned   map[string][]string `json:"planned,omitempty"`
	Plan      *install.Plan       `json:"plan,omitempty"`
	Error     string              `json:"error,omitempty"`
	Guidance  string              `json:"guidance,omitempty"`
	Installed []install.Version   `json:"installed,omitempty"`
}

func parse(args []string, c skills.Catalog) (options, error) {
	o := options{command: args[0]}
	set := flag.NewFlagSet(o.command, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	scope := "user"
	switch o.command {
	case "install", "doctor", "update", "uninstall", "rollback", "recover":
		set.StringVar(&scope, "scope", "user", "")
		if o.command != "doctor" {
			set.BoolVar(&o.dryRun, "dry-run", false, "")
		}
		if o.command == "rollback" || o.command == "recover" {
			break
		}
		set.Func("tool", "", func(v string) error {
			if v != "all" && !slices.Contains(adapters.Tools, adapters.Tool(v)) {
				return fmt.Errorf("未知工具 %q", v)
			}
			o.tools = append(o.tools, v)
			return nil
		})
		if o.command == "install" {
			set.BoolVar(&o.managerOnly, "manager-only", false, "")
		}
		if o.command == "update" {
			set.StringVar(&o.target, "version", c.Version, "")
		}
		if o.command == "install" || o.command == "update" {
			set.BoolVar(&o.codexHook, "codex-hook", false, "")
			set.Func("guidance", "", func(value string) error {
				if !slices.Contains([]string{"auto", "required", "off"}, value) {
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
	if slices.Contains([]string{"list", "install", "doctor", "update", "uninstall"}, o.command) {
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
	if set.NArg() != 0 {
		return o, fmt.Errorf("未识别的参数 %q", set.Arg(0))
	}
	if scope != "user" {
		return o, fmt.Errorf("当前只支持 --scope user，收到 %q", scope)
	}
	if len(o.tools) > 1 && slices.Contains(o.tools, "all") {
		return o, errors.New("--tool all 不能和指定工具混用")
	}
	if o.managerOnly && (len(o.tools) > 0 || len(o.packs) > 0 || o.guidance != "" || o.codexHook) {
		return o, errors.New("--manager-only 不能与工具、能力包或协作约定选项混用")
	}
	if o.codexHook && o.guidance == "off" {
		return o, errors.New("--codex-hook 与 --guidance off 不能同时使用")
	}
	if o.command == "update" && o.target != c.Version {
		return o, fmt.Errorf("此发布包仅提供 %s，请从目标版本的解压目录运行 update", c.Version)
	}
	if slices.Contains([]string{"list", "update", "uninstall"}, o.command) && slices.Contains(o.packs, "all") {
		// Update/removal of "all" never implies adding optional packs.
		o.packs = nil
	} else if slices.Contains(o.packs, "all") {
		o.packs = c.Packs()
	}
	if len(o.packs) == 0 && o.command == "install" && !o.managerOnly {
		o.packs = []string{"core"}
	}
	return o, nil
}

func Run(args []string, stdout, stderr io.Writer) int {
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
	} else if err = r.execute(o, c); err != nil {
		r.Error = err.Error()
		code = 1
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
			fmt.Fprintln(stderr, "运行 dev-workflows --help 查看用法。")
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
		if client.Detected || client.Registered || !auto {
			tools = append(tools, t)
		}
	}
	if (o.command == "doctor" && len(o.tools) == 0 && (len(registered) > 0 || install.HasState(root))) ||
		(auto && (o.command == "update" || o.command == "uninstall")) {
		tools = registered
	}
	if o.command == "recover" || o.command == "rollback" || o.managerOnly {
		tools = nil
		r.Clients = nil
	}
	for i, client := range r.Clients {
		r.Clients[i].Selected = slices.Contains(tools, client.Tool)
	}
	if len(tools) == 0 && o.command == "install" && !o.managerOnly {
		return errors.New("未检测到客户端。请用 --tool codex、--tool claude-code 或 --tool cursor 指定目标")
	}
	p := install.Prepare(root, c, install.Request{Command: o.command, Tools: tools, Packs: o.packs, Guidance: o.guidance, CodexHook: o.codexHook, ManagerOnly: o.managerOnly})
	r.Plan = &p
	if p.Conflicts != 0 {
		detail := "请核对列出的路径与来源，保留手工内容"
		if o.command == "install" {
			detail += "。旧版用户请先用目标发布包运行 update --dry-run"
		}
		if len(p.Problems) > 0 {
			detail = strings.Join(p.Problems, "。")
		}
		return fmt.Errorf("发现 %d 处冲突，未写入。%s", p.Conflicts, detail)
	}
	if o.command == "doctor" {
		if len(tools) == 0 && (p.Manager == nil || p.Manager.Status != "installed") {
			return errors.New("没有检测到客户端或已登记的管理器")
		}
		if p.Count != 0 {
			var repairs []string
			for _, e := range p.Entries {
				if e.Repair != "" {
					repairs = append(repairs, "--pack", e.Pack)
				}
			}
			if len(repairs) > 0 {
				return fmt.Errorf("登记不完整，先运行 dev-workflows install --tool cursor %s --dry-run 核对补登记范围", strings.Join(repairs, " "))
			}
			return errors.New("有未安装的能力包，请用相同参数运行 install --dry-run 预览")
		}
		return nil
	}
	if o.dryRun {
		return nil
	}
	if err := p.Apply(root); err != nil {
		return fmt.Errorf("%s 未完成（%w）", o.command, err)
	}
	r.Applied = true
	for i := range p.Entries {
		switch p.Entries[i].State {
		case "missing":
			p.Entries[i].State = "installed"
		case "update":
			p.Entries[i].State = "updated"
		case "remove":
			p.Entries[i].State = "removed"
		}
	}
	for i := range p.Guidance {
		p.Guidance[i].Status = applied(p.Guidance[i].Status)
	}
	if p.Manager != nil {
		p.Manager.Status = applied(p.Manager.Status)
	}
	return nil
}

func applied(status string) string {
	switch status {
	case "create":
		return "installed"
	case "remove":
		return "removed"
	}
	return status
}
