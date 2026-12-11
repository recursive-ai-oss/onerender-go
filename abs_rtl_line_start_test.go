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

// The containing block of a positioned inline box takes its corners by the
// direction of the block that holds the lines, not the box's own: a
// left-to-right span in a right-to-left block runs from the right end of its
// first line to the left end of its last (observed in browsers).
func TestInlineContainingBlockUsesDirectionOfHoldingBlock(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px/1 Ahem}.rtl{direction:rtl;width:300px}.ltr{direction:ltr}
.rel{position:relative}.cb{position:absolute;inset:0;background:green}</style>
<div class=rtl><span class="ltr rel">XXXXXX<br>XX<div class=cb id=c></div></span></div>`, 400, 300)
	r := p.Rects(byID(t, p, "c"))[0]
	// the first line is 120 wide at the right edge (180..300); the last 40 wide
	// at the right edge (260..300)
	if r.X != 260 || r.W != 40 {
		t.Fatalf("containing block box at %v, want x 260 and width 40", r)
	}
}
