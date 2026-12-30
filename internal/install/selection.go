package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

var errMissingRecord = errors.New("登记不完整")

type key struct {
	tool Tool
	pack string
}

type inventory map[key]Tool

func (m inventory) tools() []Tool {
	var out []Tool
	for _, t := range adapters.Tools {
		for k := range m {
			if k.tool == t {
				out = append(out, t)
				break
			}
		}
	}
	return out
}

func (m inventory) index(c skills.Catalog) map[Tool][]string {
	result := map[Tool][]string{}
	for _, t := range adapters.Tools {
		for _, pack := range c.Packs() {
			if _, ok := m[key{t, pack}]; ok {
				result[t] = append(result[t], pack)
			}
		}
	}
	return result
}

// A hint is used for dependency selection only. build reconstitutes each
// selected receipt and checks all referenced bytes before planning writes.
func inventoryOf(home *os.Root, c skills.Catalog, s state) (inventory, error) {
	m := inventory{}
	for _, t := range adapters.Tools {
		for _, pack := range c.Packs() {
			k := key{t, pack}
			names := []string{marker(t, pack)}
			if t == adapters.Cursor {
				names = append(names, bindingPath(t, pack))
			}
			for _, name := range names {
				raw, err := readImage(home, name)
				if err != nil {
					return nil, err
				}
				if raw == nil {
					continue
				}
				var hint struct {
					Source  Tool   `json:"source"`
					Version string `json:"version"`
				}
				if json.Unmarshal(raw.Data, &hint) != nil || !slices.Contains(adapters.Tools, hint.Source) ||
					(t != adapters.Cursor && hint.Source != t) || (m[k] != "" && m[k] != hint.Source) {
					return nil, fmt.Errorf("%s 来源异常，保留原状", name)
				}
				if validStateVersion(c, hint.Version) && (s.Manager == "" || !slices.Contains(s.Packs[t], pack)) {
					return nil, fmt.Errorf("%w，%s 缺少对应的 %s 登记，请保留现场并核对管理器状态", errMissingRecord, name, statePath)
				}
				m[k] = hint.Source
			}
			if m[k] == "" && slices.Contains(s.Packs[t], pack) {
				return nil, fmt.Errorf("%w，%s 登记丢失，请核对原始安装", errMissingRecord, marker(t, pack))
			}
		}
	}
	return m, nil
}

func (m inventory) selectPacks(req Request) (map[key]bool, error) {
	picked := map[key]bool{}
	for _, t := range req.Tools {
		found := false
		for k := range m {
			if k.tool == t && (len(req.Packs) == 0 || slices.Contains(req.Packs, k.pack)) {
				picked[k] = true
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("%s 没有符合条件的已登记能力包", t)
		}
	}
	for _, pack := range req.Packs {
		if !slices.ContainsFunc(req.Tools, func(t Tool) bool { return picked[key{t, pack}] }) {
			return nil, fmt.Errorf("能力包 %s 尚未安装", pack)
		}
	}
	for k, src := range m {
		if k.tool == src {
			continue
		}
		owner := key{src, k.pack}
		if req.Command == "update" && (picked[k] || picked[owner]) {
			// A shared copy and every receipt pointing to it move together.
			picked[k] = true
			picked[owner] = true
		}
		if req.Command == "uninstall" && picked[owner] && !picked[k] {
			return nil, fmt.Errorf("cursor 仍复用 %s 的 %s，请同时指定 --tool cursor 或先卸载对应的 Cursor 包", src, k.pack)
		}
	}
	for k := range m {
		if m[key{k.tool, "core"}] == "" {
			return nil, fmt.Errorf("%s 缺少 core 登记", k.tool)
		}
		if req.Command == "uninstall" && picked[key{k.tool, "core"}] && !picked[k] {
			return nil, fmt.Errorf("%s 仍安装了 %s，不能单独卸载 core", k.tool, k.pack)
		}
	}
	return picked, nil
}
