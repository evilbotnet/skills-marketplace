package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Channel is a curated, subscribable category defined in
// channels/<id>.yaml. Membership is the union of the explicit items list
// and items carrying any of IncludeTags.
type Channel struct {
	Schema      int      `yaml:"schema"`
	ID          string   `yaml:"id"`
	Description string   `yaml:"description"`
	Items       []string `yaml:"items,omitempty"`
	IncludeTags []string `yaml:"include_tags,omitempty"`
	ProfileHint string   `yaml:"profile_hint,omitempty"`
}

// IndexChannel is the resolved form written to index.yaml: membership is
// flattened so subscribers never re-evaluate tag rules.
type IndexChannel struct {
	ID          string   `yaml:"id" json:"id"`
	Description string   `yaml:"description" json:"description"`
	Items       []string `yaml:"items" json:"items"`
	ProfileHint string   `yaml:"profile_hint,omitempty" json:"profile_hint,omitempty"`
}

// LoadChannels parses channels/*.yaml and resolves membership against the
// loaded items, validating every reference.
func LoadChannels(root string, items []Item) ([]IndexChannel, error) {
	dir := filepath.Join(root, "channels")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}

	var channels []IndexChannel
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var ch Channel
		if err := yaml.Unmarshal(data, &ch); err != nil {
			return nil, fmt.Errorf("channel %s: %w", e.Name(), err)
		}
		wantID := strings.TrimSuffix(e.Name(), ".yaml")
		if ch.Schema != 1 {
			return nil, fmt.Errorf("channel %q: unsupported schema %d (want 1)", wantID, ch.Schema)
		}
		if ch.ID != wantID || !idPattern.MatchString(ch.ID) {
			return nil, fmt.Errorf("channel %q: id %q must match the filename and be lowercase-hyphenated", wantID, ch.ID)
		}
		if ch.Description == "" {
			return nil, fmt.Errorf("channel %q: description is required", ch.ID)
		}
		if len(ch.Items) == 0 && len(ch.IncludeTags) == 0 {
			return nil, fmt.Errorf("channel %q: needs items or include_tags", ch.ID)
		}

		members := map[string]bool{}
		for _, id := range ch.Items {
			if _, ok := byID[id]; !ok {
				return nil, fmt.Errorf("channel %q references unknown item %q", ch.ID, id)
			}
			members[id] = true
		}
		for _, tag := range ch.IncludeTags {
			for _, it := range items {
				for _, t := range it.Tags {
					if t == tag {
						members[it.ID] = true
					}
				}
			}
		}
		resolved := make([]string, 0, len(members))
		for id := range members {
			resolved = append(resolved, id)
		}
		sort.Strings(resolved)
		channels = append(channels, IndexChannel{
			ID:          ch.ID,
			Description: ch.Description,
			Items:       resolved,
			ProfileHint: ch.ProfileHint,
		})
	}
	sort.Slice(channels, func(i, j int) bool { return channels[i].ID < channels[j].ID })
	return channels, nil
}
