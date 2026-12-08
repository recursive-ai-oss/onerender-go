package onerender

import "testing"

// A collapsible space that ends a block is removed before shaping, so it
// does not kern with the letter before it: the text is as wide as the same
// text with no space (CSS Text 3 section 4.1.2).
func TestTrailingSpaceDoesNotKernLastLetter(t *testing.T) {
	p := regressPage(t, `<div style="width:max-content" id=a>PA </div><div style="width:max-content" id=b>PA</div>`+
		`<div style="width:max-content" id=c>PA B</div>`, 400, 200)
	ra, rb, rc := rectOf(t, p, "a"), rectOf(t, p, "b"), rectOf(t, p, "c")
	if !near(ra.W, rb.W) {
		t.Errorf("width with a trailing space = %v, without = %v", ra.W, rb.W)
	}
	if rc.W <= ra.W {
		t.Errorf("a space inside the text must still count: %v <= %v", rc.W, ra.W)
	}
}
