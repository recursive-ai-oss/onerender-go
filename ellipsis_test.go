package onerender

import (
	"strings"
	"testing"
)

// glyphRunTexts lists the source text and the local box of every glyph run.
func glyphRunTexts(l *DisplayList) (texts []string, boxes []Rect) {
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemGlyphRun && it.Node != NoNode {
			texts = append(texts, l.RunOf(i).Text)
			boxes = append(boxes, it.Local)
		}
	}
	return
}

// A text-overflow string is collapsed like text: a run of line feeds and
// spaces becomes one space (CSS Overflow 4, text-overflow <string>).
func TestEllipsisStringCollapsesWhiteSpace(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="width:200px;overflow:hidden;white-space:nowrap;text-overflow:'a\0A\0A  \2028  b';font:20px Liberation Sans">A long line of text that overflows the box</div>`)
	texts, _ := glyphRunTexts(l)
	if len(texts) < 2 || texts[len(texts)-1] != "a b" {
		t.Fatalf("runs %q, want the string a b last", texts)
	}
}

// The first character of a line is clipped, never ellipsed, even when the
// string leaves it no room (CSS Overflow 4 section 3.3).
func TestEllipsisKeepsFirstCharacter(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="width:5px;overflow:hidden;white-space:nowrap;text-overflow:'123456789';font:20px Liberation Sans">Wide text</div>`)
	texts, boxes := glyphRunTexts(l)
	if len(texts) != 2 || !strings.HasPrefix(texts[0], "W") || texts[1] != "123456789" {
		t.Fatalf("runs %q, want the first character then the string", texts)
	}
	if boxes[1].X < boxes[0].X+boxes[0].W-0.01 {
		t.Errorf("the string at %v overlaps the first character %v", boxes[1], boxes[0])
	}
}

// A right-to-left line overflows at its left edge, where the string goes.
func TestEllipsisRightToLeft(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div dir=rtl style="width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;font:20px Liberation Sans">A long line of text that overflows the box</div>`)
	texts, boxes := glyphRunTexts(l)
	if len(texts) < 2 {
		t.Fatalf("runs %q, want text and an ellipsis", texts)
	}
	var ell Rect
	found := false
	for i, s := range texts {
		if s == "\u2026" {
			ell, found = boxes[i], true
		}
	}
	if !found {
		t.Fatalf("no ellipsis in %q", texts)
	}
	if ell.X < -0.01 || ell.X > 20 {
		t.Errorf("ellipsis at %v, want it at the left edge", ell)
	}
	for i, s := range texts {
		if s != "…" && boxes[i].X < ell.X+ell.W-0.01 {
			t.Errorf("text %q at %v runs under the ellipsis %v", s, boxes[i], ell)
		}
		if s != "…" && boxes[i].X > ell.X+ell.W+0.01 {
			t.Errorf("text %q at %v is not against the ellipsis %v", s, boxes[i], ell)
		}
	}
}

// An atomic inline that does not fit beside the string is hidden whole, and
// the string follows what is kept.
func TestEllipsisHidesAtomicInline(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="width:100px;overflow:hidden;white-space:pre;text-overflow:ellipsis;font:20px Liberation Sans">ab<span style="display:inline-block;width:90px;height:10px;background:#f00"></span></div>`)
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.W == 90 {
			t.Fatalf("the inline-block is painted at %v", it.Rect)
		}
	}
	texts, _ := glyphRunTexts(l)
	if len(texts) != 2 || texts[0] != "ab" || texts[1] != "\u2026" {
		t.Errorf("runs %q, want ab and the ellipsis", texts)
	}
}

// The anonymous block around inline content next to a block child takes the
// ellipsis of the block container it sits in.
func TestEllipsisInAnonymousBlock(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="width:100px;overflow:hidden;white-space:pre;text-overflow:ellipsis;font:20px Liberation Sans">this text should have an ellipsis<div style="height:0"></div></div>`)
	texts, _ := glyphRunTexts(l)
	if len(texts) < 2 || texts[len(texts)-1] != "\u2026" {
		t.Errorf("runs %q, want an ellipsis last", texts)
	}
}

// overflow-clip-margin takes a negative length, which pulls the clip edge in
// from the padding box (CSS Overflow 4 section 3.2).
func TestClipMarginNegative(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="width:100px;height:100px;overflow:clip;overflow-clip-margin:-10px"><div style="width:200px;height:200px;background:#0a0"></div></div>`)
	found := false
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemPushClipRect {
			if r := it.Rect; r.W == 80 && r.H == 80 && r.X == 10 && r.Y == 10 {
				found = true
			}
		}
	}
	if !found {
		t.Error("no 80x80 clip at 10,10")
	}
}

