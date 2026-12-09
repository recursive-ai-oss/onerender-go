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
