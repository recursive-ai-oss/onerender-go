package onerender

import "testing"

// A line that would be shifted below the floats beside it stays where it
// is when the block overflow ellipsis alone fits there: the container ends
// at that line and the floats are clipped to its end (CSS Overflow 4
// section 4.2).
func TestLineClampEllipsisStaysBesideFloats(t *testing.T) {
	p := newTestPage(t, `<style>
div { font: 20px/20px Ahem, monospace }
.t { margin-left: 20px; width: 60px; line-clamp: 2 }
aside { width: 40px; height: 60px; float: left; margin-left: -20px }
</style><body style="margin:0"><div class=t id=t>A <aside></aside>BBB CCC</div>`, 400, 300)
	if h := rectOf(t, p, "t").H; h != 40 {
		t.Errorf("container height %v, want 40: the second line stays beside the float with the ellipsis", h)
	}
}
