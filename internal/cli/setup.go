package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"dev-workflows/internal/adapters"
	"dev-workflows/internal/install"
	"dev-workflows/skills"
)

var revise = errors.New("recalculate preview")
var cancel = errors.New("cancel preview")

// Keep the original plan and its open home handle until confirmation. A
// changed selection gets a new read-only preflight, never an implicit apply.
func (r *result) setup(o options, c skills.Catalog, in io.Reader, w io.Writer) error {
	o.command = "install"
	if o.dryRun || o.yes {
		return r.execute(o, c)
	}
	lines := bufio.NewScanner(in)
	for {
		*r = result{Command: "setup", Version: c.Version, interactive: true}
		asked := false
		o.confirm = func(before result) error {
			asked = true
			return askSetup(lines, w, before, c, &o, nil)
		}
		err := r.execute(o, c)
		if !asked && err != nil && r.Home != "" && (r.Plan == nil || r.Plan.Conflicts != 0) {
			err = askSetup(lines, w, *r, c, &o, err)
		}
		switch err {
		case revise:
			continue
		case cancel:
			fmt.Fprintln(w, "已取消，未写入任何文件。")
			r.cancelled = true
			return nil
		default:
			return err
		}
	}
}

func pick(values, allowed []string) ([]string, error) {
	if len(values) == 1 && values[0] == "all" {
		return slices.Clone(allowed), nil
	}
	if len(values) == 0 {
		return nil, errors.New("请输入序号或名称，可用空格或逗号分隔")
	}
	var picked []string
	for _, v := range values {
		n, err := strconv.Atoi(v)
		if err == nil && n >= 1 && n <= len(allowed) {
			v = allowed[n-1]
		}
		if !slices.Contains(allowed, v) {
			return nil, fmt.Errorf("无法识别 %q，请重新选择", v)
		}
		if !slices.Contains(picked, v) {
			picked = append(picked, v)
		}
	}
	return picked, nil
}

func checked(b bool) string {
	if b {
		return "[x]"
	}
	return "[ ]"
}

func setupScope(w io.Writer, r result, c skills.Catalog, o *options) {
	fmt.Fprintf(w, "\ndev-workflows %s · 安装预览\n仅当前用户 %s\n\n", c.Version, r.Home)
	for i, t := range adapters.Tools {
		var cl adapters.Client
		for _, item := range r.Clients {
			if item.Tool == t {
				cl = item
				break
			}
		}
		if cl.Tool == "" {
			cl = adapters.Detect(r.Home, t)
		}
		fmt.Fprintf(w, "%s %d  %-12s %s\n", checked(cl.Selected), i+1, t, clientHint(cl))
		if cl.CustomProfile != "" {
			profileHint(w, cl, r.Plan)
			if cl.Selected {
				fmt.Fprintln(w, "    l custom 使用自定义目录 · l standard 使用标准位置")
			}
		}
	}
	fmt.Fprintln(w, "仅自动勾选找到程序的客户端。t 1,2 选择指定客户端，t all 手动全选，t auto 恢复自动选择。")
	if o.guidance != "" {
		fmt.Fprintf(w, "协作约定 · %s · %s\n", o.guidance, map[string]string{"keep": "保留现状，不新增、不删除", "off": "停用并移除未改动的托管约定", "auto": "安全新增", "required": "要求全部可用"}[o.guidance])
	}
	fmt.Fprintln(w, "\n能力包")
	n := 0
	for i, pack := range c.Packs() {
		selected := pack == "core" || slices.Contains(o.packs, pack)
		items := c.InPack(pack)
		var names []string
		for _, item := range items {
			names = append(names, item.Title)
		}
		if selected {
			n += len(items)
		}
		fmt.Fprintf(w, "%s %d  %-12s %d 项 · %s\n", checked(selected), i+1, pack, len(items), strings.Join(names, "、"))
	}
	fmt.Fprintf(w, "每个所选客户端 %d 项技能。core 随其他能力包一起安装。\n", n)
	if p := r.Plan; p != nil {
		fmt.Fprintf(w, "\n新增 %d、替换 %d、移除 %d 个文件。输入 d 查看全部路径。\n", p.Count, p.Updated, p.Removed)
		for _, g := range p.Guidance {
			fmt.Fprintf(w, "  %s 协作约定 · %s %s\n", g.Tool, statusLabel(g.Status), g.Reason)
			if g.Status == "remove" {
				fmt.Fprintf(w, "    将停用并移除 %d 个托管文件\n", len(g.Paths))
				for _, name := range g.Paths {
					fmt.Fprintf(w, "    - ~/%s\n", name)
				}
			}
		}
		if p.Manager != nil {
			fmt.Fprintln(w, "\n命令可用范围 · c 1 推荐安装 · c 2 仅临时启用 · c 3 仅管理器和技能")
			if p.Manager.Shadowed && p.Manager.Mode == "off" && p.Manager.EntryState != "compat" {
				fmt.Fprintln(w, "  当前选择 · 保留同名入口，仅安装私有管理器和技能。")
			} else if o.commandMode == "" {
				if p.Manager.Status == "create" {
					fmt.Fprintln(w, "  当前选择 · 推荐安装，确认后仅新增下列安全入口，保留已有启动文件。")
				} else {
					fmt.Fprintln(w, "  当前选择 · 沿用已有入口。输入 c 1 预览补充方案。")
				}
			} else {
				fmt.Fprintln(w, "  当前选择 · "+o.commandMode)
			}
			printManager(w, *p.Manager, true, false)
			showCommands(w, *p.Manager, o.shellSetup)
			printPathAction(w, p.UserPath, true)
		}
		if p.Checkpoint == "discard" {
			fmt.Fprintln(w, "此次变更会清除上次回滚快照。")
		}
	}
}