// An overflow: clip box's clip margin counts as scrollable overflow of the
// scroller around it, up to the clip edge and no further.
func TestClipMarginScrollableOverflow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=s style="overflow:auto;width:100px;height:100px"><div style="width:100px;height:100px;overflow:clip;overflow-clip-margin:10px"><div style="width:300px;height:300px;position:relative;top:-50px;left:-50px;background:#0a0"></div></div></div><div id=t style="overflow:auto;width:100px;height:100px"><div style="width:100px;height:100px;overflow:clip"><div style="width:300px;height:300px;background:#0a0"></div></div></div>`, 400, 400)
	m, ok := p.ScrollMetrics(byID(t, p, "s"))
	if !ok || m.ScrollWidth < 110 || m.ScrollWidth > 111 {
		t.Errorf("scroller with a clip margin: %+v, want scroll width 110", m)
	}
	m, ok = p.ScrollMetrics(byID(t, p, "t"))
	if !ok || m.ScrollWidth != m.ClientWidth {
		t.Errorf("scroller without a clip margin: %+v, want no overflow", m)
	}
}

// Preserved white space does not wrap before an inline box that sets its own
// direction, and the string replaces the end of the line (CSS Text 3 section
// 5.1; CSS Overflow 4 section 3.3).
func TestEllipsisNoWrapBeforeBidiOverride(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="font-family:monospace;width:10ch;overflow:hidden;text-overflow:ellipsis;white-space:pre">123456 <bdo dir=rtl>ABCDEF</bdo></div>`)
	texts, boxes := glyphRunTexts(l)
	if len(texts) != 3 || texts[2] != "\u2026" {
		t.Fatalf("runs %q, want the text, the cut bdo text and the ellipsis", texts)
	}
	for _, b := range boxes {
		if b.Y != boxes[0].Y {
			t.Errorf("a run is on another line: %v", boxes)
		}
	}
}

// Text that wraps may still break before a non-wrapping inline box with a
// direction of its own.
func TestWrapBeforeNoWrapDirectionOverride(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="font-family:monospace;width:10ch">123456 <span style="white-space:pre;unicode-bidi:bidi-override;direction:rtl">ABCDEF</span></div>`)
	_, boxes := glyphRunTexts(l)
	if len(boxes) != 2 || boxes[1].Y <= boxes[0].Y {
		t.Errorf("runs at %v, want the second on a line of its own", boxes)
	}
}

// A grapheme cluster is hidden whole for the ellipsis, not just its last
// glyphs (CSS Overflow 4 section 3.3). Thai SARA AM shapes to two glyphs
// that belong to the consonant before it.
func TestEllipsisGraphemeStart(t *testing.T) {
	text := "a\u0e01\u0e33b"
	// glyphs: a, consonant, nikhahit, sara aa, b
	clusters := []int{0, 1, 4, 4, 7}
	for _, c := range []struct{ n, want int }{{1, 1}, {2, 1}, {3, 1}, {4, 4}} {
		if got := graphemeStart(text, clusters, 0, c.n); got != c.want {
			t.Errorf("graphemeStart(%d) = %d, want %d", c.n, got, c.want)
		}
	}
}

// Under unicode-bidi: plaintext the line runs in the direction its text
// resolves to, so a left-to-right paragraph in a direction: rtl box is cut at
// its right end.
func TestEllipsisPlaintextFollowsParagraph(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div dir=rtl style="unicode-bidi:plaintext;width:100px;overflow:hidden;white-space:pre;text-overflow:ellipsis;font:20px Liberation Sans">A long line of text that overflows the box</div>`)
	texts, boxes := glyphRunTexts(l)
	for i, s := range texts {
		if s == "\u2026" {
			if boxes[i].X < 50 {
				t.Errorf("ellipsis at %v, want it at the right end of a left-to-right line", boxes[i])
			}
			return
		}
	}
	t.Fatalf("no ellipsis in %q", texts)
}
