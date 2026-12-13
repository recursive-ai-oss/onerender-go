package onerender

import "testing"

// The spacing after the last letter of a line is not applied there (CSS Text
// 4 section 8.2), so a shrink-to-fit box is as wide as its letters and the
// gaps between them.
func TestLetterSpacingNotInShrinkToFitWidth(t *testing.T) {
	p := regressPage(t, `<div style="font:20px monospace"><span id=s style="float:left;letter-spacing:10px">aa</span></div>`, 400, 300)
	r := rectOf(t, p, "s")
	// Two letters of 12.0 px and one gap of 10 px.
	if want := 2*12.0 + 10; r.W < want-0.1 || r.W > want+0.1 {
		t.Errorf("float width = %v, want about %v", r.W, want)
	}
}
