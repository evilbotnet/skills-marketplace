package configedit

import (
	"encoding/json"
	"strings"
	"testing"
)

const userTOML = `# my precious comments
model = "gpt-4o"

[mcp_servers.context7]
command = "npx"
`

func TestUpsertTOMLBlockPreservesUserContent(t *testing.T) {
	block := "[model_providers.quiver_test]\nbase_url = \"http://x\""
	out, err := UpsertTOMLBlock([]byte(userTOML), "profile-test", block)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.HasPrefix(got, userTOML) {
		t.Errorf("user content was altered:\n%s", got)
	}
	if !strings.Contains(got, "quiver_test") || !strings.Contains(got, ">>> quiver:profile-test >>>") {
		t.Errorf("managed block missing:\n%s", got)
	}
}

func TestUpsertTOMLBlockIdempotent(t *testing.T) {
	block := "[model_providers.quiver_test]\nbase_url = \"http://x\""
	once, err := UpsertTOMLBlock([]byte(userTOML), "profile-test", block)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := UpsertTOMLBlock(once, "profile-test", block)
	if err != nil {
		t.Fatal(err)
	}
	if string(once) != string(twice) {
		t.Errorf("not idempotent:\nfirst:\n%s\nsecond:\n%s", once, twice)
	}
}

func TestUpsertTOMLBlockReplacesOnlyItsBlock(t *testing.T) {
	a1, _ := UpsertTOMLBlock([]byte(userTOML), "profile-a", "a = 1")
	both, _ := UpsertTOMLBlock(a1, "profile-b", "b = 1")
	updated, err := UpsertTOMLBlock(both, "profile-a", "a = 2")
	if err != nil {
		t.Fatal(err)
	}
	got := string(updated)
	if !strings.Contains(got, "a = 2") || strings.Contains(got, "a = 1") {
		t.Errorf("block a not replaced:\n%s", got)
	}
	if !strings.Contains(got, "b = 1") {
		t.Errorf("block b was clobbered:\n%s", got)
	}
	if !strings.HasPrefix(got, userTOML) {
		t.Errorf("user content altered:\n%s", got)
	}
}

func TestUpsertTOMLBlockEmptyFile(t *testing.T) {
	out, err := UpsertTOMLBlock(nil, "x", "k = 1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "k = 1") {
		t.Errorf("block missing from empty-file result: %s", out)
	}
}

func TestUpsertJSONKeyPreservesSiblings(t *testing.T) {
	existing := []byte(`{
  "providers": {
    "anthropic": {"baseUrl": "https://api.anthropic.com"}
  },
  "userSetting": true
}`)
	out, err := UpsertJSONKey(existing, []string{"providers", "quiver-test"}, map[string]any{"baseUrl": "http://x"})
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["userSetting"] != true {
		t.Error("sibling top-level key lost")
	}
	providers := doc["providers"].(map[string]any)
	if _, ok := providers["anthropic"]; !ok {
		t.Error("sibling provider lost")
	}
	added := providers["quiver-test"].(map[string]any)
	if added["baseUrl"] != "http://x" {
		t.Errorf("added value wrong: %v", added)
	}
}

func TestUpsertJSONKeyIdempotent(t *testing.T) {
	val := map[string]any{"baseUrl": "http://x", "models": []map[string]any{{"id": "m"}}}
	once, err := UpsertJSONKey(nil, []string{"providers", "p"}, val)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := UpsertJSONKey(once, []string{"providers", "p"}, val)
	if err != nil {
		t.Fatal(err)
	}
	if string(once) != string(twice) {
		t.Errorf("not idempotent:\n%s\nvs\n%s", once, twice)
	}
}

func TestUpsertJSONKeyRejectsNonObject(t *testing.T) {
	if _, err := UpsertJSONKey([]byte(`[1,2]`), []string{"a"}, 1); err == nil {
		t.Error("expected error for non-object JSON")
	}
}
