package onerender

import (
	"math"
	"os"
	"testing"
)

// font-synthesis-style: oblique-only slants an oblique request on an upright
// face but not an italic one (CSS Fonts 5 section 5.1.2).
func TestSynthesisObliqueOnly(t *testing.T) {
	ff := &FontFace{style: FontStyleNormal}
	if _, s := ff.synthesis(&Style{FontStyle: FontStyleItalic, FontSynthObliqueOnly: true}); s != 0 {
		t.Errorf("italic under oblique-only slants by %v", s)
	}
	if _, s := ff.synthesis(&Style{FontStyle: FontStyleOblique, FontObliqueAngle: 10, FontSynthObliqueOnly: true}); s != math.Tan(10*math.Pi/180) {
		t.Errorf("oblique under oblique-only slants by %v", s)
	}
}

// ui-serif is the platform's own serif face, not the default serif one.
func TestUISerifDiffersFromSerif(t *testing.T) {
	w := func(fam string) float64 {
		fonts := &Fonts{}
		for _, n := range []string{"LiberationSerif-Regular.ttf", "LiberationSans-Regular.ttf"} {
			if _, err := fonts.Add(readTestFont(t, n)); err != nil {
				t.Fatal(err)
			}
		}
		cal, err := os.ReadFile("defaultfonts/Caladea-Regular.ttf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fonts.Add(cal); err != nil {
			t.Fatal(err)
		}
		p := pageWith(t, fonts, nil, `<p style="font:20px `+fam+`"><span id=a>Hamburgefonstiv quick</span></p>`)
		return rectOf(t, p, "a").W
	}
	if a, b := w("serif"), w("ui-serif"); near(a, b) {
		t.Errorf("ui-serif and serif both %v wide", a)
	}
}

// The letter-spacing after the last letter of a line is not applied, so it is
// not part of the max-content width (CSS Text 4 section 8.2).
func TestLetterSpacingEndOfLineMaxContent(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><div id=a style="float:left;letter-spacing:10px">abcd</div>`, 600, 200)
	if w := rectOf(t, p, "a").W; !near(w, 110) {
		t.Errorf("shrink-to-fit width %v, want 4*20+3*10", w)
	}
}

// Justifying between letters keeps optional ligatures off, as letter-spacing
// does (CSS Text 3 section 8.2).
func TestJustifyCharsTurnsLigaturesOff(t *testing.T) {
	st := &Style{TextJustifyChars: true, TextAlign: TextAlignJustify}
	if !justifiesChars(st) {
		t.Fatal("inter-character justification not detected")
	}
	off := false
	for _, f := range fontFeatures(st, nil) {
		if f.Tag.String() == "liga" && f.Value == 0 {
			off = true
		}
	}
	if !off {
		t.Error("liga stays on")
	}
	if justifiesChars(&Style{TextJustifyChars: true}) {
		t.Error("start-aligned text counts as justified")
	}
}

// Under text-orientation: upright the kern feature of horizontal text does not
// apply; vertical kerning is vkrn (CSS Fonts 4 section 6.4).
func TestVerticalKerningFeatures(t *testing.T) {
	get := func(st *Style) map[string]uint32 {
		m := map[string]uint32{}
		for _, f := range fontFeatures(st, nil) {
			m[f.Tag.String()] = f.Value
		}
		return m
	}
	m := get(&Style{WritingMode: WritingModeVerticalRl, TextOrientation: TextOrientationUpright})
	if m["vkrn"] != 1 || m["kern"] != 0 {
		t.Errorf("upright vertical features %v", m)
	}
	m = get(&Style{WritingMode: WritingModeVerticalRl, FontNoKerning: true})
	if m["vkrn"] != 0 {
		t.Errorf("font-kerning: none leaves vkrn on: %v", m)
	}
}

// A preserved newline in its own span ends the line, so the spacing after the
// letter before it is trimmed as at any other end of line.
func TestLetterSpacingBeforePreservedNewline(t *testing.T) {
	w := func(inner string) float64 {
		p := newTestPage(t, `<body style="margin:0"><div id=a style="float:left;font:24px Ahem;white-space:pre-wrap;letter-spacing:10px">`+inner+`</div>`, 800, 600)
		return rectOf(t, p, "a").W
	}
	if a, b := w("<span>1. a</span><span>&#10;</span>"), w("1. a"); !near(a, b) || !near(a, 126) {
		t.Errorf("widths %v and %v, want 126", a, b)
	}
}

// An outside marker keeps the spacing after its last character; it separates
// the marker from the item's text.
func TestOutsideMarkerKeepsTrailingSpacing(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px Ahem"><ol style="margin:0;padding:0 0 0 100px"><li style="list-style:'XY';letter-spacing:10px">x</li></ol>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		if rd := l.RunOf(i); rd != nil {
			// Two letters and two spacings end at the item's left edge.
			if !near(rd.Origin[0], 40) {
				t.Errorf("marker starts at %v, want 40", rd.Origin[0])
			}
			return
		}
	}
	t.Fatal("no text painted")
}

// local() with a generic keyword names the whole family, so a bold request
// finds the family's bold face (CSS Fonts 4 section 2.1.1).
func TestLocalGenericOffersBoldFace(t *testing.T) {
	w := func(wt string) float64 {
		fonts := &Fonts{}
		for _, n := range []string{"LiberationSans-Regular.ttf", "LiberationSans-Bold.ttf"} {
			if _, err := fonts.Add(readTestFont(t, n)); err != nil {
				t.Fatal(err)
			}
		}
		p := pageWith(t, fonts, nil, `<style>@font-face{font-family:F;src:local(ui-sans-serif)}</style><p style="font:`+wt+` 30px F;font-synthesis:none"><span id=a>Hamburgefonstiv</span></p>`)
		return rectOf(t, p, "a").W
	}
	if r, b := w("normal"), w("bold"); near(r, b) {
		t.Errorf("bold and regular both %v wide", r)
	}
}
