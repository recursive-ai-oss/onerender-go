package onerender

import (
	"fmt"
	"testing"
)

// The root element takes part in positioning like any other box: absolute and
// fixed place it in the initial containing block, relative shifts it (CSS 2.2
// sections 9.3, 9.4.3 and 10.1).
func TestRootElementPositions(t *testing.T) {
	st := `;left:100px;top:100px;width:100px;height:100px;border:10px solid black`
	p := newTestPage(t, `<html id=r style="position:absolute`+st+`"><body style="margin:0"></body></html>`, 800, 600)
	wantRect(t, p, "r", 100, 100, 120, 120)
	p = newTestPage(t, `<html id=r style="position:fixed`+st+`"><body style="margin:0"></body></html>`, 800, 600)
	wantRect(t, p, "r", 100, 100, 120, 120)
	p = newTestPage(t, `<html id=r style="position:relative;left:30px;top:20px"><body id=b style="margin:0;height:50px"></body></html>`, 800, 600)
	wantRect(t, p, "b", 30, 20, 800, 50)
}

// A table root holds absolutely positioned children against the initial
// containing block.
func TestRootTablePositionedBody(t *testing.T) {
	p := newTestPage(t, `<html style="display:table"><body id=b style="position:absolute;left:100px;top:100px;width:100px;height:100px;margin:0;border:10px solid black"></body></html>`, 800, 600)
	wantRect(t, p, "b", 100, 100, 120, 120)
}

// A percentage width of a replaced box is of the containing block, not of the
// room between the offsets; over-constrained in a right-to-left containing
// block the left offset gives way (CSS 2.2 section 10.3.8).
func TestAbsReplacedPercentWidthAndOverConstraint(t *testing.T) {
	cb := `<div style="position:relative;width:200px;height:100px;direction:%s">%s</div>`
	p := newTestPage(t, `<body style="margin:0">`+fmt.Sprintf(cb, "ltr", `<input id=a style="position:absolute;left:50px;width:50%;height:10px;border:0;padding:0">`), 400, 200)
	wantRect(t, p, "a", 50, 0, 100, 10)
	p = newScriptPage(t, `<body style="margin:0">`+fmt.Sprintf(cb, "ltr", `<canvas id=a style="position:absolute;left:50px;right:0;width:50%;height:10px;border:0;padding:0"></canvas>`), 400, 200)
	wantRect(t, p, "a", 50, 0, 100, 10)
	p = newTestPage(t, `<body style="margin:0">`+fmt.Sprintf(cb, "rtl", `<input id=a style="position:absolute;left:10px;right:20px;margin:0 8px 0 4px;width:50px;height:10px;border:0;padding:0">`), 400, 200)
	wantRect(t, p, "a", 200-20-8-50, 0, 50, 10)
}

// Both margins auto and no room: the margin at the start side of the
// containing block's direction is zero, the other takes the negative rest.
func TestAbsAutoMarginsOverConstrained(t *testing.T) {
	for _, c := range []struct {
		dir  string
		want float64
	}{{"ltr", 100}, {"rtl", 0}} {
		p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:200px;height:200px;direction:`+c.dir+`"><div id=a style="position:absolute;left:100px;right:100px;width:100px;height:10px;margin-left:auto;margin-right:auto"></div></div></body>`, 400, 300)
		wantRect(t, p, "a", c.want, 0, 100, 10)
	}
}

// Auto margins of a box with both vertical offsets share the free space
// equally even when it is negative (CSS 2.2 section 10.6.4), and a table with
// an automatic height keeps its content height between them.
func TestAbsVerticalAutoMargins(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:100px;height:100px"><div id=a style="position:absolute;top:50%;bottom:50%;width:100px;height:100px;margin:auto"></div></div></body>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 100, 100)
	p = newTestPage(t, `<body style="margin:0"><div style="position:relative;width:100px;height:200px"><div id=a style="display:table;position:absolute;top:0;bottom:0;margin:auto;width:100px"><div style="width:100px;height:100px"></div></div></div></body>`, 400, 300)
	wantRect(t, p, "a", 0, 50, 100, 100)
}

// A box centred on its static position in a flex container may use the room
// on both sides of that position.
func TestAbsFlexCenteredShrinkToFit(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:relative;display:flex;width:100px;height:100px"><div style="flex:1;display:flex;justify-content:center;margin:10px;height:100px"><div id=a style="position:absolute;top:0"><div style="display:inline-block;width:50px"></div> <div style="display:inline-block;width:50px"></div></div></div></div></body>`, 400, 300)
	r := rectOf(t, p, "a")
	if !near(r.X, 0) || !near(r.W, 100) {
		t.Errorf("#a = %v, want x 0 and width 100", r)
	}
}

// A block-level absolutely positioned box among inline content ignores
// floats that sit on the same line.
func TestAbsBlockStaticPositionIgnoresFloats(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="line-height:20px">&nbsp; <div id=a style="position:absolute;width:20px;height:20px"></div> <div style="float:left;width:200px;height:50px"></div></div></body>`, 400, 300)
	wantRect(t, p, "a", 0, 20, 20, 20)
}

// A box inside an inline-block that a positioned inline box encloses has that
// inline box as its containing block (CSS 2.2 section 10.1).
func TestAbsInsideAtomicInPositionedInline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div style="position:relative;margin-top:40px">x<span id=s style="position:relative">tl<div style="display:inline-block;width:30px;height:10px"><div id=a style="position:absolute;left:0;top:0;width:10px;height:10px"></div></div></span></div></body>`, 400, 300)
	s, a := rectOf(t, p, "s"), rectOf(t, p, "a")
	if !near(a.X, s.X) || !near(a.Y, s.Y) {
		t.Errorf("#a at (%v, %v), want the inline box's corner (%v, %v)", a.X, a.Y, s.X, s.Y)
	}
}

