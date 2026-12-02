package main

import (
	"encoding/json"
	"os"
	"testing"

	"projectb/links"
)

// The binary and the release tool must agree on the project and the manifest URL.
func TestReleaseConstantsMatchTheRepo(t *testing.T) {
	b, err := os.ReadFile("../../../amarit.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Project    string `json:"project"`
		Releases   string `json:"releases"`
		AutoUpdate bool   `json:"auto_update"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Project != releaseProject || cfg.Releases != links.Releases || cfg.AutoUpdate != releaseAutoUpdate {
		t.Fatalf("amarit.json says %s %s %v; the binary says %s %s %v", cfg.Project, cfg.Releases, cfg.AutoUpdate, releaseProject, links.Releases, releaseAutoUpdate)
	}
}
