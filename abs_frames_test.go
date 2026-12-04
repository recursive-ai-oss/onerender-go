package onerender

import "testing"

// An absolutely positioned box whose containing block is inside the columns
// is fragmented with them: one piece per column it reaches (CSS Position 3
// section 3.1; CSS Multicol 1 section 4).
func TestMulticolAbsoluteFragmented(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:200px;height:60px;columns:2;column-gap:0;column-fill:auto"><div style="position:relative;height:100px"><div id=a style="position:absolute;inset:0;background:green"></div></div></div></body>`, 400, 300)
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) != 2 {
		t.Fatalf("pieces = %v, want 2", rs)
	}
	if !near(rs[0].H, 60) || !near(rs[1].H, 40) || !near(rs[0].X, 0) || !near(rs[1].X, 100) {
		t.Errorf("pieces = %v, want 60px in the first column and 40px in the second", rs)
	}
}

// The same in a vertical writing mode: the columns stack along the page's
// height and the pieces keep to their column.
func TestMulticolAbsoluteFragmentedVertical(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="writing-mode:vertical-lr;height:200px;width:60px;columns:2;column-gap:0;column-fill:auto"><div style="position:relative;width:100px"><div id=a style="position:absolute;inset:0;background:green"></div></div></div></body>`, 400, 300)
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) != 2 {
		t.Fatalf("pieces = %v, want 2", rs)
	}
	if !near(rs[0].W, 60) || !near(rs[1].W, 40) || !near(rs[0].Y, 0) || !near(rs[1].Y, 100) {
		t.Errorf("pieces = %v", rs)
	}
}

// The static position of an absolutely positioned box inside a box of another
// writing mode is the same place whichever ancestor is its containing block.
func TestAbsoluteInIslandContainingBlockOutside(t *testing.T) {
	for _, mode := range []string{"vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr", "vertical-rl;direction:rtl", "vertical-lr;direction:rtl"} {
		island := func(pos string) string {
			return `<div style="writing-mode:` + mode + `;width:100px;height:100px;margin:20px 0 0 50px;` + pos + `"><p style="margin:0">abc<span id=a style="position:absolute;width:10px;height:10px"></span>def</p></div>`
		}
		inner := newTestPage(t, `<body style="margin:0"><div style="width:300px;height:200px">`+island("position:relative")+`</div></body>`, 400, 300)
		outer := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:300px;height:200px">`+island("")+`</div></body>`, 400, 300)
		a, b := rectOf(t, inner, "a"), rectOf(t, outer, "a")
		if !near(a.X, b.X) || !near(a.Y, b.Y) || !near(a.W, 10) || !near(b.W, 10) {
			t.Errorf("%s: containing block = island: %v; containing block outside: %v", mode, a, b)
		}
	}
}
