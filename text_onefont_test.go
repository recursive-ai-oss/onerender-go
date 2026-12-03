package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

// The default line break rules leave a Thai run whole; page layout adds the
// dictionary's word boundaries.
func TestLineBreakOpportunitiesHaveNoDictionary(t *testing.T) {
	thai := []rune("สวัสดีครับ")
	got := LineBreakOpportunities(thai)
	if len(got) != 1 || got[0] != len(thai) {
		t.Errorf("Thai run split by the default rules: %v", got)
	}
}

func TestThaiWrapsAtWords(t *testing.T) {
	// No Thai font is registered in the test set, so the glyphs are missing
	// boxes; the break opportunities still decide the lines.
	q := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px monospace"><div id=a style="width:60px;white-space:nowrap">สวัสดีครับ</div><div id=b style="width:60px">สวัสดีครับ</div></body>`, 400, 300)
	if rectOf(t, q, "b").H <= rectOf(t, q, "a").H {
		t.Error("a Thai run wider than its box did not wrap between words")
	}
}

func emojiTestFonts(t *testing.T) *Fonts {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("fonts", "emoji", "NotoColorEmoji_WindowsCompatible.ttf"))
	if err != nil {
		t.Skip("emoji font not available")
	}
	f := &Fonts{}
	for _, n := range []string{"LiberationSans-Regular"} {
		d, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Add(d); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.AddFace(b, FaceOptions{Family: "Noto Color Emoji"}); err != nil {
		t.Fatal(err)
	}
	return f
}

// An emoji sequence is one glyph wide: joiners stay inside it (they have no
// bidi level of their own) and the colour font takes the whole cluster.
func TestEmojiSequenceIsOneGlyph(t *testing.T) {
	f := emojiTestFonts(t)
	width := func(s string) float64 {
		p := NewPage(Options{Width: 600, Height: 200, Fonts: f})
		if err := p.LoadDocument(parseHTML(t, `<meta charset=utf-8><body style="margin:0;font:32px 'Liberation Sans'"><span id=a>`+s+`</span></body>`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		return rectOf(t, p, "a").W
	}
	one := width("\U0001F468")
	for name, s := range map[string]string{
		"family": "\U0001F468\u200d\U0001F469\u200d\U0001F467",
		"flag":   "\U0001F1EF\U0001F1F5",
		"tone":   "\U0001F44D\U0001F3FD",
	} {
		if w := width(s); w > one*1.01 {
			t.Errorf("%s sequence is %v wide, a single emoji %v", name, w, one)
		}
	}
}
