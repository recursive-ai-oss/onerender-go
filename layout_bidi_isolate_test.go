package onerender

import "testing"

// An isolate that follows right-to-left text in a left-to-right line stays
// after it: the initiator is at the paragraph's level, so the isolate's
// content does not join the right-to-left run in the reversal (UAX #9 rule L2).
func TestIsolateAfterRightToLeftTextKeepsItsPlace(t *testing.T) {
	p := newTestPage(t, `<!doctype html><meta charset=utf-8><style>body{margin:0;font:16px Liberation Sans}</style><div><span id=h>לום</span><span id=i style="unicode-bidi:isolate">ab</span></div>`, 400, 100)
	h, i := rectOf(t, p, "h"), rectOf(t, p, "i")
	if !(h.X < i.X) || h.X != 0 {
		t.Errorf("hebrew at %v, isolate at %v: want the isolate after the hebrew", h.X, i.X)
	}
}
