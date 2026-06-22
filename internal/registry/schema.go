// Package registry defines the marketplace on-disk format: per-item
// marketplace.yaml metadata files, the generated index.yaml, and the
// generated .claude-plugin/marketplace.json for native Claude Code interop.
package registry

import (
	"fmt"
	"regexp"
)

type Kind string

const (
	KindSkill  Kind = "skill"
	KindAgent  Kind = "agent"
	KindPlugin Kind = "plugin"
)

var Kinds = []Kind{KindSkill, KindAgent, KindPlugin}

var toolKindSupport = map[string]map[Kind]bool{
	"claude": {
		KindSkill:  true,
		KindAgent:  true,
		KindPlugin: true,
	},
	"opencode": {
		KindSkill: true,
		KindAgent: true,
	},
	"codex": {
		KindSkill: true,
	},
	"pi": {
		KindSkill: true,
	},
}

// idPattern matches the Agent Skills standard naming rules: lowercase
// alphanumeric segments separated by single hyphens, max 64 chars.
var idPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Example is a suggested prompt shown in the item detail view.
type Example struct {
	Prompt string `yaml:"prompt" json:"prompt"`
	Note   string `yaml:"note,omitempty" json:"note,omitempty"`
}

// Item is the metadata for one marketplace entry, parsed from
// <kind>s/<id>/marketplace.yaml.
type Item struct {
	Schema      int       `yaml:"schema" json:"schema"`
	ID          string    `yaml:"id" json:"id"`
	Kind        Kind      `yaml:"kind" json:"kind"`
	Version     string    `yaml:"version" json:"version"`
	Summary     string    `yaml:"summary" json:"summary"`
	Description string    `yaml:"description,omitempty" json:"description,omitempty"`
	Usage       string    `yaml:"usage,omitempty" json:"usage,omitempty"`
	Examples    []Example `yaml:"examples,omitempty" json:"examples,omitempty"`
	Tools       []string  `yaml:"tools,omitempty" json:"tools,omitempty"`
	Tags        []string  `yaml:"tags,omitempty" json:"tags,omitempty"`
	Maintainer  string    `yaml:"maintainer,omitempty" json:"maintainer,omitempty"`

	// Path and Artifact are filled during loading; relative to marketplace root.
	Path     string `yaml:"-" json:"path"`
	Artifact string `yaml:"-" json:"artifact"`
}

// SupportsTool reports whether the item is usable with the given tool ID.
// An empty list or the literal "all" means every tool.
func (it Item) SupportsTool(tool string) bool {
	if len(it.Tools) == 0 {
		return true
	}
	for _, t := range it.Tools {
		if t == "all" || t == tool {
			return true
		}
	}
	return false
}

// Marketplace is the top-level registry.yaml: identity of the marketplace.
type Marketplace struct {
	Schema      int    `yaml:"schema"`
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	Owner       string `yaml:"owner,omitempty"`
}

// IndexItem is the flattened entry written to index.yaml.
type IndexItem struct {
	ID       string   `yaml:"id" json:"id"`
	Kind     Kind     `yaml:"kind" json:"kind"`
	Version  string   `yaml:"version" json:"version"`
	Summary  string   `yaml:"summary" json:"summary"`
	Path     string   `yaml:"path" json:"path"`
	Artifact string   `yaml:"artifact" json:"artifact"`
	Tools    []string `yaml:"tools,omitempty" json:"tools,omitempty"`
	Tags     []string `yaml:"tags,omitempty" json:"tags,omitempty"`
}

// SupportsTool mirrors Item.SupportsTool for index entries.
func (it IndexItem) SupportsTool(tool string) bool {
	if len(it.Tools) == 0 {
		return true
	}
	for _, t := range it.Tools {
		if t == "all" || t == tool {
			return true
		}
	}
	return false
}

// Index is the generated index.yaml that the launcher consumes.
type Index struct {
	Schema   int            `yaml:"schema"`
	Name     string         `yaml:"name,omitempty"`
	Items    []IndexItem    `yaml:"items"`
	Channels []IndexChannel `yaml:"channels,omitempty"`
}

// Channel returns the named channel, if present.
func (idx Index) Channel(id string) (IndexChannel, bool) {
	for _, ch := range idx.Channels {
		if ch.ID == id {
			return ch, true
		}
	}
	return IndexChannel{}, false
}

// Item returns the named item, if present.
func (idx Index) Item(id string) (IndexItem, bool) {
	for _, it := range idx.Items {
		if it.ID == id {
			return it, true
		}
	}
	return IndexItem{}, false
}

var semverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

// Validate checks an item against the schema rules. dirName is the directory
// the marketplace.yaml was found in; it must equal the declared id.
func (it Item) Validate(dirName string) error {
	if it.Schema != 1 {
		return fmt.Errorf("item %q: unsupported schema %d (want 1)", dirName, it.Schema)
	}
	if !idPattern.MatchString(it.ID) || len(it.ID) > 64 {
		return fmt.Errorf("item %q: invalid id %q (lowercase alphanumeric with hyphens, max 64 chars)", dirName, it.ID)
	}
	if it.ID != dirName {
		return fmt.Errorf("item %q: id %q does not match directory name", dirName, it.ID)
	}
	switch it.Kind {
	case KindSkill, KindAgent, KindPlugin:
	default:
		return fmt.Errorf("item %q: invalid kind %q", it.ID, it.Kind)
	}
	if !semverPattern.MatchString(it.Version) {
		return fmt.Errorf("item %q: invalid version %q (want semver)", it.ID, it.Version)
	}
	if it.Summary == "" {
		return fmt.Errorf("item %q: summary is required", it.ID)
	}
	for _, tool := range it.Tools {
		if tool == "all" {
			continue
		}
		supports, ok := toolKindSupport[tool]
		if !ok {
			return fmt.Errorf("item %q: unknown tool %q", it.ID, tool)
		}
		if !supports[it.Kind] {
			return fmt.Errorf("item %q: tool %q does not support %s items", it.ID, tool, it.Kind)
		}
	}
	return nil
}
