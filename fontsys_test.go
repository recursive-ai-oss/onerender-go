package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

type fakeSystem struct {
	families map[string][]byte
	fallback []byte // covers U+2603
	asked    []string
	askedRn  []rune
}

func (s *fakeSystem) Family(name string) [][]byte {
	s.asked = append(s.asked, name)
	if b, ok := s.families[name]; ok {
		return [][]byte{b}
	}
	return nil
}

func (s *fakeSystem) Fallback(r rune) []byte {
	s.askedRn = append(s.askedRn, r)
	return s.fallback
}

func readFile(t *testing.T, parts ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// runFamily returns the family of the face the last glyph run of the first
// text node with the given text was shaped with.
func runFamily(t *testing.T, p *Page, text string) string {
	t.Helper()
	n := textNodeWith(t, p, text)
	fam := ""
	for _, fr := range p.fragIndex()[n] {
		for _, r := range fr.f.Runs {
			if r.Face != nil {
				fam = r.Face.Family
			}
		}
	}
	if fam == "" {
		t.Fatal("no shaped run")
	}
	return fam
}

func systemPage(t *testing.T, sys SystemFonts, src string) *Page {
	f := &Fonts{}
	if _, err := f.Add(readFile(t, "testdata", "fonts", "LiberationSans-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
	f.SetSystemFonts(sys)
	p := NewPage(Options{Width: 300, Height: 100, Fonts: f})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

func TestSystemFontsByFamilyAreAskedLazily(t *testing.T) {
	sys := &fakeSystem{families: map[string][]byte{"zzserif": readFile(t, "testdata", "fonts", "LiberationSerif-Regular.ttf")}}
	p := systemPage(t, sys, `<body style="font:16px zzserif, Liberation Sans">hello</body>`)
	if got := runFamily(t, p, "hello"); got != "liberation serif" {
		t.Fatalf("shaped with %q, want the system face", got)
	}
	if len(sys.asked) != 1 || sys.asked[0] != "zzserif" {
		t.Fatalf("provider asked for %q; Liberation Sans is registered and the generic keywords never reach it", sys.asked)
	}
	// a family a registered face carries is never asked
	sys.asked = nil
	systemPage(t, sys, `<body style="font:16px 'Liberation Sans'">hello</body>`)
	if len(sys.asked) != 0 {
		t.Fatalf("asked for registered family: %q", sys.asked)
	}
}

func TestSystemFontsFallbackByCodePoint(t *testing.T) {
	sys := &fakeSystem{fallback: readFile(t, "defaultfonts", "NotoSansSymbols2-Regular.ttf")}
	p := systemPage(t, sys, "<meta charset=utf-8><body style=\"font:16px Liberation Sans\">a<i>\u2603</i>b <i>\u2603</i> \u2603</body>")
	if got := runFamily(t, p, "\u2603"); got == "liberation sans" {
		t.Fatalf("snowman shaped with the primary face")
	}
	if len(sys.askedRn) != 1 || sys.askedRn[0] != 0x2603 {
		t.Fatalf("asked about %U; each uncovered character is asked once, covered ones never", sys.askedRn)
	}
	// ASCII is covered by the registered face and never reaches the provider
	for _, r := range sys.askedRn {
		if r < 0x100 {
			t.Fatalf("asked about %U", r)
		}
	}
}

func TestSystemFontsAskedAtMostOncePerCharacter(t *testing.T) {
	sys := &fakeSystem{} // has nothing
	src := "<meta charset=utf-8><body>"
	for i := 0; i < 50; i++ {
		src += "\u4e00\u4e01 "
	}
	systemPage(t, sys, src)
	if len(sys.askedRn) != 2 {
		t.Fatalf("asked %d times for two characters", len(sys.askedRn))
	}
}
