package onerender

import "testing"

// A column spanner inside plain blocks still spans every column, and the
// blocks are split around it (CSS Multi-column 1 section 6.1).
func TestMulticolNestedSpanner(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:200px;columns:2;column-gap:0"><div id=w style="border:2px solid;padding:3px"><div style="height:20px"></div><div id=s style="column-span:all;height:10px"></div><div style="height:20px"></div></div></div></body>`, 400, 300)
	// Each side of the spanner is balanced over the two columns.
	wantRect(t, p, "s", 0, 12.5, 200, 10)
	rs := p.Rects(byID(t, p, "w"))
	if len(rs) != 4 {
		t.Fatalf("wrapper pieces = %v, want two columns either side of the spanner", rs)
	}
	// The first piece keeps the top edge, the last the bottom edge: each side
	// is 25px of content and edge, 12.5px in each column.
	for i, want := range []Rect{{0, 0, 100, 12.5}, {100, 0, 100, 12.5}, {0, 22.5, 100, 12.5}, {100, 22.5, 100, 12.5}} {
		if !near(rs[i].X, want.X) || !near(rs[i].Y, want.Y) || !near(rs[i].W, want.W) || !near(rs[i].H, want.H) {
			t.Errorf("piece %d = %v, want %v", i, rs[i], want)
		}
	}
}

// A box that makes its own formatting context is not a spanner of the columns.
func TestMulticolSpannerInsideFormattingContext(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:200px;columns:2;column-gap:0"><div id=w style="overflow:hidden"><div id=s style="column-span:all;height:10px"></div></div></div></body>`, 400, 300)
	if got := len(p.Rects(byID(t, p, "w"))); got != 1 {
		t.Errorf("wrapper pieces = %d, want 1", got)
	}
	wantRect(t, p, "s", 0, 0, 100, 10)
}

// A block whose only content before its spanner is the spanner keeps its
// specified height for what follows: the columns below fill it.
func TestMulticolSpannerInBlockKeepsHeightForLaterColumns(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:2;column-gap:0;width:100px">`+
		`<div style="height:200px"><div style="column-span:all"></div></div></div>`, 600, 600)
	if h := rectOf(t, p, "m").H; h != 100 {
		t.Errorf("container height %v, want 100", h)
	}
}

// The bottom margin of a spanner that ends the container (only out-of-flow
// boxes follow it) does not add to the container's height.
func TestMulticolTrailingSpannerMarginCollapsesThrough(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="columns:2;width:200px"><div style="column-span:all;height:30px;margin-bottom:40px"></div>`+
		`<div style="position:absolute;top:0;right:0;width:5px;height:5px"></div></div>`, 600, 600)
	if h := rectOf(t, p, "m").H; h != 30 {
		t.Errorf("container height %v, want 30", h)
	}
}
