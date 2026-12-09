package onerender

import "testing"

// An out-of-flow generated box written inline-level adds no break opportunity
// of its own beside the start edge of its inline box, as an out-of-flow
// element does not (CSS Text 3 section 5.1): the edge stays with its text.
func TestGeneratedAbsoluteBoxAddsNoBreakAtEdge(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><style>div{font:16px monospace;width:20ch}b{border-left:2px solid red}.g::before{content:"";position:absolute}</style><body style="margin:0"><div>Preceding text <b id=b class=g>target element</b> following text.</div>`, 800, 600)
	if r := rectOf(t, p, "b"); r.H != 18 {
		t.Errorf("inline box spans %v px of height, want 18 (all on the second line)", r.H)
	}
}
