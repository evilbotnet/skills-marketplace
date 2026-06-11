package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

// kindDirs maps the marketplace top-level directories to item kinds.
var kindDirs = map[string]Kind{
	"skills":  KindSkill,
	"agents":  KindAgent,
	"plugins": KindPlugin,
}

// artifactDirNames is the expected artifact location inside an item dir,
// per kind. Agents are a single canonical agent.md file instead.
var artifactDirNames = map[Kind]string{
	KindSkill:  "skill",
	KindPlugin: "plugin",
}

const agentArtifactFile = "agent.md"

// RootIn locates the marketplace root inside a repo checkout: either the
// checkout itself or a marketplace/ subdirectory (the monorepo layout this
// project's template uses).
func RootIn(checkout string) (string, error) {
	for _, dir := range []string{checkout, filepath.Join(checkout, "marketplace")} {
		if _, err := os.Stat(filepath.Join(dir, "registry.yaml")); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("no registry.yaml found in %s (or its marketplace/ subdirectory) — is this a quiver marketplace?", checkout)
}

// LoadMarketplace parses registry.yaml at the marketplace root.
func LoadMarketplace(root string) (Marketplace, error) {
	var m Marketplace
	data, err := os.ReadFile(filepath.Join(root, "registry.yaml"))
	if err != nil {
		return m, fmt.Errorf("reading registry.yaml: %w", err)
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("parsing registry.yaml: %w", err)
	}
	return m, nil
}

// LoadItems walks the marketplace tree and parses every marketplace.yaml,
// validating each item and resolving its artifact path.
func LoadItems(root string) ([]Item, error) {
	var items []Item
	for dir, kind := range kindDirs {
		kindRoot := filepath.Join(root, dir)
		entries, err := os.ReadDir(kindRoot)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			item, err := loadItem(root, dir, e.Name(), kind)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func loadItem(root, kindDir, name string, kind Kind) (Item, error) {
	var it Item
	rel := filepath.Join(kindDir, name)
	metaPath := filepath.Join(root, rel, "marketplace.yaml")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return it, fmt.Errorf("item %q: missing marketplace.yaml: %w", rel, err)
	}
	if err := yaml.Unmarshal(data, &it); err != nil {
		return it, fmt.Errorf("item %q: parsing marketplace.yaml: %w", rel, err)
	}
	if err := it.Validate(name); err != nil {
		return it, err
	}
	if it.Kind != kind {
		return it, fmt.Errorf("item %q: kind %q does not match directory %s/", rel, it.Kind, kindDir)
	}

	artifact, err := resolveArtifact(root, rel, kind)
	if err != nil {
		return it, err
	}
	it.Path = filepath.ToSlash(rel)
	it.Artifact = filepath.ToSlash(artifact)
	return it, nil
}

// resolveArtifact verifies the artifact exists and returns its path
// relative to the marketplace root.
func resolveArtifact(root, rel string, kind Kind) (string, error) {
	if kind == KindAgent {
		p := filepath.Join(rel, agentArtifactFile)
		if _, err := os.Stat(filepath.Join(root, p)); err != nil {
			return "", fmt.Errorf("item %q: missing %s", rel, agentArtifactFile)
		}
		return p, nil
	}
	sub := artifactDirNames[kind]
	p := filepath.Join(rel, sub)
	info, err := os.Stat(filepath.Join(root, p))
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("item %q: missing %s/ artifact directory", rel, sub)
	}
	if kind == KindSkill {
		if _, err := os.Stat(filepath.Join(root, p, "SKILL.md")); err != nil {
			return "", fmt.Errorf("item %q: skill artifact missing SKILL.md", rel)
		}
	}
	return p, nil
}