func askSetup(lines *bufio.Scanner, w io.Writer, r result, c skills.Catalog, o *options, problem error) error {
	setupScope(w, r, c, o)
	if problem != nil {
		fmt.Fprintln(w, "暂不能安装 ·", problem)
		if r.Plan != nil {
			for _, e := range r.Plan.Entries {
				if e.Problem != "" {
					fmt.Fprintln(w, e.Problem)
				}
			}
		}
	}
	fmt.Fprintln(w, "i vscode、i cursor、i all 或 i off · 可选的独立 IDE 启动脚本，仅写入 ~/.dev-workflows/launchers。")
	fmt.Fprintln(w, "\nt 1,3 选客户端 · p 4,5 选能力包 · c 管理命令 · i IDE 启动脚本 · d 明细\ng keep 保留约定且不新增 · g off 停用并移除托管约定 · g 查看更多选项")
	for {
		if problem == nil {
			fmt.Fprint(w, "输入 y 安装并复核，回车或 q 取消，也可调整选择 > ")
		} else {
			fmt.Fprint(w, "调整选择或输入 q 取消 > ")
		}
		if !lines.Scan() {
			if err := lines.Err(); err != nil {
				return err
			}
			return cancel
		}
		parts := strings.Fields(strings.NewReplacer(",", " ", "，", " ").Replace(strings.ToLower(strings.TrimSpace(lines.Text()))))
		if len(parts) == 0 {
			return cancel
		}
		values := parts[1:]
		switch parts[0] {
		case "q", "quit", "n", "no", "退出", "取消":
			return cancel
		case "y", "yes", "确认", "安装":
			if len(values) == 0 && problem == nil {
				fmt.Fprintln(w)
				return nil
			}
			fmt.Fprintln(w, "请先解决提示的问题，再单独输入 y。")
		case "d", "details":
			r.DryRun = true
			if problem != nil {
				r.Error = problem.Error()
			}
			r.print(w)
		case "t", "tools", "p", "packs":
			tools := parts[0] == "t" || parts[0] == "tools"
			allowed := c.Packs()
			if tools {
				allowed = nil
				for _, t := range adapters.Tools {
					allowed = append(allowed, string(t))
				}
				if len(values) == 1 && values[0] == "auto" {
					o.tools = nil
					return revise
				}
			}
			if len(values) == 0 {
				fmt.Fprintln(w, "输入序号或名称，如 1,3。all 表示全部。")
				fmt.Fprint(w, "> ")
				if !lines.Scan() {
					return cancel
				}
				values = strings.Fields(strings.NewReplacer(",", " ", "，", " ").Replace(strings.ToLower(lines.Text())))
			}
			list, err := pick(values, allowed)
			if err != nil {
				fmt.Fprintln(w, err)
				continue
			}
			if tools {
				o.tools = list
			} else {
				o.packs = list
			}
			return revise
		case "l":
			if len(values) != 1 || (values[0] != "custom" && values[0] != "standard") {
				fmt.Fprintln(w, "l custom 采用所选客户端的自定义配置，l standard 保留标准目录")
				continue
			}
			o.profileMode = values[0]
			return revise
		case "g":
			if len(values) != 1 || !slices.Contains([]string{"auto", "keep", "off", "required"}, values[0]) {
				fmt.Fprintln(w, "g auto 安全新增，g keep 保留现状且不新增，g required 要求全部可用，g off 停用并移除未改动的托管约定")
				continue
			}
			o.guidance = values[0]
			if o.guidance == "off" || o.guidance == "keep" {
				o.codexHook = false
			}
			return revise
		case "i":
			if len(values) != 1 || !install.ValidIDELauncher(values[0]) {
				fmt.Fprintln(w, "选择 i vscode、i cursor、i all 或 i off。需完全退出编辑器后再启动。")
				continue
			}
			o.ideLauncher = values[0]
			return revise
		case "c":
			mode := strings.Join(values, ",")
			if mapped := map[string]string{"1": "recommended", "2": "temporary", "3": "off"}[mode]; mapped != "" {
				mode = mapped
			}
			if !install.ValidCommandMode(mode) {
				commandOptions(w)
				continue
			}
			o.commandMode = mode
			return revise
		default:
			fmt.Fprintln(w, "可输入 t 1,2、p all、g auto、l custom、c、d 或 q。")
		}
	}
}
func commandOptions(w io.Writer) {
	fmt.Fprintln(w, "c 1 推荐安装 · c 2 仅临时 · c 3 或 c off 仅保留管理器和技能。c auto 重设为安全的已有命令目录。")
	switch runtime.GOOS {
	case "windows":
		fmt.Fprintln(w, "c pwsh 或 c powershell 仅创建缺失的 Profile。c user-path 仅确认后追加 Windows 用户 PATH。")
	default:
		fmt.Fprintln(w, "c zsh,bash 可一次新增多个入口。c bash 在没有其他登录文件时同时创建 .bash_profile。可单选 c zsh-login 或 c bash-login。")
		if runtime.GOOS == "linux" {
			fmt.Fprintln(w, "c environment 可同时创建 environment.d 配置，适用于 systemd 用户服务。")
		}
	}
	fmt.Fprintln(w, "具体入口会与已登记入口共存。c 2、c off 和 c auto 会重设附加入口。输入 d 查看明细，y 确认。不会改写已有个人启动文件。")
}

