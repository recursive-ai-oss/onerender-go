package onerender

import "testing"

// In a vertical block the ::first-letter's logical margins are read in the
// block's frame: the block-start and block-end margins of an initial letter
// widen the block that holds it (CSS Writing Modes 4 section 6.1, CSS Inline 3
// section 5).
func TestInitialLetterLogicalMargins(t *testing.T) {
	width := func(css string) float64 {
		p := regressPage(t, `<style>#s::first-letter{initial-letter:3 drop;`+css+`}</style><div id=s style="font:20px/24px 'Liberation Sans';writing-mode:sideways-rl;height:200px;border:1px solid">Abc</div>`, 400, 400)
		return rectOf(t, p, "s").W
	}
	base := width("")
	if d := width("margin-block-end:30px") - base; !near(d, 30) {
		t.Errorf("margin-block-end 30px widened the block by %v, want 30", d)
	}
	if d := width("margin-block-start:20px") - base; !near(d, 20) {
		t.Errorf("margin-block-start 20px widened the block by %v, want 20", d)
	}
}
