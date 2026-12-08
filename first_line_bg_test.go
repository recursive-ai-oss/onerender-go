package onerender

import "testing"

func TestFirstLineBackgroundBeforeBlockInInline(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.1: the first line of the div is the
	// one before the block inside the span, which sits in an anonymous
	// block; the line before that block still gets the background, and so
	// does the first line of the inner div. Lines after the block do not.
	p := newTestPage(t, `<style>body{margin:0;font:16px "Liberation Sans"}div::first-line{background:#f00}</style>`+
		`<div><span>one<br>two<div>blk</div>after<br>more</span></div>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect && it.Paint.Kind == PaintSolid && it.Paint.Color.R == 1 && it.Paint.Color.G == 0 {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d first-line backgrounds, want 2", n)
	}
}
