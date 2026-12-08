package onerender

import "testing"

// ch measures the advance along the column in an upright vertical mode, so
// it is about the font height there, and the horizontal advance of 0 when
// the glyphs are sideways.
func TestChUnitFollowsTextOrientation(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div id=u style="writing-mode:vertical-rl;text-orientation:upright;font:20px Liberation Sans;width:5ch"></div><div id=s style="writing-mode:vertical-rl;text-orientation:sideways;font:20px Liberation Sans;width:5ch"></div></body>`, 400, 300)
	u, s := rectOf(t, p, "u"), rectOf(t, p, "s")
	if !(s.W > 50 && s.W < 60) || !(u.W > 1.5*s.W) {
		t.Errorf("upright width %v, sideways width %v: want sideways about 5 zero advances and upright wider", u.W, s.W)
	}
}
