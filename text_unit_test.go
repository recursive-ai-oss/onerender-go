package onerender

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onehtml"
)

// A combining mark has no advance when its face has a glyph for it, or when
// another font of the chain has one; a mark no font has keeps the width of its
// missing-glyph box.
func TestZeroMarkAdvances(t *testing.T) {
	ps := []byte("a\u0308")
	mk := func(markGlyph uint16) *piece {
		return &piece{s: 0, e: len(ps), glyphs: []uint16{5, markGlyph}, adv: []float64{10, 7}, cl: []int32{0, 0}}
	}
	yes := func(rune) bool { return true }
	no := func(rune) bool { return false }
	for _, c := range []struct {
		name  string
		glyph uint16
		has   func(rune) bool
		want  float64
	}{
		{"face has the mark", 9, no, 0},
		{"a later font has it", 0, yes, 0},
		{"no font has it", 0, no, 7},
	} {
		p := mk(c.glyph)
		zeroMarkAdvances(p, ps, c.has)
		if p.adv[0] != 10 || p.adv[1] != c.want {
			t.Errorf("%s: advances %v, want [10 %v]", c.name, p.adv, c.want)
		}
	}
	// A cluster that holds a base letter beside the mark is not all marks and
	// keeps its advances.
	p := &piece{s: 0, e: 3, glyphs: []uint16{5, 6}, adv: []float64{10, 7}, cl: []int32{0, 0}}
	zeroMarkAdvances(p, []byte("ab\u0308"), yes)
	if p.adv[1] != 7 {
		t.Errorf("a base letter in the cluster: %v", p.adv)
	}
}

// A glyph that spans the cut belongs to the element it starts in; the next
// element holds a blank glyph with no advance.
func TestSlicePiece(t *testing.T) {
	face := loadTestFonts(t).faces[0]
	lig := func() *piece {
		p := &piece{s: 0, e: 3, face: face, size: 10, glyphs: []uint16{40, 41}, adv: []float64{9, 4}, cl: []int32{0, 2}}
		buildCuts(p)
		return p
	}
	first := slicePiece(lig(), 0, 1)
	if first == nil || len(first.glyphs) != 1 || first.adv[0] != 9 || first.glyphs[0] != 40 {
		t.Fatalf("first element: %+v", first)
	}
	rest := slicePiece(lig(), 1, 3)
	if rest == nil || len(rest.glyphs) != 2 || rest.adv[0] != 0 || rest.cl[0] != 1 || rest.adv[1] != 4 {
		t.Fatalf("rest: %+v", rest)
	}
	// Two glyphs of one cluster cannot be cut apart.
	two := &piece{s: 0, e: 2, face: face, size: 10, glyphs: []uint16{1, 2}, adv: []float64{3, 3}, cl: []int32{0, 0}}
	if slicePiece(two, 0, 1) != nil {
		t.Error("a cluster of two glyphs was cut")
	}
	if p := lig(); slicePiece(p, -1, 9) != p {
		t.Error("a cut that holds the whole piece returns it")
	}
}

