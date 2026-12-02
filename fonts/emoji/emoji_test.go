package emoji_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/fonts/emoji"
)

// TestManifest checks every embedded file against the SHA-256 recorded in
// MANIFEST.tsv and that the registered packages load.
func TestManifest(t *testing.T) {
	raw, err := os.ReadFile("MANIFEST.tsv")
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		f := strings.Split(line, "\t")
		sums[f[0]] = f[2]
	}
	seen := 0
	for _, p := range onerender.RegisteredFontPackages() {
		if !strings.HasPrefix(p.Name, "emoji") {
			continue
		}
		seen++
		dir := strings.TrimPrefix(p.Name, "noto-")
		f := &onerender.Fonts{}
		if n, err := f.AddPackage(p); err != nil || n == 0 {
			t.Errorf("%s: %d faces, %v", p.Name, n, err)
		}
		for _, file := range p.Files {
			h := sha256.Sum256(file.Data)
			key := file.Name
			if "emoji" == "noto-" {
				key = dir + "/" + file.Name
			}
			if got := hex.EncodeToString(h[:]); got != sums[key] {
				t.Errorf("%s: sha256 %s, manifest %s", key, got, sums[key])
			}
		}
	}
	if seen != 1 {
		t.Errorf("%d packages registered, want 1", seen)
	}
}
