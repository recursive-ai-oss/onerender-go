package onerender

import "testing"

// A flex or grid item with a z-index other than auto makes a stacking
// context although it is not positioned, so it paints over a later sibling
// that overlaps it (CSS Flexbox 1 section 4.3, CSS Grid 2 section 6.1).
func TestFlexAndGridItemZIndex(t *testing.T) {
	for _, display := range []string{"flex", "grid"} {
		p := newTestPage(t, `<style>body{margin:0}#c{display:`+display+`}
#a,#b{width:50px;height:50px}#b{margin-left:-25px}</style>
<div id="c"><div id="a" style="z-index:1"></div><div id="b"></div></div>`, 200, 100)
		r, ok := p.HitTest(40, 10)
		if !ok || r.Element != byID(t, p, "a") {
			t.Errorf("%s: hit %v, want the z-indexed item", display, r.Element)
		}
	}
}
