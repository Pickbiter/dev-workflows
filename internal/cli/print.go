package cli

import (
	"fmt"
	"io"
	"strings"

	"dev-workflows/internal/adapters"
	"dev-workflows/internal/install"
)

func (r result) print(w io.Writer) {
	if r.Command == "guidance" {
		fmt.Fprint(w, r.Guidance)
		return
	}
	fmt.Fprintf(w, "dev-workflows %s\n", r.Version)
	if r.Command == "version" {
		for _, v := range r.Installed {
			fmt.Fprintf(w, "已登记 · %s / %s · %s\n", v.Tool, v.Pack, v.Version)
		}
		return
	}
	if r.Command == "list" {
		fmt.Fprintln(w, "能力包       技能标识                     操作模式   默认上下文     名称")
		for _, s := range r.Catalog {
			fmt.Fprintf(w, "%-12s %-28s %-10s %-14s %s\n", s.Pack, s.Name, s.Mode, s.Context, s.Title)
		}
		n := 0
		for _, names := range r.Planned {
			n += len(names)
		}
		fmt.Fprintf(w, "本次列出 %d 个可用技能。另有 %d 项计划，未开放。\n", len(r.Catalog), n)
		fmt.Fprintln(w, "核对已安装版本与文件状态时，把本次命令中的 list 换成 doctor。")
		fmt.Fprintln(w, "  若已启用短命令，可在任意目录运行 dev-workflows doctor")
		fmt.Fprintln(w, "  直接使用解压包，在解压目录运行 "+install.BundleCommand("doctor"))
		return
	}
	fmt.Fprintf(w, "用户级 · %s\n", r.Home)
	for _, client := range r.Clients {
		hint := clientHint(client)
		if !client.Selected {
			fmt.Fprintf(w, "%-12s 未纳入本次范围 · %s\n", client.Tool, hint)
			continue
		}
		fmt.Fprintf(w, "%-12s %s\n", client.Tool, hint)
		if client.CustomProfile != "" {
			profileHint(w, client, r.Plan)
		}
	}
	if r.Plan == nil {
		return
	}
	for _, e := range r.Plan.Entries {
		if r.interactive && r.Applied && r.Error == "" {
			break
		}
		shared := ""
		if e.Source != e.Tool {
			shared = "（复用 " + string(e.Source) + "）"
		}
		if e.State == "updated" || e.State == "update" {
			shared += "（" + e.ReceiptVersion + " → " + r.Version + "）"
		} else if e.ReceiptVersion != "" && e.ReceiptVersion != r.Version {
			shared += "（登记版本 " + e.ReceiptVersion + "）"
		}
		label := statusLabel(e.State)
		if r.DryRun && e.State == "missing" {
			label = "拟新增"
		}
		if e.Repair != "" && e.State == "missing" {
			label = "登记缺失"
		}
		fmt.Fprintf(w, "[%s] %s / %s · ~/%s%s\n", label, e.Tool, e.Pack, e.Root, shared)
		if e.Repair != "" && e.State == "missing" {
			fmt.Fprintln(w, "  缺少 ~/"+e.Repair)
		}
		if e.Problem != "" {
			fmt.Fprintln(w, "  "+e.Problem)
			continue
		}
		names := make([]string, len(e.Skills))
		for i, s := range e.Skills {
			names[i] = e.Tool.Prefix() + s
		}
		fmt.Fprintln(w, "  "+strings.Join(names, "  "))
	}
	if m := r.Plan.Manager; m != nil {
		printManager(w, *m, r.DryRun, r.Access != nil && r.Access.ActivationPending)
		if r.Status == "outdated" {
			fmt.Fprintf(w, "  已登记旧版本。请在新包解压目录运行 %s。\n", install.BundleCommand("update --dry-run"))
		}
	}
	printPathAction(w, r.Plan.UserPath, r.DryRun || !r.Applied)
	if r.Access != nil {
		r.Access.print(w)
	}
	if len(r.Plan.Optimizations) > 0 && r.Command != "optimize" {
		fmt.Fprintf(w, "可检查 %d 个 Cursor 独立能力包的共享条件。不会自动合并。预览命令如下\n  %s\n", len(r.Plan.Optimizations), r.Plan.Manager.Command("optimize --dry-run"))
	}
	for _, g := range r.Plan.Guidance {
		fmt.Fprintf(w, "[%s] %s 协作约定", statusLabel(g.Status), g.Tool)
		for _, name := range g.Paths {
			fmt.Fprint(w, " · ~/"+name)
		}
		fmt.Fprintln(w)
		if g.Reason != "" {
			fmt.Fprintln(w, "  "+g.Reason)
		}
		if g.Status == "blocked" {
			if r.DryRun {
				fmt.Fprintf(w, "  在解压目录查看约定，按需用于当前会话\n  %s\n", install.BundleCommand("guidance"))
			} else {
				fmt.Fprintf(w, "  查看约定，按需用于当前会话\n  %s\n", r.Plan.Manager.Command("guidance"))
			}
		}
	}
	if msg := map[string]string{"save": "本次变更会保存一份回滚快照，取代上一份。", "available": "有可用回滚快照。", "discard": "此次变更将清除上一份回滚快照。", "restore": "恢复至上次升级或整理之前，完成后清除该快照。"}[r.Plan.Checkpoint]; msg != "" {
		if r.Applied {
			if r.Plan.Checkpoint == "save" {
				msg = "已保存一份回滚快照。"
			}
			if r.Plan.Checkpoint == "discard" {
				msg = "已清除上次回滚快照。"
			}
			if r.Plan.Checkpoint == "restore" {
				msg = "已恢复原状并清除本次使用的快照。"
			}
		}
		fmt.Fprintln(w, msg)
	}
	if r.DryRun {
		if r.Command == "optimize" && r.Plan.Removed > 0 {
			fmt.Fprintf(w, "整理后 Cursor 将复用已核对的共享技能，拟移除 %d 个独立文件。\n", r.Plan.Removed)
		}
		labels := map[string]string{"create": "+", "replace": "~", "remove": "-"}
		for _, change := range r.Plan.Changes {
			fmt.Fprintf(w, "  %s ~/%s\n", labels[change.Action], change.Path)
		}
	}
	r.summary(w)
	if r.Error != "" {
		return
	}
	switch {
	case r.Command == "doctor":
		fmt.Fprintln(w, "文件与登记一致。客户端菜单、实际触发和业务结果需分别验证。")
	case r.DryRun:
		fmt.Fprintf(w, "预览结束，拟新增 %d、替换 %d、移除 %d 个文件。未写入。\n", r.Plan.Count, r.Plan.Updated, r.Plan.Removed)
	case r.Command == "optimize" && len(r.Plan.Changes) == 0:
		fmt.Fprintln(w, "没有可合并的同版本 Cursor 独立副本。")
	case len(r.Plan.Changes) == 0 && r.Command != "recover":
		fmt.Fprintln(w, "内容一致，无需变更。")
	default:
		fmt.Fprintf(w, "已核对变更，新增 %d、替换 %d、移除 %d 个文件。请在目标工具的新会话中验证效果。\n", r.Plan.Count, r.Plan.Updated, r.Plan.Removed)
	}
}

