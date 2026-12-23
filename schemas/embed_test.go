package schemas

import (
	"encoding/json"
	"testing"
)

// TestFSContainsRequiredSchemas guards the //go:embed *.json contract: the
// validator skips (and reports) any missing schema, so a fetch or packaging
// regression that drops a required schema must be caught here.
func TestFSContainsRequiredSchemas(t *testing.T) {
	required := []string{
		"common", "factory", "worker", "runner",
		"automation", "webhook", "import", "scorer",
	}
	for _, name := range required {
		data, err := FS.ReadFile(name + ".schema.json")
		if err != nil {
			t.Errorf("missing %s.schema.json: %v", name, err)
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Errorf("%s.schema.json is not valid JSON: %v", name, err)
		}
	}
}

// TestFSHasEmbedGoGuard is a compile-time companion: embed.go must keep the
// //go:embed directive in sync with this package's test expectations.
func TestFSIsNotEmpty(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("embedded FS is empty — //go:embed pattern matches nothing")
	}
}
