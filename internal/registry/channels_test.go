package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeChannel(t *testing.T, root, name, content string) {
	t.Helper()
	dir := filepath.Join(root, "channels")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testItems() []Item {
	return []Item{
		{ID: "alpha", Kind: KindSkill, Tags: []string{"go"}},
		{ID: "beta", Kind: KindSkill, Tags: []string{"go", "review"}},
		{ID: "gamma", Kind: KindAgent},
	}
}

func TestLoadChannelsResolvesMembership(t *testing.T) {
	root := t.TempDir()
	writeChannel(t, root, "go-kit.yaml", `
schema: 1
id: go-kit
description: Go things
items: [gamma]
include_tags: [go]
`)
	channels, err := LoadChannels(root, testItems())
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 1 {
		t.Fatalf("got %d channels", len(channels))
	}
	got := strings.Join(channels[0].Items, ",")
	if got != "alpha,beta,gamma" {
		t.Errorf("membership = %s, want alpha,beta,gamma (explicit + tag union, sorted)", got)
	}
}

func TestLoadChannelsValidation(t *testing.T) {
	cases := []struct {
		name, file, content, wantErr string
	}{
		{"unknown item", "c.yaml", "schema: 1\nid: c\ndescription: d\nitems: [nope]\n", "unknown item"},
		{"id mismatch", "c.yaml", "schema: 1\nid: other\ndescription: d\nitems: [alpha]\n", "must match the filename"},
		{"no description", "c.yaml", "schema: 1\nid: c\nitems: [alpha]\n", "description is required"},
		{"empty membership", "c.yaml", "schema: 1\nid: c\ndescription: d\n", "needs items or include_tags"},
		{"bad schema", "c.yaml", "schema: 9\nid: c\ndescription: d\nitems: [alpha]\n", "unsupported schema"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeChannel(t, root, tc.file, tc.content)
			_, err := LoadChannels(root, testItems())
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadChannelsNoneIsFine(t *testing.T) {
	channels, err := LoadChannels(t.TempDir(), testItems())
	if err != nil || channels != nil {
		t.Errorf("missing channels dir should be (nil, nil), got (%v, %v)", channels, err)
	}
}
