package onerender

import (
	"reflect"
	"strings"
	"testing"
)

// A blink of the caret changes one item of the list; the rest of a large page
// is not painted again.
func TestCaretBlinkPatchesOneItem(t *testing.T) {
	src := strings.Replace(scaleListHTML(400), `<input id=f value="field">`, `<div id=f contenteditable>field</div>`, 1)
	p := newTestPage(t, src, 800, 600)
	p.Focus(byID(t, p, "f"), FocusOptions{})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	base := p.fullPaints
	n := l.Len()
	now := 0.0
	for i := range 6 {
		now += 500
		p.SetTime(now)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if p.fullPaints != base {
			t.Fatalf("blink %d painted the page in full", i)
		}
		if l.Len() != n {
			t.Fatalf("blink %d changed the item count %d -> %d", i, n, l.Len())
		}
		// the patched list is the one a fresh paint makes
		fresh := NewDisplayList()
		if err := p.Paint(fresh, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		base++ // the fresh paint above is a full one
		if !reflect.DeepEqual(fresh.Items(), l.Items()) {
			t.Fatalf("blink %d: patched list differs from a fresh paint", i)
		}
	}
	// A typed letter is patched into the list rather than painted in full,
	// and the list is the one a fresh paint makes.
	p.InsertText("x")
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if p.fullPaints != base {
		t.Fatal("a typed letter painted the page in full")
	}
	fresh := NewDisplayList()
	if err := p.Paint(fresh, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if !listsEqual(t, fresh, l) {
		t.Fatal("the list patched for a typed letter differs from a fresh paint")
	}
}

// The caret of a text control is the host's to draw, so its blink changes
// nothing the page paints.
func TestControlBlinkPaintsNothing(t *testing.T) {
	p := newTestPage(t, scaleListHTML(300), 800, 600)
	p.Focus(byID(t, p, "f"), FocusOptions{})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	base := p.fullPaints
	for i := 1; i <= 4; i++ {
		p.SetTime(float64(i) * 500)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if p.fullPaints != base {
		t.Fatalf("%d full paints for four blinks", p.fullPaints-base)
	}
}

// Placing a caret in a long text reads one source map per text box, not one
// per line, and the grapheme boundaries of a text are counted in one pass.
func TestLongTextCaretWork(t *testing.T) {
	const lines = 3000
	for _, tag := range []string{"textarea", "editable"} {
		var src string
		if tag == "textarea" {
			src = `<body style="margin:0"><textarea id=t style="width:600px;height:300px">` + longLines(lines) + `</textarea>`
		} else {
			src = `<body style="margin:0"><div id=t contenteditable style="width:600px;height:300px;overflow:auto;white-space:pre">` + longLines(lines) + `</div>`
		}
		p := newTestPage(t, src, 800, 600)
		p.Focus(byID(t, p, "t"), FocusOptions{})
		now := 0.0
		for i := range 3 {
			scalePressRelease(p, 30, 40+float64(i)*20, &now)
			p.Layout()
		}
		if p.srcMapBuilds > 20 {
			t.Fatalf("%s: %d source maps built for a text of %d lines", tag, p.srcMapBuilds, lines)
		}
	}
	s := strings.Repeat("ab\U0001F600\n", 5000)
	b, scanned := graphemeBoundsScan(s)
	if scanned > len(s) {
		t.Fatalf("counted %d bytes of a %d byte text", scanned, len(s))
	}
	if last := b[len(b)-1]; last != 5000*5 {
		t.Fatalf("last boundary %d, want %d", last, 5000*5)
	}
}

// Moving a collapsed caret in an editing host or a text control does not paint
// the page again: the host's caret item moves, and the list is the one a fresh
// paint makes.
func TestCaretMovePatchesOneItem(t *testing.T) {
	src := `<body style="margin:0"><div id=t contenteditable style="width:600px;height:300px;overflow:auto;white-space:pre">` + longLines(200) + `</div><textarea id=a>one
two
three</textarea>`
	p := newTestPage(t, src, 800, 600)
	p.Focus(byID(t, p, "t"), FocusOptions{})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	base := p.fullPaints
	now := 0.0
	for i := range 4 {
		scalePressRelease(p, 30+float64(i)*40, 20+float64(i)*20, &now)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if p.fullPaints != base {
			t.Fatalf("click %d painted the page in full", i)
		}
		fresh := NewDisplayList()
		if err := p.Paint(fresh, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		base++
		if !reflect.DeepEqual(fresh.Items(), l.Items()) {
			t.Fatalf("click %d: patched list differs from a fresh paint", i)
		}
	}
	// the same in a textarea, whose caret the host draws
	p.Focus(byID(t, p, "a"), FocusOptions{})
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	r, _ := p.BoundingClientRect(byID(t, p, "a"))
	// the first click ends the document selection the host left; later ones move the caret
	scalePressRelease(p, r.X+4, r.Y+6, &now)
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	base = p.fullPaints
	for i := range 3 {
		scalePressRelease(p, r.X+6+float64(i)*8, r.Y+8+float64(i)*4, &now)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if p.fullPaints != base {
		t.Fatalf("%d full paints for three clicks in a textarea", p.fullPaints-base)
	}
}

// The styles of a large page are read in proportion to its distinct looks, not
// its elements: the markers of list items are shared, and a page whose rules
// name no scroll button never asks the cascade for one.
func TestPseudoStylesShared(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<body><ul>")
	for range 800 {
		sb.WriteString("<li>item <b>bold</b></li>")
	}
	sb.WriteString("</ul><div id=s style=\"overflow:auto;height:20px\">x</div>")
	p := newTestPage(t, sb.String(), 400, 300)
	if p.pseudoBuilds > 16 {
		t.Fatalf("%d marker styles read for 800 list items", p.pseudoBuilds)
	}
	if p.buttonQueries != 0 {
		t.Fatalf("%d scroll button queries for a page whose rules name none", p.buttonQueries)
	}
	r := rectOf(t, p, "s")
	if r.H != 20 {
		t.Fatalf("scroll container height %v", r.H)
	}
}
