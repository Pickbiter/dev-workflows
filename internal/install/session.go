package install

import (
	_ "embed"
	"fmt"
	"runtime"
)

//go:embed activate.sh
var unixSession []byte

//go:embed activate.ps1
var windowsSession []byte

func activation() file {
	if runtime.GOOS == "windows" {
		return file{baseDir + "/shell/activate.ps1", windowsSession}
	}
	return file{baseDir + "/shell/activate.sh", unixSession}
}

func (m *Manager) SourceCommand() string {
	if m.Activation == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		return `. "$HOME\.dev-workflows\shell\activate.ps1"`
	}
	return `source "$HOME/.dev-workflows/shell/activate.sh"`
}

// Activation is a versioned, deterministic file under our own metadata
// directory, separate from any profile the user chose to create.
func (p *Plan) session(s *state, keep bool) error {
	m, b := p.Manager, p.batch
	if m == nil || m.Status == "absent" || m.Status == "conflict" || m.Status == "unmanaged" {
		return nil
	}
	f := activation()
	want := s.Session
	switch b.command {
	case "install", "update":
		want = keep && s.CommandMode != "off"
	case "uninstall":
		want = want && keep
	}
	if s.Session {
		fi, err := inspect(b.root, f.name)
		if err != nil || fi == nil || !sameMode(fi.Mode().Perm(), 0600) {
			return fmt.Errorf("%s 缺失或权限异常，保留原状", f.name)
		}
		if err := matches(b.root, f.name, f.data); err != nil {
			return err
		}
	}
	if want {
		m.Activation = f.name
	}
	switch {
	case want && !s.Session:
		if err := p.change(f.name, nil, f.data); err != nil {
			return err
		}
	case !want && s.Session:
		if err := p.change(f.name, f.data, nil); err != nil {
			return err
		}
	case want:
		if err := b.guard(f.name, digest(f.data)); err != nil {
			return err
		}
	}
	s.Session = want
	return nil
}
