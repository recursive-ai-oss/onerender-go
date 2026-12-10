package onerender

import (
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// benchEmojiFrame changes the background of a block holding 1,000 emoji
// glyphs and updates the display list: layout and paint of colour glyph runs
// on the styled tree, the steady state of an interactive host.
func benchEmojiFrame(b *testing.B, subset string, edit func(*Style)) {
	var sb strings.Builder
	sb.WriteString(`<meta charset=utf-8><body style="margin:0;font:24px/28px 'Emoji';width:1280px"><div id=e>`)
	for i := 0; i < 1000; i++ {
		sb.WriteString([]string{"😀", "👍", "❤️", "🇺🇸"}[i%4])
	}
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	p := NewPage(Options{Width: 1280, Height: 800, Fonts: colourFontSet(b, subset)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	paintFrame(b, p, l)
	runs := 0
	for i := 0; i < l.Len(); i++ {
		if l.RunOf(i) != nil {
			runs++
		}
	}
	if runs == 0 {
		b.Fatal("no glyph runs")
	}
	tr := p.Tree()
	e := byID(b, p, "e")
	a := *tr.Style(e)
	c := a
	edit(&c)
	styles := [2]*Style{&a, &c}
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(e, styles[i])
		paintFrame(b, p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(e, styles[i])
		paintFrame(b, p, l)
	}
}

func BenchmarkFrameEmojiCOLR(b *testing.B)   { benchEmojiFrame(b, "COLRv1", recolour) }
func BenchmarkFrameEmojiBitmap(b *testing.B) { benchEmojiFrame(b, "CBDT", recolour) }

// BenchmarkFrameEmojiRelayout changes what paint reads and layout does not
// need (opacity), but the box is laid out again.
func BenchmarkFrameEmojiRelayout(b *testing.B) {
	benchEmojiFrame(b, "COLRv1", func(s *Style) { s.Opacity = 0.5 })
}

func recolour(s *Style) { s.BackgroundColor = Color{R: 1, A: 1} }
