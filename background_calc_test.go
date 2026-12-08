package onerender

import "testing"

// A calc() position inside the background shorthand keeps both of its axes.
func TestBackgroundShorthandCalcPosition(t *testing.T) {
	for _, c := range []struct {
		decl string
		x, y BgPos
	}{
		{"background:url(x.png) no-repeat calc(100% - 358px) 8px", BgPos{Pct: 100, Px: -358}, BgPos{Px: 8}},
		{"background:url(x.png) no-repeat 358px calc(100% - 8px)", BgPos{Px: 358}, BgPos{Pct: 100, Px: -8}},
		{"background:url(x.png) no-repeat bottom calc(10% + 4px) / 20px auto", BgPos{Pct: 10, Px: 4}, BgPos{Pct: 100}},
	} {
		p := newTestPage(t, `<html><body><div id=d style="height:80px;width:80px;`+c.decl+`"></div></body></html>`, 800, 600)
		layers := p.tree.nodes[byIDNoFail(p, "d")].style.Paint.Layers
		if len(layers) != 1 || layers[0].PosX != c.x || layers[0].PosY != c.y {
			t.Errorf("%s: layers %+v, want position %+v %+v", c.decl, layers, c.x, c.y)
		}
	}
}
