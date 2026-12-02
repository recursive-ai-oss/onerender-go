package defaultfonts_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/defaultfonts"
)

func TestManifestAndRegistration(t *testing.T) {
	raw, err := os.ReadFile("MANIFEST.tsv")
	if err != nil {
		t.Fatal(err)
	}
	sums := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		f := strings.Split(line, "\t")
		sums[f[0]] = f[2]
	}
	fonts := onerender.NewRegisteredFonts()
	if fonts.Len() != 21 {
		t.Errorf("%d faces, want 21 (12 Liberation, 4 Carlito, 4 Caladea, 1 symbols)", fonts.Len())
	}
	for _, p := range []onerender.FontPackage{defaultfonts.Package(), defaultfonts.SymbolsPackage()} {
		for _, file := range p.Files {
			h := sha256.Sum256(file.Data)
			if got := hex.EncodeToString(h[:]); got != sums[file.Name] {
				t.Errorf("%s: sha256 %s, manifest %s", file.Name, got, sums[file.Name])
			}
		}
	}
}
