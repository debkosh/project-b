package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The key the Mac binary pins for its updates (update_darwin.go) must be the one the build
// Mac signs with. Only the Mac's update pins one.
func TestThePinnedKeyIsTheBuildMacs(t *testing.T) {
	// The key folder, as tools/keys.sh finds it.
	keys := filepath.Join("..", "..", "..", ".keys")
	if kosh := os.Getenv("KEYKOSH_ROOT"); kosh != "" {
		keys = filepath.Join(kosh, "project-b")
	}
	sha1, err := os.ReadFile(filepath.Join(keys, "identity.sha1"))
	if err != nil {
		t.Skip("no signing key here")
	}
	if got := strings.TrimSpace(string(sha1)); got != signingLeafSHA1 {
		t.Fatalf("the signing key is %s; the binary pins %s", got, signingLeafSHA1)
	}
}
