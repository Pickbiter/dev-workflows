package install

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// Only hashes, never instructions or target paths, come from the historical
// releases. 0.1.0 and 0.1.1 shipped the same 12 bodies and 12 UI files.
// scripts/verify-lifecycle.py tests the pins against the actual archives.
//
//go:embed history.json
var historyJSON []byte

var legacy = func() map[string]map[string]string {
	var m map[string]map[string]string
	if err := json.Unmarshal(historyJSON, &m); err != nil {
		panic(err)
	}
	m["0.1.0"] = m["0.1.1"]
	// Later releases kept the 0.1.2 skill payload.
	m["0.1.3"] = m["0.1.2"]
	m["0.1.4"] = m["0.1.2"]
	m["0.1.5"] = m["0.1.2"]
	m["0.1.6"] = m["0.1.2"]
	m["0.1.7"] = m["0.1.2"]
	return m
}()

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (profiles Profiles) oldReceipt(version string, t, src Tool, pack string, files []file) (receipt, file) {
	r := receipt{version, t, pack, src, map[string]string{}}
	for _, f := range files {
		r.SHA256[f.name] = legacy[version][strings.TrimPrefix(f.name, profiles.SkillRoot(src)+"/")]
	}
	raw, _ := json.MarshalIndent(r, "", "  ")
	return r, file{marker(t, pack), append(raw, '\n')}
}

// Reconstruct the complete record before loading old data. A modified skill
// and a matching edit to its local receipt must never authorize a write.
func (b *planner) historical(t, src Tool, pack string, files []file, current file) ([]file, file, string, error) {
	raw, err := readImage(b.home, current.name)
	if err != nil {
		return nil, current, "", err
	}
	if raw == nil || bytes.Equal(raw.Data, current.data) {
		return files, current, b.catalog.Version, nil
	}
	var header struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(raw.Data, &header) != nil {
		return nil, current, "", fmt.Errorf("%s 登记损坏，保留原状", current.name)
	}
	// A current Cursor receipt can refer to the next candidate provider.
	// The caller still compares the complete record before accepting it.
	if header.Version == b.catalog.Version {
		return files, current, b.catalog.Version, nil
	}
	if legacy[header.Version] == nil || (header.Version < "0.1.5" && !b.profiles.shareable(src)) {
		return nil, current, "", fmt.Errorf("%s 登记损坏或版本未知，保留原状", current.name)
	}
	r, old := b.profiles.oldReceipt(header.Version, t, src, pack, files)
	if !bytes.Equal(raw.Data, old.data) {
		// The Cursor source probe will try the other canonical providers.
		return files, current, b.catalog.Version, nil
	}
	for i, f := range files {
		im, err := readImage(b.home, f.name)
		if err != nil {
			return nil, old, r.Version, err
		}
		if im == nil || digest(im.Data) != r.SHA256[f.name] {
			return nil, old, r.Version, fmt.Errorf("%s 缺失或与 %s 原始内容不符", f.name, r.Version)
		}
		files[i].data = im.Data
	}
	return files, old, r.Version, nil
}
