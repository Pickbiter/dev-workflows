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
			fmt.Fprintf(w, "    %s 指向自定义位置，只管理标准用户目录，加载需手动核对。\n", cl.CustomProfile)
		}
	}
	fmt.Fprintln(w, "未勾选的客户端不会安装。t all 手动全选，t auto 恢复自动选择。")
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
		}
		if p.Manager != nil {
			printManager(w, *p.Manager, true)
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
	fmt.Fprintln(w, "\nt 1,3 选客户端 · p 4,5 选能力包 · g off 跳过协作约定 · c 管理命令 · d 明细")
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
		case "g":
			if len(values) != 1 || !slices.Contains([]string{"auto", "off", "required"}, values[0]) {
				fmt.Fprintln(w, "g auto 安全新增，g required 要求全部可用，g off 停用本工具约定")
				continue
			}
			o.guidance = values[0]
			if o.guidance == "off" {
				o.codexHook = false
			}
			return revise
		case "c":
			modes := []string{"auto", "off", "bash", "zsh"}
			if runtime.GOOS == "windows" {
				modes = []string{"auto", "off", "powershell", "pwsh"}
			}
			if len(values) != 1 || !slices.Contains(modes, values[0]) {
				fmt.Fprintln(w, "c auto 仅使用现有安全命令目录。c off 停用附加入口，保留管理器。")
				fmt.Fprintf(w, "可选 c %s 或 c %s，仅在对应启动文件不存在时创建，新窗口生效。不会改写已有配置或 PATH。\n", modes[2], modes[3])
				fmt.Fprintln(w, "已有启动文件请保留原配置，使用上方完整路径。输入 d 可查看文件清单。")
				continue
			}
			o.commandMode = values[0]
			return revise
		default:
			fmt.Fprintln(w, "可输入 t 1,2、p all、g auto、c、d 或 q。")
		}
	}
}
