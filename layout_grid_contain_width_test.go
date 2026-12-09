package onerender

import (
	"fmt"
	"testing"
)

// A grid with size containment is as wide as its contain-intrinsic-width
// when that is a length, even zero; with none it is as wide as the tracks it
// declares (CSS Sizing 4 section 5.2, CSS Containment 2 section 3.1).
func TestContainedGridTakesContainIntrinsicWidth(t *testing.T) {
	const tpl = `<div id=g style="display:grid;grid-template-columns:repeat(2,min-content);gap:5px;` +
		`contain:size;width:max-content;%s"><div style="width:20px;height:20px"></div></div>`
	for _, c := range []struct {
		extra string
		w     float64
	}{
		{"", 5},
		{"contain-intrinsic-width:0", 0},
		{"contain-intrinsic-inline-size:0", 0},
		{"contain-intrinsic-size:0 10px", 0},
		{"contain-intrinsic-width:7px", 7},
	} {
		p := gridPage(t, fmt.Sprintf(tpl, c.extra), 800)
		if r := rectOf(t, p, "g"); !near(r.W, c.w) {
			t.Errorf("%q: width %v, want %v", c.extra, r.W, c.w)
		}
	}
}
