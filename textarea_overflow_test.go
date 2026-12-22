package onerender

import "testing"

// A textarea keeps its text inside whatever overflow says: visible computes
// to auto and scrolls, clip stays clip.
func TestTextareaOverflow(t *testing.T) {
	for _, c := range []struct {
		decl, x, y string
		scrolls    bool
	}{
		{"overflow:visible", "auto", "auto", true},
		{"overflow-x:visible", "auto", "auto", true},
		{"overflow-x:visible;overflow-y:hidden", "auto", "hidden", false},
		{"overflow-x:visible;overflow-y:clip", "auto", "clip", false},
		{"overflow-y:visible;overflow-x:clip", "clip", "auto", true},
		{"overflow-x:clip", "clip", "auto", true},
		{"overflow:clip", "clip", "clip", false},
		{"", "auto", "auto", true},
	} {
		p := dprPage(t, `<!doctype html><body style="margin:0"><textarea style="font:14px/16px sans-serif;height:1.2em;`+c.decl+"\">one\ntwo\nthree\nfour</textarea>", 1)
		var id NodeID
		for i := 1; i < p.Tree().Len(); i++ {
			if p.Tree().Tag(NodeID(i)) == "textarea" {
				id = NodeID(i)
			}
		}
		x, _ := p.ResolvedValue(id, "", "overflow-x")
		y, _ := p.ResolvedValue(id, "", "overflow-y")
		if x != c.x || y != c.y {
			t.Errorf("%q: computed %s %s, want %s %s", c.decl, x, y, c.x, c.y)
		}
		if v, _ := p.ResolvedValue(id, "", "overflow"); c.x == c.y && v != c.x {
			t.Errorf("%q: computed overflow %q, want %q", c.decl, v, c.x)
		}
		// A wheel over the text scrolls the box or the page, never past it.
		p.Wheel(WheelInput{X: 10, Y: 8, DY: 30})
		_, top := p.ScrollOffset(id)
		if (top > 0) != c.scrolls {
			t.Errorf("%q: scrolled to %v, scrolls %v", c.decl, top, c.scrolls)
		}
		// Below the box there is no textarea to hit.
		if hit := p.ElementFromPoint(10, 60); hit == id {
			t.Errorf("%q: hit below the box", c.decl)
		}
	}
}
