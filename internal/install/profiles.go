package install

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"dev-workflows/internal/adapters"
)

// Only an explicit install may bind a new profile. The stored value is a
// home-relative directory, never a file name supplied by the environment.
type Profiles map[Tool]string

var profileEnv = map[Tool]string{adapters.Codex: "CODEX_HOME", adapters.Claude: "CLAUDE_CONFIG_DIR"}

func (p Profiles) profile(t Tool) string {
	if v := p[t]; v != "" {
		return v
	}
	if t == adapters.Codex {
		return ".codex"
	}
	return path.Dir(t.Root())
}

func (p Profiles) SkillRoot(t Tool) string {
	if t == adapters.Claude {
		return p.profile(t) + "/skills"
	}
	// User Agent Skills remain in ~/.agents, independent of CODEX_HOME.
	return t.Root()
}

// Cursor only has compatibility discovery for the standard skill roots.
func (p Profiles) shareable(t Tool) bool { return p.SkillRoot(t) == t.Root() }

func (p Profiles) guidance(home, version, method string) []file {
	files := guidanceFiles(home, version, method)
	for i, f := range files {
		for t, dir := range p {
			if suffix, ok := strings.CutPrefix(f.name, Profiles(nil).profile(t)+"/"); ok {
				files[i].name = dir + "/" + suffix
				break
			}
		}
	}
	return files
}

func (p Profiles) anchor(dir string) bool {
	for _, v := range p {
		if dir == v || strings.HasPrefix(v, dir+"/") {
			return true
		}
	}
	return false
}

func (p Profiles) valid() error {
	reserved := []string{".dev-workflows", ".agents", ".claude", ".codex", ".cursor", ".local", "bin", ".ssh", ".gnupg", ".aws", ".git", ".kube"}
	for t, dir := range p {
		if profileEnv[t] == "" || !fs.ValidPath(dir) || dir == "." || strings.ContainsAny(dir, "\\:") || strings.IndexFunc(dir, unicode.IsControl) >= 0 || !filepath.IsLocal(filepath.FromSlash(dir)) {
			return fmt.Errorf("无效的自定义配置目录 %q", dir)
		}
		for i, part := range strings.Split(dir, "/") {
			// A separate profile may use the normal basename inside its
			// own hierarchy, e.g. ~/profiles/work/.claude.
			if i > 0 && part == Profiles(nil).profile(t) && path.Base(dir) == part {
				continue
			}
			if strings.TrimRight(part, " .") != part || slices.Contains(reserved, strings.ToLower(part)) {
				return fmt.Errorf("配置目录 %q 与受保护目录重叠", dir)
			}
		}
		for other, v := range p {
			if t != other && strings.HasPrefix(strings.ToLower(v)+"/", strings.ToLower(dir)+"/") {
				return fmt.Errorf("客户端配置目录不能相同或嵌套")
			}
		}
	}
	return nil
}

func profileDir(home *os.Root, t Tool) (string, error) {
	key := profileEnv[t]
	full := os.Getenv(key)
	if full == "" || filepath.Clean(full) == filepath.Join(home.Name(), Profiles(nil).profile(t)) {
		return "", nil
	}
	rel, err := filepath.Rel(home.Name(), full)
	if err != nil || !filepath.IsAbs(full) || !filepath.IsLocal(rel) || rel == "." || slices.Contains(strings.Split(filepath.ToSlash(full), "/"), "..") {
		return "", fmt.Errorf("%s 须为用户主目录内的独立绝对路径", key)
	}
	return filepath.ToSlash(rel), nil
}

// Validate on prepare, immediately before commit and before journal replay.
// A stale environment, renamed parent or symlink must not redirect a write.
func (p Profiles) verify(home *os.Root) error {
	if err := p.valid(); err != nil {
		return err
	}
	for t, dir := range p {
		current, err := profileDir(home, t)
		if err != nil || current != dir {
			return fmt.Errorf("%s 与已登记的 ~/%s 不一致，请恢复该环境变量后再操作", profileEnv[t], dir)
		}
		for d := dir; d != "."; d = path.Dir(d) {
			fi, err := inspect(home, d)
			if err != nil || fi == nil || !fi.IsDir() || !privateDir(fi) {
				return fmt.Errorf("%s 需要已存在、归当前用户管理且无符号链接的目录，无法使用 ~/%s", profileEnv[t], d)
			}
			if git, err := inspect(home, d+"/.git"); err != nil || git != nil {
				return fmt.Errorf("配置目录位于项目内，保留 ~/%s", d)
			}
		}
	}
	return nil
}

func (p *Plan) bindProfiles(s *state, req Request, was []Tool) error {
	b := p.batch
	bound := maps.Clone(s.Profiles)
	if bound == nil {
		bound = Profiles{}
	}
	if req.ProfileMode != "" {
		if req.Command != "install" || req.ManagerOnly || (req.ProfileMode != "custom" && req.ProfileMode != "standard") {
			return fmt.Errorf("仅安装客户端时可选择配置目录")
		}
		selected := false
		for _, t := range req.Tools {
			if profileEnv[t] == "" {
				continue
			}
			var dir string
			if req.ProfileMode == "custom" {
				var err error
				dir, err = profileDir(b.root, t)
				if err != nil {
					return err
				}
			}
			if dir != bound[t] && slices.Contains(was, t) {
				return fmt.Errorf("%s 已有安装，不能直接切换配置目录。请在原环境核对并卸载该客户端后再选择", t)
			}
			if dir != "" {
				bound[t] = dir
				selected = true
			}
		}
		if req.ProfileMode == "custom" && !selected {
			return fmt.Errorf("所选客户端没有设置自定义 CODEX_HOME 或 CLAUDE_CONFIG_DIR")
		}
	}
	if err := bound.verify(b.root); err != nil {
		return err
	}
	b.profiles = bound
	p.Profiles = bound
	s.Profiles = maps.Clone(bound)
	return nil
}
