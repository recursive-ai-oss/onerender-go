package onerender

import "testing"

// An inline grid takes its baseline from its item, and in a vertical line the
// dominant baseline of the item's text is central, so the grid sits as an
// inline block holding the same control does (CSS Writing Modes 4
// section 4.1; observed in browsers for form controls).
func TestInlineGridBaselineInVerticalLineMatchesInlineBlock(t *testing.T) {
	var x [2]float64
	for i, d := range []string{"inline-grid", "inline-block"} {
		p := flexPage(t, `<style>.grid{display:`+d+`;border:5px solid;padding:1px 0 3px 0;margin:11px 0;line-height:0}.small{font-size:.2em}input{inline-size:4ch}.big{font-size:4em}</style>`+
			`<div style="writing-mode:vertical-lr"><div><span>B</span> <div class=grid><input class=big value=9></div> <span class=small id=s>B</span></div></div>`, 800)
		x[i] = rectOf(t, p, "s").X
	}
	if !near(x[0], x[1]) {
		t.Errorf("small text at x=%v beside the grid, %v beside the block", x[0], x[1])
	}
}
