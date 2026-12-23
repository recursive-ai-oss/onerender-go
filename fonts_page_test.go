package onerender

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onehtml"
)

// The set a page hands out shows text on another page in the page's web fonts,
// with their descriptors.
func TestPageFontsCarriesWebFaces(t *testing.T) {
	file := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "fonts", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	host := loadTestFonts(t)
	p := NewPage(Options{Width: 400, Height: 300, Fonts: host, Resources: func(u string) ([]byte, bool) {
		switch u {
		case "ahem.ttf":
			return file("Ahem.ttf"), true
		case "mono.ttf":
			return file("LiberationMono-Regular.ttf"), true
		}
		return nil, false
	}})
	// One family of two faces split by unicode-range, a second one nothing
	// uses, and one that takes the name of a font of the host's.
	if err := loadHTML(p, `<style>
		@font-face{font-family:Web;src:url(ahem.ttf);unicode-range:U+41}
		@font-face{font-family:Web;src:url(mono.ttf);unicode-range:U+42}
		@font-face{font-family:Later;src:url(ahem.ttf)}
		@font-face{font-family:"Liberation Serif";src:url(ahem.ttf)}
		</style><p style="font:20px Web">AB</p><p style="font:20px 'Liberation Serif'">x</p>`); err != nil {
		t.Fatal(err)
	}
	width := func(fonts *Fonts, family, text string) float64 {
		c := NewPage(Options{Width: 400, Height: 300, Fonts: fonts})
		if err := loadHTML(c, `<span id=s style="font:20px `+family+`">`+text+`</span>`); err != nil {
			t.Fatal(err)
		}
		r, _ := c.BoundingClientRect(byID(t, c, "s"))
		return r.W
	}
	set := p.Fonts()
	for _, c := range []struct {
		family, text string
		want         float64
	}{
		{"Web", "A", 20}, {"Web", "B", 12}, {"Web", "AB", 32}, {"'Liberation Serif'", "xx", 40},
	} {
		if got := width(set, c.family, c.text); got < c.want-0.1 || got > c.want+0.1 {
			t.Errorf("%s %q: width %v, want %v", c.family, c.text, got, c.want)
		}
		// A page given a page's set hands the faces on.
		c2 := NewPage(Options{Width: 400, Height: 300, Fonts: set})
		if err := loadHTML(c2, `x`); err != nil {
			t.Fatal(err)
		}
		if got := width(c2.Fonts(), c.family, c.text); got < c.want-0.1 || got > c.want+0.1 {
			t.Errorf("%s %q through a second set: width %v, want %v", c.family, c.text, got, c.want)
		}
	}
	if got := width(set, "Later", "AB"); got == 40 {
		t.Errorf("a face that was not loaded is in the set")
	}
	p.LoadDocumentFonts("Later", "A")
	if got := width(p.Fonts(), "Later", "AB"); got != 40 {
		t.Errorf("a face loaded later: width %v, want 40", got)
	}
	// The host's set is as it was.
	if got := width(host, "'Liberation Serif'", "xx"); got == 40 {
		t.Errorf("the page's faces leaked into Options.Fonts")
	}
}

func loadHTML(p *Page, html string) error {
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		return err
	}
	return p.LoadDocument(doc)
}
