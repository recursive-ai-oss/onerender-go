package onerender

import (
	"math"
	"testing"
)

// widthOf lays out one shrink-wrapped paragraph and returns its width.
func quoteWidth(t *testing.T, html string) float64 {
	t.Helper()
	p := newTestPage(t, `<meta charset=utf-8><style>body{margin:0;font:32px "Liberation Serif"}p{display:inline-block;margin:0}</style>`+html, 800, 200)
	r := p.Rects(byID(t, p, "x"))
	if len(r) == 0 {
		t.Fatal("no rect")
	}
	return r[0].W
}

func TestQuotesByLanguageMatchLiteralMarks(t *testing.T) {
	cases := []struct{ lang, gen, lit string }{
		{"nl", `<q>een <q>twee</q> drie</q>`, "\u2018een \u2018twee\u2019 drie\u2019"},
		{"ko", `<q>a <q>b</q> c</q>`, "\u201ca \u2018b\u2019 c\u201d"},
		{"fr", `<q>un <q>deux</q> trois</q>`, "\u00abun \u00abdeux\u00bb trois\u00bb"},
		{"fr-CH", `<q>un <q>deux</q> trois</q>`, "\u00abun \u2039deux\u203a trois\u00bb"},
		{"hu", `<q>a <q>b</q> c</q>`, "\u201ea \u00bbb\u00ab c\u201d"},
		{"zh-Hans", `<q>a <q>b</q> c</q>`, "\u201ca \u2018b\u2019 c\u201d"},
		{"zh-Hant", `<q>a <q>b</q> c</q>`, "\u300ca \u300eb\u300f c\u300d"},
		{"fi", `<q>a <q>b</q> c</q>`, "\u201da \u2019b\u2019 c\u201d"},
		{"he", `<q>a <q>b</q> c</q>`, "\u201da \u2019b\u2019 c\u201d"},
	}
	for _, c := range cases {
		got := quoteWidth(t, `<div lang="`+c.lang+`"><p id=x>`+c.gen+`</p></div>`)
		want := quoteWidth(t, `<div lang="`+c.lang+`"><p id=x>`+c.lit+`</p></div>`)
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s: generated %.3f wide, literal marks %.3f", c.lang, got, want)
		}
	}
}

func TestQuotesFollowParentLanguage(t *testing.T) {
	// A q with its own lang takes its marks from the surrounding language.
	got := quoteWidth(t, `<div lang="en"><p id=x><q>a <q lang="ja">b <q lang="fr">c</q></q></q></p></div>`)
	want := quoteWidth(t, "<div lang=\"en\"><p id=x>“a ‘b 『c』’”</p></div>")
	if math.Abs(got-want) > 0.01 {
		t.Errorf("generated %.3f wide, literal marks %.3f", got, want)
	}
}

// An img whose content is an image shows that image, whatever src names or
// lacks, and is not a broken image (CSS Generated Content 3 section 2).
func TestContentImageReplacesImg(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><img id=a style="content:url(`+svg100x50+`)"><br><img id=b src="missing.png" alt=x style="content:url(`+svg100x50+`)"></body>`, 800, 600)
	for _, id := range []string{"a", "b"} {
		if r := rectOf(t, p, id); r.W != 100 || r.H != 50 {
			t.Errorf("%s = %v, want 100 by 50", id, r)
		}
	}
}

// A root whose content is an image is that image at the page origin; its
// children, the body included, make no boxes.
func TestContentImageReplacesRoot(t *testing.T) {
	p := newTestPage(t, `<style>:root{content:url(`+svg100x50+`)}body{background:red}</style><p id=x>hidden</p>`, 800, 600)
	if r := p.Rects(byID(t, p, "x")); len(r) != 0 {
		t.Errorf("child of a replaced root has boxes: %v", r)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Kind == PaintSolid && it.Paint.Color.R == 1 && it.Paint.Color.G == 0 {
			t.Error("the body background reached the canvas")
		}
	}
}

// A gradient as content fills the content box of an element or of a
// generated box.
func TestContentGradientFillsBox(t *testing.T) {
	for _, src := range []string{
		`<style>div{width:100px;height:100px;content:linear-gradient(red,blue)}</style><div>text</div>`,
		`<style>div::before{content:image-set(linear-gradient(red,blue) 1x);display:block;width:100px;height:100px}</style><div></div>`,
	} {
		p := newTestPage(t, src, 800, 600)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, it := range l.Items() {
			if it.Kind == ItemFillRect && it.Paint.Kind != PaintSolid && it.Rect.W == 100 && it.Rect.H == 100 {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d gradient fills of 100 by 100, want 1: %s", n, src)
		}
	}
}
