package onerender

import (
	"fmt"
	"testing"
)

// listRects returns the rectangles of the filled items of a page's display
// list with the given fill colour, as "x,y,w,h" strings in paint order.
func listRects(t *testing.T, p *Page, r, g, b float32) []string {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, it := range l.Items() {
		c := it.Paint.Color
		if c.R == r && c.G == g && c.B == b {
			out = append(out, fmt.Sprintf("%g,%g,%g,%g", it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H))
		}
	}
	return out
}

// The gaps between the items of a column flex container stay against the
// items a column break moved up: the break drops the gap that meets the end
// of the column, and what follows moves with it (CSS Fragmentation 3 section
// 5.2; CSS Gap Decorations 1 section 3).
func TestFlexGapRuleFollowsItemsMovedByBreak(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:2;column-gap:10px;column-fill:auto;height:175px;width:350px">
<div style="display:flex;flex-flow:column wrap;width:170px;height:290px;row-gap:10px;column-gap:10px;row-rule:10px solid blue;column-rule:10px solid rgb(255,0,0)">
<div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div><div style="width:50px;height:50px"></div>
</div></div></body>`, 400, 300)
	got := listRects(t, p, 0, 0, 1)
	// The rest of each line is in the second column, where the rule lies 50px
	// below its top.
	foundSecond := false
	for _, r := range got {
		if r == "180,50,50,10" {
			foundSecond = true
		}
		if r == "180,55,50,10" {
			t.Errorf("rule in the second column is 5px too low: %v", got)
		}
	}
	if !foundSecond {
		t.Errorf("no rule at 180,50 in the second column: %v", got)
	}
}

// A gutter between the lines of a column flex container runs on to the end
// of the container from the bottom edge of the column before, even where the
// break dropped a gap and the items after it start lower.
func TestFlexLineGutterRunsFromColumnEdge(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="columns:2;height:150px;column-width:100px;width:330px">
<div style="border:2px solid gray;display:flex;column-gap:10px;row-gap:20px;width:90px;flex-wrap:wrap;flex-direction:column;height:200px;align-items:center;justify-content:center;column-rule:10px solid rgb(0,0,255);row-rule:20px solid gold">
<div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div>
<div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div><div style="width:30px;height:30px"></div>
</div></div></body>`, 400, 300)
	got := listRects(t, p, 0, 0, 1)
	want := []string{"42,2,10,100", "215,0,10,100"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("column rules = %v, want %v", got, want)
	}
}

// A gap that falls at a column break carries no rule: the item after it
// starts the next column (CSS Fragmentation 3 section 5.2).
func TestFlexGapAtColumnBreakHasNoRule(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="columns:2;height:90px;column-width:100px;width:330px">
<div style="border:2px solid gray;display:flex;column-gap:10px;row-gap:10px;width:90px;flex-wrap:wrap;height:170px;column-rule:10px solid blue;row-rule:10px solid rgb(255,215,0);flex-direction:column">
<div style="width:30px;height:30px;break-before:avoid-column">1</div><div style="width:30px;height:30px;break-before:avoid-column">2</div><div style="width:30px;height:30px;break-before:avoid-column">3</div><div style="width:30px;height:30px;break-before:avoid-column">4</div>
</div></div></body>`, 400, 300)
	got := listRects(t, p, 1, 215.0/255, 0)
	if len(got) != 2 {
		t.Errorf("row rules = %v, want one in each column", got)
	}
}