func TestCJKRegion(t *testing.T) {
	for in, want := range map[string]string{
		"ja": "jp", "ja-JP": "jp", "JA": "jp", "ko": "kr", "ko-KR": "kr",
		"zh": "sc", "zh-CN": "sc", "zh-Hans": "sc", "zh-TW": "tc", "zh-Hant": "tc",
		"zh-HK": "hk", "zh-MO": "hk", "en": "", "": "", "j": "", "jaz": "", "ko1": "",
	} {
		if got := cjkRegion(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestObliqueRank(t *testing.T) {
	// An exact range first; a wanted angle of 11 degrees or more prefers
	// steeper faces, a smaller one prefers shallower faces (CSS Fonts 4 section 5.2).
	if obliqueRank(0, 20, 14) != [2]float64{0, 0} {
		t.Error("inside the range")
	}
	if a, b := obliqueRank(20, 30, 14), obliqueRank(0, 5, 14); !(a[0] < b[0]) {
		t.Errorf("steeper first for 14deg: %v %v", a, b)
	}
	if a, b := obliqueRank(0, 5, 10), obliqueRank(20, 30, 10); !(a[0] < b[0]) {
		t.Errorf("shallower first for 10deg: %v %v", a, b)
	}
	if a, b := obliqueRank(20, 30, 14), obliqueRank(40, 50, 14); !(a[1] < b[1]) {
		t.Errorf("nearest first: %v %v", a, b)
	}
}

func TestHasExChUnit(t *testing.T) {
	for in, want := range map[string]bool{
		"2ex": true, "10ch": true, "1.5cap": true, "3rlh": true, "calc(2ic + 1px)": true,
		"10px": false, "50%": false, "red": false, "a2ex": false, "": false, "var(--x1ch)": false,
	} {
		if got := hasExChUnit(in); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

// Font-relative units read the element's own font (CSS Values 4 section 6.1.1)
// and the root's for the r-prefixed ones.
func TestFontRelativeUnits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="font:20px 'Liberation Sans';width:10ch"></div>
<div id=b style="font:20px 'Liberation Sans';line-height:30px;width:2lh"></div>
<div id=c style="font:20px 'Liberation Sans';width:1rlh"></div></body>`, 600, 400)
	if w := rectOf(t, p, "a").W; w < 110 || w > 112.5 {
		t.Errorf("10ch = %v, want about 111.2 (ten digit widths)", w)
	}
	if w := rectOf(t, p, "b").W; !near(w, 60) {
		t.Errorf("2lh = %v, want 60", w)
	}
	if w := rectOf(t, p, "c").W; w < 10 || w > 40 {
		t.Errorf("1rlh = %v, want one root line height", w)
	}
}

// text-autospace adds an eighth of the font size between an ideograph and a
// neighbouring letter or numeral, and only when asked for (CSS Text 4 section 8.3).
func TestTextAutospace(t *testing.T) {
	width := func(css string) float64 {
		p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px 'Liberation Sans'"><span id=a style="`+css+`">日a日1日日</span></body>`, 600, 400)
		return rectOf(t, p, "a").W
	}
	base := width("text-autospace:no-autospace")
	if w := width(""); !near(w, base) {
		t.Errorf("initial value spaces text: %v vs %v", w, base)
	}
	if w := width("text-autospace:ideograph-alpha"); !near(w-base, 2*2) {
		t.Errorf("ideograph-alpha added %v, want 4 (two boundaries of 2px)", w-base)
	}
	if w := width("text-autospace:ideograph-numeric"); !near(w-base, 2*2) {
		t.Errorf("ideograph-numeric added %v, want 4", w-base)
	}
	if w := width("text-autospace:normal"); !near(w-base, 4*2) {
		t.Errorf("normal added %v, want 8", w-base)
	}
	if parseTextAutospace("auto") != AutospaceIdeographAlpha|AutospaceIdeographNumeric || parseTextAutospace("bogus") != 0 {
		t.Error("keyword parsing")
	}
}

// A language that names a CJK family sets its standard font for text whose
// family list names nothing installed, so the face of that language is used.
func TestLangSelectsRegionalFace(t *testing.T) {
	fonts, src := langFonts(t)
	width := func(lang string) float64 {
		p := NewPage(Options{Width: 600, Height: 200, Fonts: fonts})
		if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><span id=a lang="`+lang+`" style="font:20px NoSuchFamily">AAAA</span></body>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		return rectOf(t, p, "a").W
	}
	_ = src
	en, ko := width("en"), width("ko-KR")
	if near(en, ko) {
		t.Errorf("lang=ko used the same face as lang=en: %v", en)
	}
}

// Changing lang after layout restyles and relays out like a fresh load.
func TestLangChangeIncremental(t *testing.T) {
	fonts, _ := langFonts(t)
	src := `<body style="font:20px NoSuchFamily"><p lang="en">AAAA 日本</p><p>BBBB</p></body>`
	for _, to := range []string{"ko", "ja", "zh-TW", "en"} {
		d := editDiffFonts(t, fonts, src, func(ed *onehtml.Editor, doc *onehtml.Document) {
			_ = ed.SetAttribute(nodeAt(doc, []int{1, 0}), "lang", to)
		})
		if d != "" {
			t.Fatalf("lang=%s: %s", to, d)
		}
	}
	d := editDiffFonts(t, fonts, src, func(ed *onehtml.Editor, doc *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(doc, []int{1}), "lang", "ko")
	})
	if d != "" {
		t.Fatalf("lang on body: %s", d)
	}
}

// langFonts registers Liberation Sans and, under the name of the Korean
// regional CJK family, the monospace face, so the language changes widths.
func langFonts(t *testing.T) (*Fonts, string) {
	t.Helper()
	read := func(n string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	f := &Fonts{}
	if _, err := f.Add(read("LiberationSans-Regular")); err != nil {
		t.Fatal(err)
	}
	if err := f.AddFace(read("LiberationMono-Regular"), FaceOptions{Family: "Noto Sans CJK KR"}); err != nil {
		t.Fatal(err)
	}
	return f, ""
}

// The initial font-family is the standard font, so under a language that has
// its own standard font text with no font-family set uses that font too.
func TestLangSelectsRegionalFaceForInitialFamily(t *testing.T) {
	read := func(n string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	fonts := &Fonts{}
	if _, err := fonts.Add(read("LiberationSerif-Regular")); err != nil {
		t.Fatal(err)
	}
	if err := fonts.AddFace(read("LiberationMono-Regular"), FaceOptions{Family: "Noto Sans CJK KR"}); err != nil {
		t.Fatal(err)
	}
	width := func(lang string) float64 {
		p := NewPage(Options{Width: 600, Height: 200, Fonts: fonts})
		if err := p.LoadDocument(parseHTML(t, `<body style="margin:0;font-size:20px"><span id=a lang="`+lang+`">AAAA</span></body>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		return rectOf(t, p, "a").W
	}
	if en, ko := width("en"), width("ko-KR"); near(en, ko) {
		t.Errorf("lang=ko used the same face as lang=en: %v", en)
	}
}
