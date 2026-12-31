package install

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

// A receipt proves the two complete values without persisting a copy of
// a user's PATH. Only the exact suffix added by this release is reversible.
type pathProof struct {
	Kind      uint32 `json:"kind"` // absent, REG_SZ, REG_EXPAND_SZ
	Separator bool   `json:"separator,omitempty"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

type pathEdit struct {
	Proof  pathProof `json:"proof"`
	Remove bool      `json:"remove,omitempty"`
}

type userValue struct {
	kind uint32
	raw  string
}

func (v userValue) fingerprint() string {
	return digest([]byte(fmt.Sprintf("%d:%s", v.kind, v.raw)))
}

func (r pathProof) valid() bool {
	return r.Kind <= 2 && len(r.Before) == 64 && len(r.After) == 64 && r.Before != r.After
}

func addedValue(v userValue, dir string) userValue {
	if v.kind == 0 {
		v.kind = 2
	}
	if v.raw != "" && !strings.HasSuffix(v.raw, ";") {
		v.raw += ";"
	}
	v.raw += dir
	return v
}

func planUserPath(v userValue, dir string) (pathEdit, error) {
	if v.kind > 2 || (v.kind == 0 && v.raw != "") || strings.ContainsAny(dir, ";\"%\x00\r\n") || strings.Count(v.raw, `"`)%2 != 0 {
		return pathEdit{}, fmt.Errorf("用户 PATH 无法安全追加，保留原值")
	}
	for _, part := range strings.Split(v.raw, ";") {
		part = strings.Trim(strings.TrimSpace(part), `"`)
		if strings.EqualFold(strings.TrimRight(part, `\/`), dir) || strings.EqualFold(strings.TrimRight(part, `\/`), `%USERPROFILE%\.dev-workflows\bin`) {
			return pathEdit{}, fmt.Errorf("用户 PATH 中已有专用目录，保留原值。请改用 c auto")
		}
	}
	out := addedValue(v, dir)
	if len(utf16.Encode([]rune(out.raw))) >= 32767 {
		return pathEdit{}, fmt.Errorf("用户 PATH 过长，停止追加")
	}
	return pathEdit{Proof: pathProof{Kind: v.kind, Before: v.fingerprint(), After: out.fingerprint(), Separator: v.raw != "" && !strings.HasSuffix(v.raw, ";")}}, nil
}

func (e pathEdit) inverse() pathEdit { e.Remove = !e.Remove; return e }

func (e pathEdit) transform(v userValue, dir string) (userValue, error) {
	r := e.Proof
	if !e.Remove && v.fingerprint() == r.Before {
		if planned, err := planUserPath(v, dir); err == nil && planned.Proof == r {
			return addedValue(v, dir), nil
		}
	}
	if e.Remove && v.fingerprint() == r.After {
		suffix := dir
		if r.Separator {
			suffix = ";" + dir
		}
		if raw, ok := strings.CutSuffix(v.raw, suffix); ok {
			orig := userValue{r.Kind, raw}
			if plan, err := planUserPath(orig, dir); err == nil && plan.Proof == r {
				return orig, nil
			}
		}
	}
	return userValue{}, fmt.Errorf("用户 PATH 在登记后发生变化，保留个人设置，未覆盖或删除任何路径")
}

func pathDir(home string) string { return filepath.Join(home, baseDir, "bin") }

func (p *Plan) setUserPathEdit(edit pathEdit) {
	p.batch.pathEdit = &edit
	p.UserPath = "append"
	if edit.Remove {
		p.UserPath = "remove"
	}
}

func (p *Plan) prepareUserPath(s *state, mode string) error {
	if s.UserPath == nil && mode != "user-path" {
		return nil
	}
	home := p.batch.root.Name()
	if err := safeEnvironmentPath(home); err != nil {
		return err
	}
	actual, err := readUserPath(home)
	if err != nil {
		return err
	}
	if s.UserPath != nil {
		e := pathEdit{Proof: *s.UserPath, Remove: true}
		if _, err := e.transform(actual, pathDir(home)); err != nil {
			return err
		}
		if mode != "user-path" {
			p.setUserPathEdit(e)
			s.UserPath = nil
		}
	} else {
		if p.Manager.Shadowed {
			return fmt.Errorf("已有同名程序，未追加用户 PATH")
		}
		e, err := planUserPath(actual, pathDir(home))
		if err != nil {
			return err
		}
		s.UserPath = &e.Proof
		p.setUserPathEdit(e)
	}
	if mode == "user-path" {
		p.Manager.Mode = mode
	}
	return nil
}

func (b *batch) replayUserPath(edit *pathEdit) error {
	if edit == nil {
		return nil
	}
	home := b.root.Name()
	if runtime.GOOS != "windows" || !edit.Proof.valid() {
		return fmt.Errorf("未知用户 PATH 操作")
	}
	return applyUserPath(home, *edit)
}

func (p *Plan) restoreUserPath(edit *pathEdit, recovering bool) error {
	if edit == nil {
		return nil
	}
	home := p.batch.root.Name()
	v, err := readUserPath(home)
	if err != nil {
		return err
	}
	if recovering {
		if _, err := edit.transform(v, pathDir(home)); err == nil {
			return nil
		}
	}
	undo := edit.inverse()
	if _, err := undo.transform(v, pathDir(home)); err != nil {
		return err
	}
	p.setUserPathEdit(undo)
	return nil
}