// Relatively positioned table cells move, with a percentage offset taken from
// the row's specified height, and a row group's from the table's.
func TestRelativeTableParts(t *testing.T) {
	base := `<body style="margin:0"><table style="border-spacing:0%s"><tbody%s><tr%s><td id=c style="padding:0%s"><div style="width:50px;height:50px"></div></td></tr></tbody></table></body>`
	p := newTestPage(t, fmt.Sprintf(base, "", "", "", ";position:relative;left:100px"), 400, 300)
	wantRect(t, p, "c", 100, 0, 50, 50)
	p = newTestPage(t, fmt.Sprintf(base, "", "", "", ";position:relative;top:100%"), 400, 300)
	wantRect(t, p, "c", 0, 0, 50, 50)
	p = newTestPage(t, fmt.Sprintf(base, "", "", ` style="height:10px"`, ";position:relative;top:100%"), 400, 300)
	wantRect(t, p, "c", 0, 10, 50, 50)
	p = newTestPage(t, fmt.Sprintf(base, ";height:10px", ` id=g style="position:relative;top:100%"`, "", ""), 400, 300)
	wantRect(t, p, "g", 0, 10, 50, 50)
}

// A table clips what overflows it when its overflow is hidden.
func TestTableOverflowHiddenClips(t *testing.T) {
	p := newTestPage(t, `<table id=t style="overflow:hidden;width:50px;table-layout:fixed"><tr><td><div style="width:200px;height:10px;background:red"></div></td></tr></table>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := len(itemsOf(p, l, "t", ItemPushClipRect)); n == 0 {
		t.Error("table with overflow: hidden pushes no clip")
	}
}

// A form control with both offsets of an axis and an automatic size on it
// fills the space between them (CSS Position 3 section 5.5).
func TestAbsSemiReplacedStretch(t *testing.T) {
	for _, el := range []string{`<input id=a type=text>`, `<input id=a type=button value=x>`, `<select id=a><option>s</option></select>`, `<textarea id=a>t</textarea>`, `<progress id=a value=0.4></progress>`, `<meter id=a value=0.4></meter>`} {
		p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:150px;height:100px">`+
			`<style>#a{position:absolute;margin:0;box-sizing:border-box;top:3px;right:3px;bottom:3px;left:3px;width:auto;height:auto}</style>`+el+`</div></body>`, 400, 300)
		r := rectOf(t, p, "a")
		if !near(r.X, 3) || !near(r.W, 144) || !near(r.H, 94) {
			t.Errorf("%s = %v, want x 3, width 144, height 94", el, r)
		}
	}
}

// An inline box split around a block is the containing block through its
// first piece to its last, wherever the pieces are (CSS 2.2 section 10.1).
func TestAbsInPositionedInlineSplitByBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div id=c style="height:100px;width:100px"><div style="height:60px"></div> B <span style="position:relative"> <div></div> AA <div id=a style="position:absolute;top:-60px;width:100px;height:100px"></div></span></div></body>`, 400, 300)
	r := rectOf(t, p, "a")
	if !near(r.Y, 0) || !near(r.H, 100) {
		t.Errorf("#a = %v, want its top at the first piece's top minus 60, which is 0", r)
	}
}

// A replaced block next to a float stays in the room the float leaves for a
// minimum or maximum width that stretches (CSS Sizing 4 section 4.1); the
// containing block's full width is only for percentages of positioned boxes.
func TestReplacedStretchBesideFloat(t *testing.T) {
	p := newScriptPage(t, `<body style="margin:0"><div style="width:200px;margin-left:-100px"><div style="float:left;width:100px;height:75px"></div><canvas id=a style="display:flow-root;height:25px;width:0;min-width:stretch"></canvas><canvas id=b style="display:flow-root;height:25px;width:1000px;max-width:stretch"></canvas></div></body>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 100, 25)
	wantRect(t, p, "b", 0, 25, 100, 25)
}

// An inline box that contains a block, in a multi-column container, is the
// containing block through its first piece to its last, across the columns.
func TestAbsInSplitInlineInColumns(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div style="width:320px;height:60px;columns:2;column-gap:0;column-fill:auto">XX <span style="position:relative">XXXX<br><div style="width:160px;height:20px"></div>XXXXX<br>XXXXXXXX<br>XXXXX<div id=a style="position:absolute;inset:0"></div></span></div></body>`, 800, 600)
	r := rectOf(t, p, "a")
	if r.W >= 800 || r.H >= 600 || r.W == 0 {
		t.Errorf("#a = %v, want a rectangle of the inline box's pieces, not the page", r)
	}
}

// A table with overflow hidden that continues on the next page clips up to
// the page edge: its bottom border is not drawn at the cut, so it takes no
// room from the clip (CSS Fragmentation 3 section 5.3).
func TestClipReachesTheCutOfAContinuedTable(t *testing.T) {
	_, d := paginateHTML(t, `<style>body{margin:0}tr{height:150px}</style><table style="overflow:hidden;border:5px solid red;border-spacing:0"><tr><td>a</td></tr><tr><td>b</td></tr><tr><td>c</td></tr></table>`, 200, 100, [4]float64{})
	if len(d.Pages) < 2 {
		t.Fatalf("%d pages, want the table to continue", len(d.Pages))
	}
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range l.Items() {
		if it.Kind == ItemPushClipRect && it.Rect.H > 0 {
			found = true
			if !near(it.Rect.Y+it.Rect.H, 100) {
				t.Errorf("clip %v ends at %v, want the page edge 100", it.Rect, it.Rect.Y+it.Rect.H)
			}
		}
	}
	if !found {
		t.Error("no clip on the first page")
	}
}
