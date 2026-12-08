package onerender

import (
	"fmt"
	"testing"
)

// A forced break in a one-column container makes an overflow column, and the
// columns are as tall as the tallest stretch between forced breaks (CSS
// Multi-column 1 section 7).
func TestMulticolOneColumnForcedBreakHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=m style="width:50px;columns:1;column-gap:0">`+
		`<div style="height:100px;break-after:column"></div><div style="height:100px"></div></div></body>`, 400, 400)
	wantRect(t, p, "m", 0, 0, 50, 100)
}

// The height of a block that a spanner splits is shared among its pieces: each
// takes the room its content needs and the last one what is left, which may be
// less than its content needs.
func TestMulticolSpannerSharesBlockHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:200px;columns:1;column-fill:auto">`+
		`<div id=c style="height:250px"><div style="height:100px"></div><div style="column-span:all;height:50px"></div>`+
		`<div style="height:100px"></div><div style="column-span:all;height:50px"></div><div style="height:100px"></div></div></div></body>`, 400, 600)
	rs := p.Rects(byID(t, p, "c"))
	if len(rs) != 3 {
		t.Fatalf("pieces = %v, want 3", rs)
	}
	for i, h := range []float64{100, 100, 50} {
		if !near(rs[i].H, h) {
			t.Errorf("piece %d height %v, want %v", i, rs[i].H, h)
		}
	}
}

// Columns before a spanner are no taller than the container's height leaves
// room for.
func TestMulticolSpannerSegmentLimitedByHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><article id=m style="column-count:2;width:400px;height:200px;border:5px solid">`+
		`<div id=a style="height:300%">a</div><div id=s style="column-span:all;height:25%">s</div><div style="height:100%">b</div></article></body>`, 800, 800)
	// The columns before the spanner are as tall as the container is, so 600px
	// of content fill three of them.
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) != 3 || !near(rs[0].H, 200) {
		t.Errorf("pieces of a = %v, want three columns 200px tall", rs)
	}
}

// The last part of a nested container that carries on in later outer columns
// balances its own columns.
func TestMulticolNestedLastFragmentBalances(t *testing.T) {
	var lines string
	for i := 0; i < 17; i++ {
		lines += fmt.Sprintf(`<div id=b%d style="height:20px"></div>`, i)
	}
	p := newTestPage(t, `<body style="margin:0"><div style="width:800px;height:100px;columns:4;column-fill:auto;column-gap:0">`+
		`<div style="height:300px;columns:2;column-gap:0">`+lines+`</div></div></body>`, 900, 600)
	// 17 lines: five and five in the first outer column, then seven balanced as
	// four and three in the second; the fifteenth starts the second inner column.
	if r := rectOf(t, p, "b13"); !near(r.X, 200) {
		t.Errorf("b13 x = %v, want 200 (first inner column of the second outer column)", r.X)
	}
	if r := rectOf(t, p, "b14"); !near(r.X, 300) {
		t.Errorf("b14 x = %v, want 300 (second inner column of the second outer column)", r.X)
	}
}

// A box a column flex container aligns at its end has its static position in
// the column where that is, not in the first.
func TestMulticolFlexEndStaticPositionColumn(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;height:100px;columns:4;column-gap:0;position:relative">`+
		`<div style="width:50px;height:400px;display:flex;flex-direction:column;justify-content:flex-end">`+
		`<div id=a style="position:absolute;width:25px;height:100px"></div><div style="height:100px"></div></div></div></body>`, 400, 400)
	wantRect(t, p, "a", 75, 0, 25, 100)
}

// Forced breaks between the items of a wrapping column flex container with a
// height of its own do not make it taller: what runs past the last column
// overflows it.
func TestMulticolParallelForcedBreaksKeepContainerHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div id=f style="display:flex;flex-direction:column;flex-wrap:wrap;width:50px;height:200px">`+
		`<div style="height:10px;width:25px"></div><div style="height:100px;width:25px;break-before:column"></div>`+
		`<div style="height:50px;width:25px"></div><div style="height:100px;width:25px;break-before:column"></div></div></div></body>`, 400, 400)
	sum := 0.0
	for _, r := range p.Rects(byID(t, p, "f")) {
		sum += r.H
	}
	if !near(sum, 200) {
		t.Errorf("container fragments total %v, want 200", sum)
	}
}

// What a box with a height of its own overflows is no place to cut the flow
// while the flow itself has one: the item that may not break inside moves on.
func TestMulticolOverflowOfSizedBoxIsNotABreak(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;height:150px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="width:50px;height:75px"></div><div style="width:50px;height:25px"></div>`+
		`<div id=c style="width:50px;height:25px"><div style="height:100px"></div></div>`+
		`<div id=d style="height:55px;break-before:avoid;break-inside:avoid"></div></div></body>`, 400, 400)
	// D may not break and may not leave C behind, so both start the second column.
	wantRect(t, p, "d", 50, 25, 50, 55)
}
