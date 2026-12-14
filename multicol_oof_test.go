package onerender

import "testing"

// An absolutely positioned box at the very end of the flow starts in the
// column the flow ended in, not the one after it, and carries on in the next
// (CSS Position 3 section 3.1 in a fragmented context).
func TestMulticolAbsoluteBoxAtEndOfFlowStartsInLastColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:40px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:20px"></div><div style="position:relative">`+
		`<div id=o style="position:absolute;width:40px;height:30px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{20, 20}}, {{0, 10}}})
}

// A fixed box whose containing block is the viewport has the static position
// of the same point in an absolutely positioned box that the columns
// fragment: the end of the box's last piece when it falls past it.
func TestMulticolFixedStaticPositionInFragmentedAbsolute(t *testing.T) {
	p := regressPage(t, `<div style="width:50px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative"><div style="height:400px"></div>`+
		`<div style="position:absolute;width:25px;height:400px"><div style="height:400px"></div>`+
		`<div id=f style="position:fixed;width:10px;height:10px"></div></div></div></div>`, 400, 300)
	m := p.Rects(byID(t, p, "f"))
	if len(m) != 1 || !near(m[0].X, 175) {
		t.Fatalf("fixed box = %v, want one at the last column (x = 175)", m)
	}
	if !near(m[0].Y, 100) {
		t.Errorf("fixed box y = %v, want the column's end (100)", m[0].Y)
	}
}

// A strip holding only a positioned box still gives it the static position
// of the column it would have started in.
func TestMulticolOnlyPositionedChildKeepsStaticPosition(t *testing.T) {
	p := regressPage(t, `<div style="height:30px"></div><div style="columns:2;width:100px;height:100px">`+
		`<div style="position:absolute"><div style="columns:2"><div id=g style="position:absolute;width:20px;height:20px"></div></div></div></div>`, 400, 300)
	m := p.Rects(byID(t, p, "g"))
	if len(m) != 1 || !near(m[0].Y, 30) {
		t.Fatalf("box = %v, want it at y = 30 where the columns start", m)
	}
}

// A positioned box whose parent lies below the column it shows in is placed
// from the column's end, so a box above its parent reaches into it.
func TestMulticolAbsoluteBoxAboveParentBelowColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:200px;width:50px"></div><span style="position:relative">`+
		`<div id=o style="position:absolute;top:-200px;height:200px;width:50px"></div></span></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// The lines of a wrapping column flex container break on their own: an item
// that a column end would cut starts the next column, and the items after it
// in its line follow, while the other lines are not moved (CSS Flexbox 1
// section 12; CSS Fragmentation 3 section 4).
func TestMulticolWrappedColumnFlexLinesBreakApart(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="display:flex;flex-direction:column;flex-wrap:wrap;height:200px">`+
		`<div style="line-height:0;width:25px"><div style="display:inline-block;width:25px;height:80px"></div><div style="display:inline-block;width:25px;height:30px"></div></div>`+
		`<div id=b style="width:25px;height:50px"></div><div id=c style="width:25px;height:20px"></div>`+
		`<div style="line-height:0;width:25px"><div style="display:inline-block;width:25px;height:30px"></div><div style="display:inline-block;width:25px;height:80px"></div></div>`+
		`<div id=d style="width:25px;height:10px"></div><div id=e style="width:25px;height:10px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{30, 50}}})
	wantPieces(t, p, "c", [][]colPiece{{}, {{80, 20}}})
	wantPieces(t, p, "d", [][]colPiece{{}, {{80, 10}}})
	wantPieces(t, p, "e", [][]colPiece{{}, {{90, 10}}})
}

// A table header that avoids breaking inside is drawn again at the top of
// each column the table carries on in, and takes room from the rows below it
// (CSS Tables 3 section 3.2).
func TestMulticolTableHeaderRepeatsInColumns(t *testing.T) {
	p := regressPage(t, `<div style="columns:4;column-fill:auto;column-gap:0;width:100px;height:100px">`+
		`<div style="display:table"><div style="display:table-header-group;break-inside:avoid"><div style="height:20px"></div></div>`+
		`<div id=b style="width:25px;height:320px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{{20, 80}}, {{20, 80}}, {{20, 80}}, {{20, 80}}})
}

// Positioned boxes that are all there is below the flow count toward the
// height balanced columns share, and fragment across them.
func TestMulticolBalancesAroundAbsoluteOnlyContent(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:100px;columns:4;column-gap:0"><div style="position:relative">`+
		`<div id=o style="position:absolute;width:25px;height:400px"></div></div></div>`, 400, 300)
	if r := rectOf(t, p, "m"); !near(r.H, 100) {
		t.Errorf("columns are %v tall, want 100", r.H)
	}
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}, {{0, 100}}, {{0, 100}}})
}

