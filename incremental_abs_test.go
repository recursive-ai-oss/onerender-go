package onerender

import "testing"

func TestCleanSiblingKeepsAbsoluteBox(t *testing.T) {
	for _, src := range []string{
		`<!doctype html><style>.m{position:absolute;left:0;top:500px;visibility:hidden;white-space:pre}</style><body><div><input id=i value="hi" size=30></div><div><span id=s class=m>hello</span></div>`,
		`<!doctype html><style>.m{position:absolute;left:0;top:500px;white-space:pre}</style><body><div><input id=i value="hi" size=30></div><div><span id=s class=m>hello</span></div>`,
		`<!doctype html><style>.m{position:absolute;left:0;top:500px;}</style><body><div><b id=i>hi</b></div><div><span id=s class=m>hello</span></div>`,
	} {
		p := newTestPage(t, src, 800, 600)
		p.Layout()
		p.tree.mark(byID(t, p, "i"), dirtyAttrs)
		p.Layout()
		r, ok := p.BoundingClientRect(byID(t, p, "s"))
		if !ok || r.Y != 500 {
			t.Errorf("positioned box after a relayout elsewhere: %v %v", r, ok)
		}
	}
}
