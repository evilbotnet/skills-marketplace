package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoMarketplace points tests at the reference marketplace shipped in
// this repo, which doubles as the canonical fixture.
func repoMarketplace(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "marketplace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLoadItemsReferenceTree(t *testing.T) {
	items, err := LoadItems(repoMarketplace(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 9 {
		t.Fatalf("got %d items, want 9", len(items))
	}
	byID := map[string]Item{}
	for _, it := range items {
		byID[it.ID] = it
	}
	cr, ok := byID["code-review"]
	if !ok {
		t.Fatal("code-review not loaded")
	}
	if cr.Kind != KindSkill || cr.Artifact != "skills/code-review/skill" {
		t.Errorf("unexpected code-review item: %+v", cr)
	}
	if !cr.SupportsTool("pi") || cr.SupportsTool("nonexistent") {
		t.Error("SupportsTool wrong for explicit tool list")
	}
	cc := byID["conventional-commits"]
	if !cc.SupportsTool("anything") {
		t.Error(`tools: [all] should match any tool`)
	}
	if byID["test-writer"].Artifact != "agents/test-writer/agent.md" {
		t.Errorf("agent artifact = %q", byID["test-writer"].Artifact)
	}
}

func TestValidateRejectsBadItems(t *testing.T) {
	cases := []struct {
		name string
		item Item
		dir  string
		want string
	}{
		{"bad schema", Item{Schema: 2, ID: "x", Kind: KindSkill, Version: "1.0.0", Summary: "s"}, "x", "unsupported schema"},
		{"bad id", Item{Schema: 1, ID: "Bad_ID", Kind: KindSkill, Version: "1.0.0", Summary: "s"}, "Bad_ID", "invalid id"},
		{"id mismatch", Item{Schema: 1, ID: "a", Kind: KindSkill, Version: "1.0.0", Summary: "s"}, "b", "does not match directory"},
		{"bad kind", Item{Schema: 1, ID: "a", Kind: "widget", Version: "1.0.0", Summary: "s"}, "a", "invalid kind"},
		{"bad version", Item{Schema: 1, ID: "a", Kind: KindSkill, Version: "1.0", Summary: "s"}, "a", "invalid version"},
		{"no summary", Item{Schema: 1, ID: "a", Kind: KindSkill, Version: "1.0.0"}, "a", "summary is required"},
		{"unknown tool", Item{Schema: 1, ID: "a", Kind: KindSkill, Version: "1.0.0", Summary: "s", Tools: []string{"missing"}}, "a", "unknown tool"},
		{"codex agent", Item{Schema: 1, ID: "a", Kind: KindAgent, Version: "1.0.0", Summary: "s", Tools: []string{"codex"}}, "a", "tool \"codex\" does not support agent items"},
		{"opencode plugin", Item{Schema: 1, ID: "a", Kind: KindPlugin, Version: "1.0.0", Summary: "s", Tools: []string{"opencode"}}, "a", "tool \"opencode\" does not support plugin items"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.item.Validate(tc.dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Validate() = %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func TestGenerateAndCheck(t *testing.T) {
	// copy the reference tree into a temp dir so Generate can write
	src := repoMarketplace(t)
	dst := t.TempDir()
	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if err := Generate(dst); err != nil {
		t.Fatal(err)
	}
	if err := Check(dst); err != nil {
		t.Fatalf("Check right after Generate should pass: %v", err)
	}
	idx, err := LoadIndex(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Items) != 9 {
		t.Fatalf("index has %d items, want 9", len(idx.Items))
	}
	if len(idx.Channels) != 4 {
		t.Fatalf("index has %d channels, want 4", len(idx.Channels))
	}
	dev, ok := idx.Channel("development")
	if !ok || len(dev.Items) != 3 {
		t.Errorf("development channel = %+v", dev)
	}

	// stale index must fail Check
	if err := os.WriteFile(filepath.Join(dst, IndexFile), []byte("schema: 1\nitems: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Check(dst); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Errorf("Check on stale index = %v, want stale error", err)
	}

	// the claude marketplace json must list the plugin
	data, err := os.ReadFile(filepath.Join(dst, ".claude-plugin", "marketplace.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"git-helpers"`) {
		t.Error("marketplace.json missing git-helpers plugin entry")
	}
}

func TestCheckCurrentRepoIsFresh(t *testing.T) {
	// guards against committing a stale index in this repo
	if err := Check(repoMarketplace(t)); err != nil {
		t.Fatalf("repo marketplace index is stale: %v (run `quiver registry gen ./marketplace`)", err)
	}
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