// A box with a line in it that sticks out of a zero-height container does not
// ask for a column of its own for the part below: only positioned boxes
// fragment past the flow.
func TestMulticolZeroHeightKeepsLineInFirstColumn(t *testing.T) {
	p := regressPage(t, `<div style="column-width:100px;width:300px;height:0">`+
		`<div id=c style="width:100px;height:100px;font:100px/1 sans-serif">X</div></div>`, 400, 300)
	if m := p.Rects(byID(t, p, "c")); len(m) != 1 {
		t.Errorf("child has %d pieces, want 1", len(m))
	}
}

// A positioned box with size containment is monolithic: balancing around
// positioned boxes does not cut it (CSS Containment 1 section 3.1).
func TestMulticolMonolithicAbsoluteIsNotBalancedAround(t *testing.T) {
	p := regressPage(t, `<div style="width:300px;columns:3"><div style="position:relative">`+
		`<div id=o style="position:absolute;contain:size;width:100px;height:100px"></div></div></div>`, 400, 300)
	if m := p.Rects(byID(t, p, "o")); len(m) != 1 {
		t.Errorf("box has %d pieces, want 1", len(m))
	}
}

// An absolutely positioned box that columns cut breaks by its own rules: a
// child that avoids breaking inside moves whole to the next column, and the
// room it leaves unused stays part of the box, which is placed from the
// unbroken height but ends as tall as its pieces need (CSS Fragmentation 3
// section 5.1).
func TestMulticolAbsoluteBoxKeepsRoomLeftByAvoidedBreak(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative;height:190px;width:50px">`+
		`<div id=o style="position:absolute;bottom:0;width:50px">`+
		`<div style="height:90px"></div><div id=k style="height:50px;break-inside:avoid"></div><div style="height:50px"></div>`+
		`</div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{0, 100}}, {{0, 100}}})
	wantPieces(t, p, "k", [][]colPiece{{}, {{0, 50}}})
}

// Balanced columns grow until a positioned box that starts where the flow
// ends fits in them too, instead of stopping at the height the in-flow
// content alone needs (CSS Multi-column 1 sections 5.1 and 7).
func TestMulticolBalanceHoldsPositionedBoxAtEndOfFlow(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:200px;columns:2;column-gap:0">`+
		`<div style="height:100px"></div><div style="position:relative;height:100px">`+
		`<div style="position:absolute;height:100px"></div></div>`+
		`<div style="position:relative"><div id=o style="position:absolute;height:100px;width:10px"></div></div></div>`, 400, 400)
	m := p.Rects(byID(t, p, "m"))
	if len(m) != 1 || !near(m[0].H, 200) {
		t.Fatalf("container = %v, want one 200 tall", m)
	}
}

// A positioned box whose containing block is an inline box that columns
// split breaks with the columns like any other box: it is cut at the end of
// the column it starts in and resumes at the start of the next, in a
// vertical writing mode along the horizontal block axis (CSS Fragmentation 3
// section 5.1).
func TestMulticolInlineContainingBlockBoxBreaksAcrossColumns(t *testing.T) {
	const box = `<div><span style="position:relative"><div style="block-size:200px;inline-size:50px"></div>` +
		`<div id=o style="position:absolute;inline-size:50px;block-size:200px;inset-block-start:0;inset-inline-start:0"></div></span></div></div>`
	cases := []struct {
		name, open string
		want       []Rect
	}{
		{"horizontal", `<div style="columns:2;column-fill:auto;height:100px;width:100px;column-gap:0">`, []Rect{{0, 0, 50, 100}, {50, 0, 50, 100}}},
		{"vertical-rl", `<div style="writing-mode:vertical-rl;columns:2;column-fill:auto;height:100px;width:100px;column-gap:0">`, []Rect{{0, 0, 100, 50}, {0, 50, 100, 50}}},
	}
	for _, c := range cases {
		p := regressPage(t, c.open+box, 400, 300)
		got := p.Rects(byID(t, p, "o"))
		if len(got) != len(c.want) {
			t.Errorf("%s: pieces %v, want %v", c.name, got, c.want)
			continue
		}
		for i, w := range c.want {
			g := got[i]
			if !near(g.X, w.X) || !near(g.Y, w.Y) || !near(g.W, w.W) || !near(g.H, w.H) {
				t.Errorf("%s: piece %d = %v, want %v", c.name, i, g, w)
			}
		}
	}
}
