package onerender

import "testing"

// Lines of a vertical writing mode take the whole-pixel ascent and descent of
// the font, so sideways baselines in a shared grid column land on whole pixels.
func TestVerticalSidewaysBaselinesAreWholePixels(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:grid;writing-mode:vertical-lr;text-orientation:sideways;align-items:baseline;align-content:start;justify-content:start;font:24px/1 Ahem">
<div id=a style="margin:3px">E</div><div id=b style="font-size:32px;margin:3px">E</div></div>`, 800, 600)
	for _, id := range []string{"a", "b"} {
		r := p.Rects(byID(t, p, id))[0]
		if r.X != float64(int(r.X)) {
			t.Errorf("#%s at x=%v, want a whole pixel", id, r.X)
		}
	}
}
