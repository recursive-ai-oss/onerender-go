package onerender

import "testing"

// A gradient with a word that is no angle, colour or position is invalid.
func TestGradientRejectsUnknownUnit(t *testing.T) {
	for _, v := range []string{"linear-gradient(90degree, red, red)", "linear-gradient(red 10px 20px 30px)", "linear-gradient(red, 10%)"} {
		if _, ok := parseGradient(v, Color{}); ok {
			t.Errorf("%s parsed", v)
		}
	}
	for _, v := range []string{"linear-gradient(90deg, red, blue)", "linear-gradient(transparent)", "linear-gradient(red, 30%, blue)"} {
		if _, ok := parseGradient(v, Color{}); !ok {
			t.Errorf("%s rejected", v)
		}
	}
}

// Lightness at the end of its range paints white or black whatever the chroma.
func TestExtremeLightnessColours(t *testing.T) {
	for in, want := range map[string]float32{"lch(100% 110 60)": 1, "lch(0% 110 60)": 0, "oklch(0% 1.1 60)": 0} {
		c, ok := cssColor(in, Color{})
		if !ok || c.R != want || c.G != want || c.B != want {
			t.Errorf("%s = %v, want grey %v", in, c, want)
		}
	}
}

// vi and vb in font-size follow the element's own writing mode.
func TestFontSizeViVbOwnWritingMode(t *testing.T) {
	p := newTestPage(t, `<style>#a{writing-mode:vertical-lr;font-size:1vi}</style><div id=a></div>`, 800, 600)
	n := byIDNoFail(p, "a")
	if got := p.Tree().Style(n).FontSize; got != 6 {
		t.Errorf("font-size = %v, want 6 (1vh)", got)
	}
}

// A negative calc() weight in additive-symbols clamps to zero.
func TestAdditiveCalcClamps(t *testing.T) {
	if _, ok := parseAdditiveSymbols("1 'I', calc(-1) 'X'"); !ok {
		t.Error("calc(-1) weight rejected")
	}
	if _, ok := parseAdditiveSymbols("1 'I', -1 'X'"); ok {
		t.Error("literal -1 weight accepted")
	}
}

// A stylesheet linked by a data: address loads without a resolver.
func TestDataURLStylesheetLinks(t *testing.T) {
	p := newTestPage(t, `<link rel=stylesheet href="data:text/css,%23a{width:77px}"><div id=a></div>`, 800, 600)
	if r, _ := p.BoundingClientRect(byIDNoFail(p, "a")); r.W != 77 {
		t.Errorf("width = %v, want 77", r.W)
	}
}

// Two regional indicators are one letter.
func TestFirstLetterFlag(t *testing.T) {
	if n := firstLetterLen([]byte("\U0001F1EC\U0001F1E7 UK"), ""); n != 8 {
		t.Errorf("flag letter length %d, want 8", n)
	}
}

// Angle units are case-insensitive, and a stop position in a relative unit or
// an unreducible calc() keeps the gradient valid.
func TestGradientLenientPositions(t *testing.T) {
	for _, s := range []string{
		"linear-gradient(90DeG, green, green)",
		"repeating-radial-gradient(blue, blue .2em, blue .4em)",
		"conic-gradient(in hsl, lime 0 calc(Infinity * 0%))",
		"conic-gradient(in srgb, lime calc(Infinity * -1%) 100%)",
	} {
		if _, ok := parseGradient(s, Color{}); !ok {
			t.Errorf("%s rejected", s)
		}
	}
	if _, ok := parseGradient("linear-gradient(red 10xyz, blue)", Color{}); ok {
		t.Error("unknown unit accepted")
	}
}

// Lightness within a hundredth of a percent of either end paints as the end.
func TestAlmostExtremeLightness(t *testing.T) {
	a, _ := cssColorIn("oklab(0.0001% 0.15 0.15)", Color{}, false)
	b, _ := cssColorIn("oklab(0 0.15 0.15)", Color{}, false)
	if a != b {
		t.Errorf("near-zero lightness %v, want %v", a, b)
	}
}
