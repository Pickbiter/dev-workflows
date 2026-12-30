package cli

import (
	"fmt"
	"io"
	"strings"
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
		fmt.Fprintln(w, "查看已安装版本与文件状态请运行 dev-workflows doctor。")
		return
	}
	fmt.Fprintf(w, "用户级 · %s\n", r.Home)
	for _, client := range r.Clients {
		if !client.Selected {
			fmt.Fprintf(w, "%-12s 未直接选择\n", client.Tool)
			continue
		}
		hint := client.Evidence
		if hint == "" {
			hint = "未检测到客户端，可准备或核对此目录，实际加载待确认"
		}
		if client.Version != "" {
			hint = client.Version + " · " + hint
		}
		fmt.Fprintf(w, "%-12s %s\n", client.Tool, hint)
	}
	if r.Plan == nil {
		return
	}
	states := map[string]string{"missing": "未安装", "installed": "已安装", "ok": "已核对", "conflict": "冲突", "unknown": "选装范围待核实",
		"create": "拟新增", "remove": "拟移除", "update": "拟升级", "updated": "已升级", "removed": "已移除", "blocked": "未能启用", "off": "未启用", "absent": "未安装", "unmanaged": "未托管"}
	if r.DryRun {
		states["missing"] = "拟新增"
	}
	for _, e := range r.Plan.Entries {
		shared := ""
		if e.Source != e.Tool {
			shared = "（复用 " + string(e.Source) + "）"
		}
		if e.State == "updated" || e.State == "update" {
			shared += "（" + e.ReceiptVersion + " → " + r.Version + "）"
		} else if e.ReceiptVersion != "" && e.ReceiptVersion != r.Version {
			shared += "（登记版本 " + e.ReceiptVersion + "）"
		}
		label := states[e.State]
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
		fmt.Fprintf(w, "[%s] 管理器 · ~/%s\n", states[m.Status], m.Path)
		if m.Status == "installed" || m.Status == "create" {
			if m.Shadowed {
				fmt.Fprintln(w, "  PATH 中存在其他同名程序，请核对命令来源。")
			}
			if !m.OnPath || m.Shadowed {
				fmt.Fprintf(w, "  请直接运行 ~/%s doctor。不会自动修改 PATH 或 shell 配置。\n", m.Path)
			}
		} else if m.Status == "absent" && r.Command == "doctor" && len(r.Plan.Entries) > 0 {
			fmt.Fprintln(w, "  可从目标发布包运行 ./dev-workflows update --dry-run 预览原地升级，或用 install --manager-only 单独安装管理器。")
		}
	}
	for _, g := range r.Plan.Guidance {
		fmt.Fprintf(w, "[%s] %s 协作约定", states[g.Status], g.Tool)
		for _, name := range g.Paths {
			fmt.Fprint(w, " · ~/"+name)
		}
		fmt.Fprintln(w)
		if g.Reason != "" {
			fmt.Fprintln(w, "  "+g.Reason)
		}
		if g.Status == "blocked" {
			fmt.Fprintln(w, "  可运行 dev-workflows guidance 查看约定，按需用于当前会话。")
		}
	}
	if msg := map[string]string{"save": "本次升级会保存一份回滚快照，取代上一份。", "available": "有可用升级快照。", "discard": "此次变更将清除上一份升级快照。", "restore": "恢复至上次升级之前，完成后清除该快照。"}[r.Plan.Checkpoint]; msg != "" {
		fmt.Fprintln(w, msg)
	}
	if r.DryRun {
		labels := map[string]string{"create": "+", "replace": "~", "remove": "-"}
		for _, change := range r.Plan.Changes {
			fmt.Fprintf(w, "  %s ~/%s\n", labels[change.Action], change.Path)
		}
	}
	if r.Error != "" {
		return
	}
	switch {
	case r.Command == "doctor":
		fmt.Fprintln(w, "文件与登记一致。客户端菜单、实际触发和业务结果需分别验证。")
	case r.DryRun:
		fmt.Fprintf(w, "预览结束，拟新增 %d、替换 %d、移除 %d 个文件。未写入。\n", r.Plan.Count, r.Plan.Updated, r.Plan.Removed)
	case len(r.Plan.Changes) == 0 && r.Command != "recover":
		fmt.Fprintln(w, "内容一致，无需变更。")
	default:
		fmt.Fprintf(w, "已核对变更，新增 %d、替换 %d、移除 %d 个文件。请在目标工具的新会话中验证效果。\n", r.Plan.Count, r.Plan.Updated, r.Plan.Removed)
	}
}
