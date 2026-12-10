package onerender

import "testing"

// Each preserved line break starts a bidi paragraph under unicode-bidi:
// plaintext, and the block overflow ellipsis takes the direction of the
// paragraph it ends, so after right-to-left text it stands on the left
// (CSS Overflow 4 section 4.2).
func TestBlockEllipsisFollowsPlaintextParagraphDirection(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><meta charset=utf-8><div style="font:16px/20px Liberation Sans;width:200px;white-space:pre;unicode-bidi:plaintext;line-clamp:2;overflow:hidden">First line
אבג ABC
third line</div>`, 800, 600)
	left, leftW := 1e9, 0.0
	for _, it := range paintKinds(t, p) {
		if it.Kind == ItemGlyphRun && it.Rect.Y > 25 && it.Rect.Y < 45 && it.Rect.X < left {
			left, leftW = it.Rect.X, it.Rect.W
		}
	}
	// The ellipsis is 16px wide at this size; the text of the line is wider
	// or narrower than that.
	if leftW != 16 {
		t.Errorf("leftmost run of the clamped line is %vpx wide at x=%v, want the ellipsis (16px)", leftW, left)
	}
}
