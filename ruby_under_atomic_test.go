package onerender

import "testing"

// An annotation under a base made of boxes sits right below it, with no
// overlap into the base's content area (CSS Ruby 1 section 3.1).
func TestRubyUnderAtomicBaseSitsBelowIt(t *testing.T) {
	p := regressPage(t, `<style>ruby{ruby-position:under}ruby div{display:inline-block;vertical-align:top;width:25px}</style>`+
		`<div id=c style="width:25px"><ruby><div style="height:75px"></div><rt><div style="height:25px"></div></rt></ruby></div>`, 400, 300)
	if r := rectOf(t, p, "c"); !near(r.H, 100) {
		t.Errorf("height = %v, want 100", r.H)
	}
}
