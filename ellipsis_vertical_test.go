package onerender

import "testing"

// text-overflow: ellipsis shortens a vertical line that overflows its box
// along the line: the ellipsis follows the last glyph kept and stays inside
// the box (CSS Overflow 4 section 3.3).
func TestEllipsisVertical(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr", "sideways-lr"} {
		p := newTestPage(t, `<body style="margin:0"><p id=p style="writing-mode:`+mode+`;margin:0;height:90px;width:30px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;font:16px Liberation Sans">A long line of text that overflows</p></body>`, 300, 300)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		box := rectOf(t, p, "p")
		var runs []Rect
		for _, it := range l.All() {
			if it.Kind == ItemGlyphRun {
				runs = append(runs, it.Root)
			}
		}
		if len(runs) != 2 {
			t.Errorf("%s: %d glyph runs, want the text and the ellipsis", mode, len(runs))
			continue
		}
		text, ell := runs[0], runs[1]
		if ell.W <= 0 || ell.H <= 0 {
			t.Errorf("%s: the ellipsis has no extent: %v", mode, ell)
			continue
		}
		if ell.Y < box.Y-0.01 || ell.Y+ell.H > box.Y+box.H+0.01 || text.Y < box.Y-0.01 || text.Y+text.H > box.Y+box.H+0.01 {
			t.Errorf("%s: text %v and ellipsis %v leave the box %v", mode, text, ell, box)
		}
	}
}

// A line that fits is left alone.
func TestEllipsisVerticalFits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><p style="writing-mode:vertical-rl;margin:0;height:90px;width:30px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;font:16px Liberation Sans">Short</p></body>`, 300, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d glyph runs, want 1", n)
	}
}
