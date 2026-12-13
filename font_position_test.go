package onerender

import (
	"math"
	"testing"
)

// A font without subscript or superscript forms for a character gets
// synthesised ones: smaller glyphs moved off the baseline (CSS Fonts 4,
// font-variant-position).
func TestSyntheticSubAndSuper(t *testing.T) {
	w := func(style string) (float64, float64) {
		p := newTestPage(t, `<body style="margin:0;font:32px Ahem"><p style="margin:0" id=p><span id=s style="`+style+`">abcd</span></p>`, 400, 200)
		r := p.TextRects(p.Tree().FirstChild(byID(t, p, "s")))[0]
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		base := -1.0
		for i := 0; i < l.Len(); i++ {
			if rd := l.RunOf(i); rd != nil {
				_, _, ys, _ := l.GlyphsOf(i)
				base = rd.Origin[1]
				if len(ys) > 0 {
					base += ys[0]
				}
			}
		}
		return r.W, base
	}
	w0, y0 := w("")
	ws, ys := w("font-variant-position:sub")
	wu, yu := w("font-variant-position:super")
	if !(ws < w0*0.8 && wu < w0*0.8) {
		t.Errorf("widths: normal %v, sub %v, super %v", w0, ws, wu)
	}
	if wn, _ := w("font-variant-position:sub;font-synthesis-position:none"); wn != w0 {
		t.Errorf("font-synthesis-position: none still synthesised: width %v, want %v", wn, w0)
	}
	if !(ys > y0 && yu < y0) {
		t.Errorf("baselines: normal %v, sub %v, super %v", y0, ys, yu)
	}
}

// An empty string names a family like any other (CSS Fonts 4 section 4.1.1).
func TestFontFaceWithEmptyFamilyName(t *testing.T) {
	fonts := &Fonts{}
	if _, err := fonts.Add(readTestFont(t, "LiberationSans-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	p := pageWith(t, fonts, func(u string) ([]byte, bool) { return mono, u == "m.ttf" },
		`<style>@font-face{font-family:'';src:url(m.ttf)}</style><p style="font:20px ''"><span id=a>0000</span></p>`)
	if w := rectOf(t, p, "a").W; !near(w, 48.0078) {
		t.Errorf("text in the family named by an empty string is %v wide, want the mono face's 48", w)
	}
}

// An italic request on an upright face leans by the default oblique angle.
func TestSyntheticItalicAngle(t *testing.T) {
	ff := &FontFace{style: FontStyleNormal}
	_, slant := ff.synthesis(&Style{FontStyle: FontStyleItalic})
	if want := math.Tan(14 * math.Pi / 180); slant != want {
		t.Errorf("italic slant = %v, want %v", slant, want)
	}
}

// text-decoration-thickness: from-font takes the font's recommended
// underline thickness, not a tenth of the font size.
func TestDecorationThicknessFromFont(t *testing.T) {
	thick := func(v string) float64 {
		p := newTestPage(t, `<style>body{margin:0;font:100px "Liberation Sans"}</style><p style="margin:0;text-decoration:underline;text-decoration-thickness:`+v+`">HHH</p>`, 400, 200)
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemFillRect && it.Rect.H < 20 && it.Rect.W > 10 {
				return it.Rect.H
			}
		}
		t.Fatal("no underline")
		return 0
	}
	// Liberation Sans recommends 150/2048 of the em (7.32px at 100px, 7px
	// whole); auto is a tenth of the size.
	if a, f := thick("auto"), thick("from-font"); !near(a, 10) || !near(f, 7) {
		t.Errorf("auto %v, from-font %v thick, want 10 and 7", a, f)
	}
}

// Only ideographic text is shaped for the element's language.
func TestHasIdeographs(t *testing.T) {
	for s, want := range map[string]bool{"abc": false, "\u0995": false, "\u201d": false, "\u65e5": true, "a\u3042": true, "\ud55c": true, "": false} {
		if got := hasIdeographs(s); got != want {
			t.Errorf("hasIdeographs(%q) = %v", s, got)
		}
	}
}

// A font that has subscript forms for some characters only gets the whole run
// synthesised when one character lacks its form (CSS Fonts 4,
// font-variant-position); a run it fully covers keeps the font's own glyphs.
func TestPositionSynthesisForPartialFeature(t *testing.T) {
	fonts := &Fonts{}
	lato := readTestFont(t, "Lato-Medium.ttf")
	if _, err := fonts.Add(lato); err != nil {
		t.Fatal(err)
	}
	width := func(style, text string) float64 {
		p := pageWith(t, fonts, nil, `<body style="margin:0;font:32px Lato"><span id=s style="`+style+`">`+text+`</span>`)
		return rectOf(t, p, "s").W
	}
	for _, text := range []string{"subscript", "abc 3.14"} {
		normal, sub := width("", text), width("font-variant-position:sub", text)
		if sub > normal*0.8 {
			t.Errorf("%q: subscript run is %v wide beside %v: not synthesised", text, sub, normal)
		}
	}
	// Digits have their own subscript forms in the font: they are used as they are.
	if own, sub := width("font-feature-settings:'subs'", "0123"), width("font-variant-position:sub", "0123"); own != sub {
		t.Errorf("digits with font forms are %v wide, the font's own forms %v", sub, own)
	}
}
