package noto_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/fonts/noto"
	_ "recursiveai.org/go/onerender/fonts/noto/arabic"
	_ "recursiveai.org/go/onerender/fonts/noto/armenian"
	_ "recursiveai.org/go/onerender/fonts/noto/balinese"
	_ "recursiveai.org/go/onerender/fonts/noto/bengali"
	_ "recursiveai.org/go/onerender/fonts/noto/cherokee"
	_ "recursiveai.org/go/onerender/fonts/noto/devanagari"
	_ "recursiveai.org/go/onerender/fonts/noto/ethiopic"
	_ "recursiveai.org/go/onerender/fonts/noto/georgian"
	_ "recursiveai.org/go/onerender/fonts/noto/gujarati"
	_ "recursiveai.org/go/onerender/fonts/noto/gurmukhi"
	_ "recursiveai.org/go/onerender/fonts/noto/hebrew"
	_ "recursiveai.org/go/onerender/fonts/noto/javanese"
	_ "recursiveai.org/go/onerender/fonts/noto/kannada"
	_ "recursiveai.org/go/onerender/fonts/noto/khmer"
	_ "recursiveai.org/go/onerender/fonts/noto/lao"
	_ "recursiveai.org/go/onerender/fonts/noto/malayalam"
	_ "recursiveai.org/go/onerender/fonts/noto/math"
	_ "recursiveai.org/go/onerender/fonts/noto/mongolian"
	_ "recursiveai.org/go/onerender/fonts/noto/myanmar"
	_ "recursiveai.org/go/onerender/fonts/noto/nko"
	_ "recursiveai.org/go/onerender/fonts/noto/oriya"
	_ "recursiveai.org/go/onerender/fonts/noto/sinhala"
	_ "recursiveai.org/go/onerender/fonts/noto/symbols"
	_ "recursiveai.org/go/onerender/fonts/noto/syriac"
	_ "recursiveai.org/go/onerender/fonts/noto/tamil"
	_ "recursiveai.org/go/onerender/fonts/noto/telugu"
	_ "recursiveai.org/go/onerender/fonts/noto/thaana"
	_ "recursiveai.org/go/onerender/fonts/noto/thai"
	_ "recursiveai.org/go/onerender/fonts/noto/tibetan"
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
		if !strings.HasPrefix(p.Name, "noto-") {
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
			if "noto-" == "noto-" {
				key = dir + "/" + file.Name
			}
			if got := hex.EncodeToString(h[:]); got != sums[key] {
				t.Errorf("%s: sha256 %s, manifest %s", key, got, sums[key])
			}
		}
	}
	if seen != 29 {
		t.Errorf("%d packages registered, want 29", seen)
	}
}

// Packages lists every script once, in name order, and agrees with the
// registry that importing the module fills.
func TestPackages(t *testing.T) {
	pk := noto.Packages()
	if len(pk) != 29 {
		t.Fatalf("%d packages, want 29", len(pk))
	}
	reg := map[string]bool{}
	for _, p := range onerender.RegisteredFontPackages() {
		reg[p.Name] = true
	}
	for i, p := range pk {
		if !strings.HasPrefix(p.Name, "noto-") || !reg[p.Name] {
			t.Errorf("%s is not a registered noto package", p.Name)
		}
		if i > 0 && pk[i-1].Name >= p.Name {
			t.Errorf("%s after %s: not in name order", p.Name, pk[i-1].Name)
		}
	}
	f := onerender.NewFonts(pk...)
	if f == nil {
		t.Fatal("NewFonts returned nil")
	}
}
