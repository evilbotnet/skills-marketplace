// Package configedit performs safe, additive edits to user-owned tool
// config files. TOML edits use managed text blocks so the user's own
// content (including comments and formatting) is preserved byte-for-byte;
// JSON edits merge a single namespaced key. Callers back up files before
// applying (see internal/launch).
package configedit

import (
	"encoding/json"
	"fmt"
	"strings"
)

// managed block markers; the label distinguishes independent blocks.
func blockStart(label string) string { return "# >>> quiver:" + label + " >>>" }
func blockEnd(label string) string   { return "# <<< quiver:" + label + " <<<" }

// UpsertTOMLBlock returns the file contents with a managed block for
// label replaced (or appended). Everything outside the block is untouched.
// Re-applying the same block is a no-op.
func UpsertTOMLBlock(existing []byte, label, block string) ([]byte, error) {
	start := blockStart(label)
	end := blockEnd(label)
	rendered := start + "\n" + strings.TrimRight(block, "\n") + "\n" + end + "\n"

	content := string(existing)
	if i := strings.Index(content, start); i >= 0 {
		j := strings.Index(content[i:], end)
		if j < 0 {
			return nil, fmt.Errorf("config has unterminated quiver block %q — fix it manually", label)
		}
		j = i + j + len(end)
		// consume one trailing newline of the old block
		if j < len(content) && content[j] == '\n' {
			j++
		}
		return []byte(content[:i] + rendered + content[j:]), nil
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if content != "" {
		content += "\n"
	}
	return []byte(content + rendered), nil
}

// UpsertJSONKey merges value at the given key path into a JSON object
// document, creating intermediate objects as needed. Only the addressed
// key is replaced; sibling keys are preserved. nil/empty input is treated
// as an empty object.
func UpsertJSONKey(existing []byte, path []string, value any) ([]byte, error) {
	root := map[string]any{}
	trimmed := strings.TrimSpace(string(existing))
	if trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
			return nil, fmt.Errorf("existing file is not a JSON object: %w", err)
		}
	}
	node := root
	for _, key := range path[:len(path)-1] {
		child, ok := node[key].(map[string]any)
		if !ok {
			child = map[string]any{}
			node[key] = child
		}
		node = child
	}
	// round-trip the value through JSON so it becomes plain maps/slices
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var plain any
	if err := json.Unmarshal(raw, &plain); err != nil {
		return nil, err
	}
	node[path[len(path)-1]] = plain

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
