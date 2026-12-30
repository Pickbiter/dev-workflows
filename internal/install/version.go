package install

import (
	"encoding/json"
	"os"
	"path/filepath"

	"dev-workflows/internal/adapters"
	"dev-workflows/skills"
)

type Version struct {
	Tool    Tool   `json:"tool"`
	Pack    string `json:"pack"`
	Version string `json:"version"`
}

// Versions is a best-effort summary of registrations, not a health check.
// It remains possible to query the binary version even with no profile.
func Versions(c skills.Catalog) []Version {
	dir, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(dir) || filepath.Dir(dir) == dir {
		return nil
	}
	home, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer home.Close()
	var versions []Version
	for _, t := range adapters.Tools {
		for _, pack := range c.Packs() {
			data, err := readImage(home, marker(t, pack))
			if err != nil || data == nil {
				continue
			}
			var r receipt
			if json.Unmarshal(data.Data, &r) != nil || r.Pack != pack || r.Tool != t || (r.Version != c.Version && legacy[r.Version] == nil) {
				r.Version = "unknown"
			}
			versions = append(versions, Version{t, pack, r.Version})
		}
	}
	return versions
}
