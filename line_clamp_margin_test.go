package onerender

import "testing"

// With line-clamp: auto, a block that overflows its parent's max-height does
// not collapse its bottom margin outside the parent, so the margin does not
// count against the clamp container's height limit (CSS Overflow 4 section 5.2).
func TestLineClampAutoIgnoresMarginOfOverflowingBlock(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>
#clamp{font:16px/32px serif;line-clamp:auto;max-height:128px}
#cap{max-height:96px}
#m{margin:32px 0}
</style><div id=clamp><div id=cap><div id=m>Line 1<br>Line 2<div>Line 3<br>Line 4 overflows</div></div></div><span>tail</span></div>`, 800, 600)
	r := p.Rects(byID(t, p, "clamp"))[0]
	if r.H != 128 {
		t.Errorf("clamp container height %v, want 128", r.H)
	}
	// The overflowing fourth line ends the clamped content, so all four lines
	// are laid out and the last one carries the ellipsis.
	runs := 0
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemGlyphRun && it.Rect.Y >= 143 {
			runs++
		}
	}
	if runs != 2 {
		t.Errorf("%d glyph runs on the fourth line, want its text and the ellipsis", runs)
	}
}