func showCommands(w io.Writer, m install.Manager, sourced bool) {
	if m.Shadowed || m.Mode == "off" {
		return
	}
	for _, item := range m.Candidates {
		fmt.Fprintf(w, "  可选 c %s · 已有个人命令目录 ~/%s（须显式选择）\n", item.Mode, item.Dir)
	}
	if m.OnPath || slices.ContainsFunc(m.Entries, func(e install.CommandEntry) bool {
		return e.Action == "create" && (strings.HasSuffix(e.Path, "/dev-workflows") || strings.HasSuffix(e.Path, "/dev-workflows.exe"))
	}) {
		fmt.Fprintln(w, "  个人目录中的转发入口可供继承该 PATH 的脚本和 IDE 使用。另开终端后请运行 dev-workflows doctor --check-command。")
	} else if sourced {
		fmt.Fprintln(w, "  当前终端 · 启用时在本进程 PATH 末尾追加 ~/.dev-workflows/bin，脚本等子进程可继承。保留同名入口。")
	} else {
		fmt.Fprintln(w, "  独立程序无法修改父终端。完成后按提示加载启用脚本，临时启用当前终端与子进程。")
	}
	if !m.OnPath && !slices.ContainsFunc(m.Entries, func(e install.CommandEntry) bool {
		return e.Action != "remove" && e.Mode != "ide-vscode" && e.Mode != "ide-cursor"
	}) {
		fmt.Fprintln(w, "  新窗口 · 未新增持久入口。已有配置可能在登录时改变 PATH，请在新窗口验证。独立脚本可由管理器 exec -- 启动。")
	}
	fmt.Fprintln(w, "  独立启动的 IDE · 未验证。请在目标环境运行 dev-workflows doctor --check-command。")
}

func printPathAction(w io.Writer, action string, preview bool) {
	if action == "" {
		return
	}
	verb := "追加"
	if action == "remove" {
		verb = "移除"
	}
	state := "已"
	if preview {
		state = "确认后将"
	}
	fmt.Fprintf(w, "  %s在 Windows 用户 PATH 中%s ~/.dev-workflows/bin。保留原顺序和系统 PATH，新启动的应用需重新获取环境。\n", state, verb)
}