var states = map[string]string{"share": "拟改为共享", "shared": "已改为共享", "missing": "未安装", "installed": "已安装", "ok": "已核对", "conflict": "冲突", "unknown": "选装范围待核实",
	"create": "拟新增", "remove": "拟移除", "update": "拟升级", "updated": "已升级", "removed": "已移除", "blocked": "未能启用", "off": "未启用", "absent": "未安装", "unmanaged": "未托管"}

func statusLabel(status string) string {
	if label := states[status]; label != "" {
		return label
	}
	return status
}
func clientHint(c adapters.Client) string {
	if c.Evidence == "" {
		if c.Registered {
			return "仅有安装登记，客户端存在性待确认"
		}
		if c.Selected {
			return "手动指定，未检测到本地客户端"
		}
		return "未检测到客户端，可手动指定目标"
	}
	what := map[string]string{"cli": "CLI", "bundled-cli": "内置 CLI", "profile": "仅检测到配置目录，未确认程序，可手动选择", "application": "本地应用"}[c.Kind]
	if c.Version != "" {
		what += " " + c.Version
	}
	return what + " · " + c.Evidence
}
func printManager(w io.Writer, m install.Manager, preview, activating bool) {
	fmt.Fprintf(w, "[%s] 管理器 · ~/%s\n", statusLabel(m.Status), m.Path)
	if m.Mode == "off" {
		switch {
		case m.EntryState == "compat":
			fmt.Fprintln(w, "  保留旧管理器完整路径的兼容入口，不启用会话或启动脚本。")
		case m.EntryState == "disable-failed":
			fmt.Fprintln(w, "  未完成入口停用，请运行 doctor 核对实际状态。")
		case m.EntryState == "disable-planned" && !preview:
			fmt.Fprintln(w, "  尚未停用附加命令入口。")
		case preview && m.EntryState == "disable-planned":
			fmt.Fprintln(w, "  确认后将停用附加命令入口，当前尚未变更。")
		case preview:
			fmt.Fprintln(w, "  本次不启用附加命令入口。")
		default:
			fmt.Fprintln(w, "  附加命令入口已停用。")
		}
	}
	for _, e := range m.Entries {
		status := statusLabel(e.Action)
		if status == "" {
			status = "已登记"
		}
		if e.Mode == "user-path" {
			fmt.Fprintf(w, "  [%s] Windows 用户 PATH · 新进程需重新获取环境。\n", status)
			continue
		}
		fmt.Fprintf(w, "  [%s] 附加命令入口 · ~/%s", status, e.Path)
		if hint := map[string]string{"local-bin": "个人命令目录", "ide-vscode": "VS Code 启动脚本", "ide-cursor": "Cursor 启动脚本", "bash": "Bash 交互", "bash-login": "Bash 登录", "zsh": "Zsh 交互", "zsh-login": "Zsh 登录", "environment": "重新登录后由 systemd 用户服务继承"}[e.Mode]; hint != "" {
			fmt.Fprint(w, " · "+hint)
		}
		fmt.Fprintln(w)
	}
	for _, note := range m.Notices {
		fmt.Fprintln(w, "  "+note)
	}
	if m.Status == "installed" || m.Status == "create" || m.Status == "update" || m.Status == "updated" {
		if m.Shadowed {
			fmt.Fprintln(w, "  已保留同名命令或不可核实的入口（"+m.Conflict+"），请使用管理器完整路径。")
		}
		if m.OnPath && !m.Shadowed {
			if preview {
				fmt.Fprintln(w, "  命令目录已在 PATH 中。")
			} else {
				fmt.Fprintln(w, "  终端管理命令 · "+m.Command("doctor"))
			}
			return
		}
		if preview {
			fmt.Fprintln(w, "  安装后可复制下方命令检查安装。")
		} else {
			fmt.Fprintln(w, "  技能可独立使用。可复制下方命令检查安装。")
		}
		fmt.Fprintln(w, "  "+m.FullCommand("doctor"))
		if !preview && !activating && !m.Shadowed && m.Activation != "" {
			fmt.Fprintln(w, "  如当前或新终端找不到短命令，单独执行下方命令，临时追加专用目录到该终端及子进程的 PATH")
			fmt.Fprintln(w, "  "+m.SourceCommand())
		}
	}
}

func profileHint(w io.Writer, cl adapters.Client, p *install.Plan) {
	if p != nil && p.Profiles[cl.Tool] != "" {
		fmt.Fprintf(w, "    %s · 自定义配置 ~/%s · 技能 ~/%s\n", cl.CustomProfile, p.Profiles[cl.Tool], cl.Root)
	} else {
		fmt.Fprintf(w, "    %s 指向自定义目录。标准位置为 ~/%s，不能确认当前配置会加载。\n", cl.CustomProfile, cl.Root)
	}
}
