package profile

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const fileName = "profiles.yaml"

type fileFormat struct {
	Version  int       `yaml:"version"`
	Profiles []Profile `yaml:"profiles"`
}

// Store reads and writes profiles.yaml under the quiver config dir.
type Store struct {
	Dir string // e.g. ~/.config/quiver
}

func (s Store) path() string { return filepath.Join(s.Dir, fileName) }

func (s Store) Load() ([]Profile, error) {
	data, err := os.ReadFile(s.path())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f fileFormat
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", s.path(), err)
	}
	for _, p := range f.Profiles {
		if err := p.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", s.path(), err)
		}
	}
	return f.Profiles, nil
}

func (s Store) Save(profiles []Profile) error {
	for _, p := range profiles {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(fileFormat{Version: 1, Profiles: profiles})
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(), data, 0o600)
}

func (s Store) Get(name string) (Profile, error) {
	profiles, err := s.Load()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range profiles {
		if p.Name == name {
			return p, nil
		}
	}
	return Profile{}, fmt.Errorf("profile %q not found (see `quiver profiles`)", name)
}

// Upsert adds or replaces a profile by name.
func (s Store) Upsert(p Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	profiles, err := s.Load()
	if err != nil {
		return err
	}
	replaced := false
	for i := range profiles {
		if profiles[i].Name == p.Name {
			profiles[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		profiles = append(profiles, p)
	}
	return s.Save(profiles)
}

func (s Store) Delete(name string) error {
	profiles, err := s.Load()
	if err != nil {
		return err
	}
	out := profiles[:0]
	found := false
	for _, p := range profiles {
		if p.Name == name {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return fmt.Errorf("profile %q not found", name)
	}
	return s.Save(out)
}
