package onerender

import "testing"

// A positioned box at the start of a right-to-left line, with text after it,
// has its static position at the right edge, so it grows leftwards from there
// (CSS 2.2 section 10.6.4).
func TestAbsAtRTLLineStartAnchorsAtRightEdge(t *testing.T) {
	p := newTestPage(t, `<style>.rtl{direction:rtl}.abs{position:absolute}</style>
<div class=rtl id=a><div class=abs id=b>Block-level box</div> <span>text</span></div>
<div class=rtl id=c><span class=abs id=d>Inline-level box</span><br></div>`, 800, 600)
	for _, id := range []string{"b", "d"} {
		r := p.Rects(byID(t, p, id))[0]
		if r.X < 400 || r.X+r.W != 792 {
			t.Errorf("#%s at %v, want its right edge at 792", id, r)
		}
	}
}
