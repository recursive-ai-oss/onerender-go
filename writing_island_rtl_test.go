package onerender

import "testing"

// A block whose writing mode differs from its container's sits at the
// inline-start edge of the container, which direction: rtl puts at the far
// end, in vertical containers as in horizontal ones (CSS 2.2 section 10.3.3,
// CSS Writing Modes 4 section 7.3).
func TestIslandInRightToLeftVerticalContainer(t *testing.T) {
	for _, c := range []struct{ parent, child string }{
		{"vertical-lr", "writing-mode:vertical-rl;direction:ltr"},
		{"vertical-rl", "writing-mode:horizontal-tb;direction:ltr"},
	} {
		p := newTestPage(t, `<body style="margin:0"><div style="width:200px;height:200px;direction:rtl;writing-mode:`+c.parent+`"><div id=t style="margin:5px;width:30px;height:30px;`+c.child+`"></div></div>`, 400, 400)
		if r := rectOf(t, p, "t"); r.Y != 165 {
			t.Errorf("%s child of a %s rtl container is at y=%v, want 165", c.child, c.parent, r.Y)
		}
	}
}
