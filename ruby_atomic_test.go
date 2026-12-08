package onerender

import "testing"

// An annotation made of an inline-block is as tall as its line, not as tall
// as the font's content area, and sits right on top of the base (CSS Ruby 1
// section 3.1).
func TestRubyAnnotationOfInlineBlockKeepsItsHeight(t *testing.T) {
	p := regressPage(t, `<div style="width:100px"><ruby><span id=b style="display:inline-block;width:25px;height:75px;vertical-align:top"></span>`+
		`<rt id=r><span id=a style="display:inline-block;width:25px;height:25px;vertical-align:top"></span></rt></ruby></div>`, 400, 300)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if rr := rectOf(t, p, "r"); !near(rr.H, 25) {
		t.Errorf("annotation is %v high, want 25", rr.H)
	}
	if !near(ra.Y+ra.H, rb.Y) {
		t.Errorf("annotation ends at %v, base starts at %v, want them to meet", ra.Y+ra.H, rb.Y)
	}
}
