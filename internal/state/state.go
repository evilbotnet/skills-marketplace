// Package state tracks what quiver has installed where (the lockfile),
// enabling updates, safe uninstall, and drift detection.
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/evilbotnet/skills-marketplace/internal/fsutil"
)

const fileName = "state.json"

type Record struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	Version      string    `json:"version"`
	Source       string    `json:"source"`        // marketplace repo URL
	SourceCommit string    `json:"source_commit"` // commit installed from
	Tool         string    `json:"tool"`
	Scope        string    `json:"scope"` // global | project
	Path         string    `json:"path"`  // absolute install path
	TreeHash     string    `json:"tree_hash"`
	InstalledAt  time.Time `json:"installed_at"`
}

type marketplaceInfo struct {
	LastSync time.Time `json:"last_sync"`
	Commit   string    `json:"commit"`
}

type file struct {
	Version      int                        `json:"version"`
	Marketplaces map[string]marketplaceInfo `json:"marketplaces"`
	Installs     []Record                   `json:"installs"`
}

type Store struct {
	Dir string // e.g. ~/.config/quiver
}

func (s Store) path() string { return filepath.Join(s.Dir, fileName) }

func (s Store) load() (file, error) {
	f := file{Version: 1, Marketplaces: map[string]marketplaceInfo{}}
	data, err := os.ReadFile(s.path())
	if os.IsNotExist(err) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("parsing %s: %w", s.path(), err)
	}
	if f.Marketplaces == nil {
		f.Marketplaces = map[string]marketplaceInfo{}
	}
	return f, nil
}

func (s Store) save(f file) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(), append(data, '\n'), 0o644)
}

func (s Store) Installs() ([]Record, error) {
	f, err := s.load()
	return f.Installs, err
}

// AddInstall records an install, replacing any prior record for the same
// (id, tool, path) triple.
func (s Store) AddInstall(r Record) error {
	f, err := s.load()
	if err != nil {
		return err
	}
	out := f.Installs[:0]
	for _, existing := range f.Installs {
		if existing.ID == r.ID && existing.Tool == r.Tool && existing.Path == r.Path {
			continue
		}
		out = append(out, existing)
	}
	f.Installs = append(out, r)
	return s.save(f)
}

func (s Store) RemoveInstall(r Record) error {
	f, err := s.load()
	if err != nil {
		return err
	}
	out := f.Installs[:0]
	for _, existing := range f.Installs {
		if existing.ID == r.ID && existing.Tool == r.Tool && existing.Path == r.Path {
			continue
		}
		out = append(out, existing)
	}
	f.Installs = out
	return s.save(f)
}

func (s Store) MarkSync(source, commit string) error {
	f, err := s.load()
	if err != nil {
		return err
	}
	f.Marketplaces[source] = marketplaceInfo{LastSync: time.Now().UTC(), Commit: commit}
	return s.save(f)
}

// Drift classifications returned by Doctor.
const (
	DriftOK       = "ok"
	DriftModified = "modified"
	DriftMissing  = "missing"
)

type DriftReport struct {
	Record Record
	Status string
}

// Doctor re-hashes every install path and classifies drift.
func (s Store) Doctor() ([]DriftReport, error) {
	installs, err := s.Installs()
	if err != nil {
		return nil, err
	}
	var reports []DriftReport
	for _, r := range installs {
		status := DriftOK
		if _, err := os.Stat(r.Path); os.IsNotExist(err) {
			status = DriftMissing
		} else {
			hash, err := fsutil.TreeHash(r.Path)
			if err != nil {
				return nil, fmt.Errorf("hashing %s: %w", r.Path, err)
			}
			if hash != r.TreeHash {
				status = DriftModified
			}
		}
		reports = append(reports, DriftReport{Record: r, Status: status})
	}
	return reports, nil
}
