package onerender

import "testing"

// The scroll origin of a reversed flex container is the edge its items start
// from, so the overflow past the far edge is the scrollable one (CSS Overflow
// 3 section 2.2; observed in browsers).
func TestScrollOriginOfReversedFlex(t *testing.T) {
	cases := []struct {
		name, html             string
		sw, sh                 int
		minX, maxX, minY, maxY float64
	}{
		{"row-reverse", `<div id=s class=b style="display:flex;flex-direction:row-reverse"><div style="flex:none;width:300px;height:20px"></div></div>`, 300, 100, -200, 0, 0, 0},
		{"rtl row-reverse", `<div id=s class=b dir=rtl style="display:flex;flex-direction:row-reverse"><div style="flex:none;width:300px;height:20px"></div></div>`, 300, 100, 0, 200, 0, 0},
		{"column-reverse", `<div id=s class=b style="display:flex;flex-direction:column-reverse"><div style="flex:none;width:30px;height:300px"></div></div>`, 100, 300, 0, 0, -200, 0},
		{"row", `<div id=s class=b style="display:flex"><div style="flex:none;width:300px;height:20px"></div></div>`, 300, 100, 0, 200, 0, 0},
		{"rtl block", `<div id=s class=b dir=rtl><div style="width:300px;height:20px"></div></div>`, 300, 100, -200, 0, 0, 0},
		{"rtl block overflowing right", `<div id=s class=b dir=rtl><div style="width:50px;height:20px;margin-right:-60px"></div></div>`, 100, 100, 0, 0, 0, 0},
	}
	for _, c := range cases {
		p := newTestPage(t, `<body style="margin:0"><style>.b{width:100px;height:100px;overflow:auto}</style>`+c.html, 400, 400)
		id := byID(t, p, "s")
		m, _ := p.ScrollMetrics(id)
		if m.ScrollWidth != c.sw || m.ScrollHeight != c.sh || m.MinScrollLeft != c.minX || m.MaxScrollLeft != c.maxX || m.MinScrollTop != c.minY || m.MaxScrollTop != c.maxY {
			t.Errorf("%s: %+v", c.name, m)
		}
	}
}
