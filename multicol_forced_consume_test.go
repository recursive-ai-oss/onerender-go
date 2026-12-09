package onerender

import "testing"

// A box with a set block size that a forced break cuts uses up the rest of
// the fragmentainer, so what is left of its size is what it had less that,
// and what follows it moves up (CSS Fragmentation 3 sections 5.1 and 5.3).
func TestMulticolForcedBreakConsumesSetHeight(t *testing.T) {
	p := regressPage(t, `<div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div id=x style="height:150px"><div style="height:50px"></div><div style="height:100px;break-before:column"></div></div>`+
		`<div id=y style="height:20px"></div></div>`, 400, 300)
	wantPieces(t, p, "x", [][]colPiece{{{0, 100}}, {{0, 50}}})
	wantPieces(t, p, "y", [][]colPiece{nil, {{50, 20}}})
}

// An absolutely positioned box that sits where it would in the flow moves up
// with the content below the box that gave room back.
func TestMulticolForcedBreakMovesStaticAbsolute(t *testing.T) {
	p := regressPage(t, `<div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px;position:relative">`+
		`<div style="height:150px"><div style="height:50px"></div><div style="height:100px;break-before:column"></div></div>`+
		`<div id=a style="position:absolute;width:10px;height:10px"></div></div>`, 400, 300)
	r, ok := p.BoundingClientRect(byID(t, p, "a"))
	if !ok || r.X != 50 || r.Y != 50 {
		t.Fatalf("abs box at %v (%v), want the second column 50px down", r, ok)
	}
}

// The margin after a forced break between flex items stays, and fills
// fragmentainers when it is taller than one (CSS Fragmentation 3 section 5.2).
func TestMulticolFlexColumnForcedBreakKeepsMargin(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;column-gap:0;column-fill:auto;width:80px;height:100px">`+
		`<div style="display:flex;flex-direction:column"><div style="height:50px"></div>`+
		`<div id=b style="height:50px;margin-top:100px;break-before:column"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{nil, nil, {{0, 50}}})
}

// A forced break before a box that already starts a fragmentainer breaks
// nothing: the break inside the item before it filled the first column and
// moved the content of the second to its top (CSS Fragmentation 3 section 3.1).
func TestMulticolForcedBreakAtColumnStartIsIgnored(t *testing.T) {
	p := regressPage(t, `<div style="columns:3;column-gap:0;column-fill:auto;width:90px;height:100px">`+
		`<div style="display:flex;flex-direction:column"><div style="height:100px"><div style="height:50px"></div>`+
		`<div style="height:10px;break-before:column"></div></div>`+
		`<div id=c style="height:50px;margin-top:10px;break-before:column"></div></div></div>`, 400, 300)
	wantPieces(t, p, "c", [][]colPiece{nil, {{10, 50}}})
}

// A line that cannot break ends the fragmentainer where it ends when the
// block holding it has block size left below it, which carries on in the next
// one (CSS Fragmentation 3 section 4.4).
func TestMulticolOverflowEndsWhereUnbreakableBoxEnds(t *testing.T) {
	p := regressPage(t, `<div style="columns:3;column-gap:0;column-fill:auto;width:300px;height:50px">`+
		`<div style="height:120px"><div style="display:inline-block;vertical-align:top;width:100px;height:100px"></div></div>`+
		`<div id=w style="margin-top:-20px;height:20px"></div></div>`, 400, 300)
	wantPieces(t, p, "w", [][]colPiece{nil, {{0, 20}}})
}

// The containing block of an absolutely positioned box inside an inline box
// that a block splits starts where the first piece of that box does, even
// when that piece holds no line (CSS 2.2 section 10.1).
func TestAbsoluteInSplitInlineStartsAtFirstPiece(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:200px"><div style="height:50px"></div>`+
		`<span style="position:relative"><div style="height:50px"></div>`+
		`<div id=a style="position:absolute;top:0;width:10px;height:10px"></div></span></div>`, 400, 300)
	r, ok := p.BoundingClientRect(byID(t, p, "a"))
	if !ok || r.Y != 50 {
		t.Fatalf("abs box at %v (%v), want y 50", r, ok)
	}
}
