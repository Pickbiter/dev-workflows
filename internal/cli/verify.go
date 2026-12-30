package cli

import (
	"fmt"
	"io"
	"slices"

	"dev-workflows/internal/adapters"
	"dev-workflows/internal/install"
	"dev-workflows/skills"
)

// Files and registrations can be checked offline. Neither client discovery
// nor a model's skill choice can be inferred from a successful file check.
type verification struct {
	Tool       adapters.Tool `json:"tool"`
	Verified   int           `json:"verifiedSkills"`
	Total      int           `json:"expectedSkills"`
	Added      int           `json:"addedSkills"`
	Updated    int           `json:"updatedSkills"`
	Preserved  int           `json:"preservedSkills"`
	Registered int           `json:"registeredSkills"`
	Guidance   string        `json:"guidance"`
	Runtime    string        `json:"runtime"`
}

func verificationFor(p install.Plan, c skills.Catalog, actions []install.Entry) []verification {
	var rows []verification
	for _, t := range adapters.Tools {
		v := verification{Tool: t, Runtime: "unverified", Guidance: "off"}
		for _, e := range p.Entries {
			if e.Tool != t {
				continue
			}
			v.Total += len(e.Skills)
			if e.State == "ok" {
				v.Verified += len(e.Skills)
			}
		}
		for _, pack := range p.Registered[t] {
			count := len(c.InPack(pack))
			v.Registered += count
			if !slices.ContainsFunc(p.Entries, func(e install.Entry) bool { return e.Tool == t && e.Pack == pack }) {
				v.Preserved += count
			}
		}
		for _, action := range actions {
			if action.Tool != t {
				continue
			}
			switch action.State {
			case "installed":
				if action.Repair == "" {
					v.Added += len(action.Skills)
				}
			case "updated":
				v.Updated += len(action.Skills)
			}
		}
		for _, g := range p.Guidance {
			if g.Tool == t {
				v.Guidance = g.Status
			}
		}
		if v.Total != 0 {
			rows = append(rows, v)
		}
	}
	return rows
}

func checkInstall(p install.Plan, c skills.Catalog, tools []adapters.Tool, packs []string) error {
	if len(p.Problems) > 0 {
		return fmt.Errorf("%s", p.Problems[0])
	}
	if p.Conflicts != 0 || p.Count != 0 || p.Manager == nil || p.Manager.Status != "installed" || p.Manager.Version != c.Version {
		return fmt.Errorf("管理器、技能或登记未通过校验")
	}
	for _, t := range tools {
		for _, pack := range c.Packs() {
			if pack != "core" && !slices.Contains(packs, pack) {
				continue
			}
			if !slices.ContainsFunc(p.Entries, func(e install.Entry) bool {
				return e.Tool == t && e.Pack == pack && e.State == "ok" && e.ReceiptVersion == c.Version && len(e.Skills) == len(c.InPack(pack))
			}) {
				return fmt.Errorf("%s / %s 未按选择完整安装", t, pack)
			}
		}
	}
	return nil
}

func (r result) summary(w io.Writer) {
	if len(r.Verification) == 0 {
		return
	}
	fmt.Fprintln(w, "\n文件复核（仅限下列客户端，尚未验证客户端加载或模型选择）")
	for _, v := range r.Verification {
		status := map[string]string{"installed": "已写入", "off": "未启用", "blocked": "已跳过，请看上方原因", "conflict": "冲突"}[v.Guidance]
		if v.Tool == adapters.Cursor && v.Guidance == "installed" {
			status = "已写入，重载后确认"
		}
		if v.Tool == adapters.Codex && v.Guidance == "installed" && r.Plan != nil {
			for _, g := range r.Plan.Guidance {
				if g.Tool == v.Tool && g.Method == "session-start" {
					status = "已写入，需审阅 /hooks"
				}
			}
		}
		fmt.Fprintf(w, "  %-12s 本次复核 %d/%d 项技能 · 协作约定%s\n", v.Tool, v.Verified, v.Total, status)
		if r.Command != "doctor" {
			fmt.Fprintf(w, "    新增 %d · 更新 %d · ", v.Added, v.Updated)
		} else {
			fmt.Fprint(w, "    ")
		}
		fmt.Fprintf(w, "保留未选 %d · 已登记总计 %d 项技能\n", v.Preserved, v.Registered)
	}
	if r.Error != "" || r.Command == "doctor" {
		return
	}
	fmt.Fprintln(w, "\n打开对应客户端的新会话，试试“只根据本句汇报进度，登录已完成，联调账号待提供。”")
	for _, v := range r.Verification {
		entry := v.Tool.Prefix() + "report-progress"
		if v.Tool == adapters.Cursor {
			entry = "重载窗口后，在 Agent 输入 / 并查找 report-progress"
		}
		fmt.Fprintf(w, "  %-12s %s\n", v.Tool, entry)
	}
}
