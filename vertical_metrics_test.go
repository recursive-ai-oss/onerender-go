package onerender

import "testing"

// Lines of a vertical writing mode take the whole-pixel ascent and descent of
// the font, so sideways baselines in a shared grid column land on whole pixels.
func TestVerticalSidewaysBaselinesAreWholePixels(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}.block{background:grey;float:left;margin:5px;text-orientation:sideways;width:200px;height:300px;font-family:Ahem;line-height:1;
display:grid;grid-auto-flow:row;align-content:start;justify-content:start;align-items:baseline;justify-items:baseline}
.block>:nth-child(1){font-size:24px}.block>:nth-child(2){font-size:32px}.block>:nth-child(3){font-size:48px}.block>:nth-child(4){font-size:64px}
.item{border-width:2px 5px 3px 4px;border-style:solid;padding:6px 3px 7px 8px;margin:10px 6px 4px 12px}
.lr{writing-mode:vertical-lr}.rl{writing-mode:vertical-rl}</style>
<div class=block><div class="item lr" id=a>É</div><div class="item lr" id=b>É</div><div class="item rl" id=c>É</div><div class="item rl" id=d>É</div></div>`, 800, 600)
	for _, c := range []struct {
		id string
		x  float64
	}{{"a", 18}, {"b", 17}, {"c", 20}, {"d", 17}} {
		if r := p.Rects(byID(t, p, c.id))[0]; r.X != c.x {
			t.Errorf("#%s at x=%v, want %v", c.id, r.X, c.x)
		}
	}
}
