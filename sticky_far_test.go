package onerender

import "testing"

// A sticky box whose containing block is the scroll container keeps sticking
// through all of the container's scrollable overflow, however far it scrolls
// (CSS Positioned Layout 3 section 3.4), in queries and in the painted list,
// at its inset from the container's content edge: below the padding, as in
// browsers.
func TestStickyAfterFarScroll(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=sc style="height:100px;width:200px;overflow:auto;padding-top:7px"><div id=h style="position:sticky;top:0;height:20px;background:#c00">head</div><div style="height:3000px">tall</div></div>`, 300, 300)
	sc, h := byID(t, p, "sc"), byID(t, p, "h")
	for _, y := range []float64{50, 200, 1500, 2900} {
		p.ScrollTo(sc, 0, y)
		r, _ := p.BoundingClientRect(h)
		if r.Y < 6.5 || r.Y > 7.5 {
			t.Errorf("scrolled to %v: sticky header at y=%v, want 7", y, r.Y)
		}
		l := paintList(t, p)
		found := false
		for _, it := range l.Items() {
			if it.Node == h && it.Kind == ItemFillRect && it.Paint.Color == rgb8(204, 0, 0) {
				found = true
				if it.Root.Y < 6.5 || it.Root.Y > 7.5 {
					t.Errorf("scrolled to %v: header painted at y=%v, want 7", y, it.Root.Y)
				}
			}
		}
		if !found {
			t.Errorf("scrolled to %v: the sticky header was not painted", y)
		}
	}
}
