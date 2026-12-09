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

// Punctuation alone in its text joins the letter that follows it, and two
// regional indicators are one letter.
func TestFirstLetterPunctOnly(t *testing.T) {
	if !firstLetterPunctOnly([]byte("\"")) || firstLetterPunctOnly([]byte("\"T")) {
		t.Error("firstLetterPunctOnly wrong")
	}
	if n := firstLetterLen([]byte("\U0001F1EC\U0001F1E7 UK"), ""); n != 8 {
		t.Errorf("flag letter length %d, want 8", n)
	}
}
