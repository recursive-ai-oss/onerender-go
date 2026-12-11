package onerender

import (
	"strings"
	"testing"
	"time"
)

// colPiece is the part of an element that shows in one column: its top and
// height relative to the column.
type colPiece struct{ y, h float64 }

// columnPieces returns, for each column fragment under the page root, the
// pieces of the element id that lie in it (none for a column it is not in).
func columnPieces(t *testing.T, p *Page, id string) [][]colPiece {
	t.Helper()
	node := byID(t, p, id)
	var cols []*Fragment
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragColumn {
			cols = append(cols, f)
			continue
		}
		stack = append(stack, f.Children...)
	}
	// Columns were collected last to first.
	for i, j := 0, len(cols)-1; i < j; i, j = i+1, j-1 {
		cols[i], cols[j] = cols[j], cols[i]
	}
	out := make([][]colPiece, len(cols))
	for i, c := range cols {
		type item struct {
			f *Fragment
			y float64
		}
		st := []item{{c, 0}}
		for len(st) > 0 {
			it := st[len(st)-1]
			st = st[:len(st)-1]
			if it.f.Kind == FragBox && it.f.Node == node && !it.f.cd().ghost {
				out[i] = append(out[i], colPiece{it.y, it.f.H})
			}
			for _, k := range it.f.Children {
				st = append(st, item{k, it.y + k.Y})
			}
		}
	}
	return out
}

func wantPieces(t *testing.T, p *Page, id string, want [][]colPiece) {
	t.Helper()
	got := columnPieces(t, p, id)
	if len(got) < len(want) {
		t.Fatalf("%s: %d columns, want at least %d", id, len(got), len(want))
	}
	for i, w := range want {
		if len(got[i]) != len(w) {
			t.Errorf("%s: column %d has pieces %v, want %v", id, i, got[i], w)
			continue
		}
		for k := range w {
			if !near(got[i][k].y, w[k].y) || !near(got[i][k].h, w[k].h) {
				t.Errorf("%s: column %d piece %d is %v, want %v", id, i, k, got[i][k], w[k])
			}
		}
	}
}

// A column flex container breaks between its items like a block does, and
// the item that carries on fills the rest of its column (CSS Flexbox 1
// section 12; CSS Fragmentation 3 section 5).
func TestMulticolFlexColumnBreaksBetweenItems(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="display:flex;flex-direction:column;width:50px">`+
		`<div id=a style="height:60px"></div><div id=b style="height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 60}}, {}})
	// The second item starts in the first column and goes on in the second.
	wantPieces(t, p, "b", [][]colPiece{{{60, 40}}, {{0, 60}}})
}

// Content of a box with a set height that runs past the box goes on in the
// columns after it, overflow columns included (CSS Fragmentation 3 section
// 4.1).
func TestMulticolOverflowOfSetHeightMakesColumns(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:0"><div style="height:100px"></div><div id=g style="height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "g", [][]colPiece{{}, {{0, 100}}})
}

// An absolutely positioned box keeps its offset from the containing block
// in the space the columns make together, so a break above it that leaves
// the bottom of a column empty does not move it to the next column.
func TestMulticolAbsoluteBoxKeepsItsColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative;width:50px"><div style="height:20px"></div>`+
		`<div style="height:100px;break-inside:avoid"></div>`+
		`<div id=o style="position:absolute;top:20px;height:80px;width:50px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{{20, 80}}, {}})
}

// An absolutely positioned box far below the in-flow content makes the
// columns it lands in, as many as its offset needs.
func TestMulticolAbsoluteBoxMakesOverflowColumns(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="position:relative"><div id=o style="position:absolute;top:300px;height:200px;width:50px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "o", [][]colPiece{{}, {}, {}, {{0, 100}}, {{0, 100}}})
}

// A break never falls inside a border: a box whose top border does not fit
// in what is left of the column starts the next one.
func TestMulticolBreaksNotInsideBorder(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:95px"></div><div id=b style="border:10px solid;height:50px"></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{0, 70}}})
}

// Positioned boxes placed absurdly far below, in great numbers, make no more
// columns than the limit allows and finish quickly.
func TestMulticolAbsoluteBoxesFarBelowAreBounded(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<div id=m style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto"><div style="position:relative">`)
	for i := 0; i < 300; i++ {
		sb.WriteString(`<div style="position:absolute;top:1000000000px;height:1000000000px;width:5px"><div style="position:absolute;top:50px;height:5000000px"></div></div>`)
	}
	sb.WriteString(`</div></div>`)
	start := time.Now()
	p := regressPage(t, sb.String(), 400, 300)
	if n := len(columnPieces(t, p, "m")); n > maxColumns {
		t.Fatalf("%d columns, limit %d", n, maxColumns)
	}
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("layout took %v", d)
	}
}

// column-height alone makes a multi-column container, and column-wrap: auto
// wraps its overflow into rows a row gap apart (CSS Multi-column 2 sections
// 2 and 4).
func TestMulticolColumnHeightWrapsIntoRows(t *testing.T) {
	p := regressPage(t, `<div id=m style="column-height:40px;row-gap:20px"><div style="height:80px"></div></div>`, 400, 300)
	if r := rectOf(t, p, "m"); !near(r.H, 100) {
		t.Errorf("container height = %v, want 100", r.H)
	}
}

// A positioned box whose static position is a break that ended its column
// early stays at the end of that column.
func TestMulticolStaticPositionAtEarlyBreakStaysInColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto;position:relative">`+
		`<div style="height:30px;width:50px"></div><div id=o style="position:absolute;height:70px;width:50px"></div>`+
		`<div style="height:80px;break-inside:avoid;width:50px"></div></div>`, 400, 300)
	if r := rectOf(t, p, "o"); !near(r.X, 0) || !near(r.Y, 30) {
		t.Errorf("box at %v,%v, want 0,30 (the first column)", r.X, r.Y)
	}
}

// Forced column breaks that make more columns than the container has leave
// the columns as tall as the tallest stretch between breaks, not as tall as
// all of them together (CSS Multi-column 1 section 7).
func TestMulticolForcedBreaksBeyondCountBalanceToTallest(t *testing.T) {
	p := regressPage(t, `<div id=m style="columns:2"><div style="break-before:column;height:20px"></div>`+
		`<div style="break-before:column;height:40px"></div><div style="break-before:column;height:100px"></div></div>`, 400, 300)
	if r := rectOf(t, p, "m"); !near(r.H, 100) {
		t.Errorf("container height = %v, want 100", r.H)
	}
}

// A table cell breaks between its children in columns, as a block does, so
// the part that does not fit goes on in the next column.
func TestMulticolTableCellBreaksBetweenChildren(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="display:table-cell"><div style="height:70px;width:50px"></div>`+
		`<div id=b style="height:100px;width:50px;break-inside:avoid"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{0, 100}}})
}

// A forced break on the item that comes first on screen in a column-reverse
// flex container is a break before the container's first row, wherever the
// item sits in the source (CSS Flexbox 1 section 12).
func TestMulticolReversedFlexForcedBreakAtVisualStart(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:50px;width:50px"></div>`+
		`<div style="display:flex;flex-direction:column-reverse;flex-wrap:wrap-reverse;height:150px">`+
		`<div style="height:50px;width:25px"></div><div style="height:50px;width:25px"></div>`+
		`<div id=top style="height:50px;width:25px;break-before:column"></div></div></div>`, 400, 300)
	wantPieces(t, p, "top", [][]colPiece{{}, {{0, 50}}})
}

// A break value on an item of a wrap-reverse row flex container applies to
// the line on screen that holds it, at that line's top edge: the lines stack
// upwards, but fragmentation runs down the screen (CSS Flexbox 1 section 12;
// observed in browsers).
func TestMulticolWrapReverseLineBreakIsAboveTheLine(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:50px;width:50px"></div>`+
		`<div style="display:flex;flex-flow:row-reverse wrap-reverse;height:200px">`+
		`<div style="height:100px;width:25px"></div><div style="height:100px;width:25px"></div>`+
		`<div style="height:50px;width:25px"></div><div id=mid style="height:50px;width:25px"></div>`+
		`<div id=top style="height:50px;width:25px;break-before:column"></div>`+
		`<div style="height:50px;width:25px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "top", [][]colPiece{{}, {{0, 50}}})
	wantPieces(t, p, "mid", [][]colPiece{{}, {{50, 50}}})
}

// An absolutely positioned box nested in one that ends in an earlier column
// still shows in the later columns it reaches (CSS Fragmentation 3 section
// 5.1).
func TestMulticolNestedAbsoluteBoxPastParentsEnd(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:5;column-gap:0;column-fill:auto">`+
		`<div style="height:130px"></div><div style="position:relative"><div style="height:370px"></div>`+
		`<div style="position:absolute;top:0;width:100%;height:100%">`+
		`<div style="position:absolute;width:100%;height:50%">`+
		`<div id=inner style="position:absolute;top:100%;width:100%;height:100%"></div></div></div></div></div>`, 400, 300)
	wantPieces(t, p, "inner", [][]colPiece{{}, {}, {}, {{15, 85}}, {{0, 100}}})
}

// A box with a set height that a break cuts early fills its column, so what
// is left of its height is its height less the whole column, and the box
// below it follows closer than the pushed content inside would put it (CSS
// Fragmentation 3 section 4.4).
func TestMulticolBoxBrokenEarlyConsumesItsColumn(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div id=a style="height:110px"><div style="height:80px"></div>`+
		`<div style="height:30px;overflow:hidden"></div></div>`+
		`<div id=b style="height:50px"></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{10, 50}}})
}

// A row flex container breaks between its lines, and a line with an item
// that may not break inside moves whole (CSS Flexbox 1 section 12).
func TestMulticolFlexLineWithUnbreakableItemMovesWhole(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:20px"></div><div style="display:flex">`+
		`<div id=a style="height:100px;width:25px"></div><div style="width:25px;break-inside:avoid"></div></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{}, {{0, 100}}})
}

// Balanced columns are never shorter than the tallest box that cannot break,
// even when that box makes the columns overflow (CSS Multi-column 1 section
// 7; CSS Fragmentation 3 section 4.1).
func TestMulticolBalanceKeepsTallestUnbreakableBox(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:100px;height:100px;columns:2;column-gap:0">`+
		`<div style="line-height:0"><span style="display:inline-block;width:50px;height:50px"></span>`+
		`<span style="display:inline-block;width:50px;height:100px"></span></div></div>`, 400, 300)
	var h float64
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragColumn {
			h = f.H
			continue
		}
		stack = append(stack, f.Children...)
	}
	if !near(h, 100) {
		t.Errorf("column height %v, want 100", h)
	}
}

// A shrink-to-fit multi-column container is as wide as its columns side by
// side, and a size-contained one still holds its gaps (CSS Multi-column 1
// section 3.4).
func TestMulticolShrinkToFitWidthHoldsAllColumns(t *testing.T) {
	p := regressPage(t, `<div id=m style="position:absolute;columns:3;column-gap:10px"><div style="width:40px;height:20px"></div></div>`+
		`<div id=c style="position:absolute;columns:3;column-gap:10px;contain:size"><div style="width:40px;height:20px"></div></div>`, 400, 300)
	for id, want := range map[string]float64{"m": 140, "c": 20} {
		r := p.Rects(byID(t, p, id))
		if len(r) == 0 || !near(r[0].W, want) {
			t.Errorf("%s: rects %v, want width %v", id, r, want)
		}
	}
}

// With column-wrap the columns of the last row balance, so the container is
// no taller than that row needs (CSS Multi-column 2 section 4).
func TestMulticolWrapLastRowBalances(t *testing.T) {
	p := regressPage(t, `<div id=m style="width:100px;columns:2;column-gap:0;column-wrap:wrap;height:50px">`+
		`<div style="height:180px"></div></div>`, 400, 300)
	r := p.Rects(byID(t, p, "m"))
	if len(r) == 0 || !near(r[0].H, 50) {
		t.Fatalf("rects %v", r)
	}
	var hs []float64
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragColumn {
			hs = append(hs, f.H)
			continue
		}
		stack = append(stack, f.Children...)
	}
	// Collected last to first: the last row holds the shorter columns.
	if len(hs) != 4 || !near(hs[0], 40) || !near(hs[3], 50) {
		t.Errorf("column heights (last first) %v, want 40 40 50 50", hs)
	}
}

// A box that carries on past a break ends where its column does, even when a
// margin at the break put the content below it further down (CSS
// Fragmentation 3 sections 4.4 and 5.2).
func TestMulticolBoxCarryingOnFillsColumnWhenMarginPushesNext(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:2;column-gap:0;column-fill:auto">`+
		`<div id=a style="display:flow-root"><div style="height:70px;margin-bottom:50px"></div><div style="height:100px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{{0, 100}}, {{0, 100}}})
}

// A break between monolithic children that hang below a box of a set height is
// a poor one: a break before the box, which keeps the avoid rule below it, wins
// (CSS Fragmentation 3 section 4.4).
func TestMulticolBreakInOverflowOfMonolithicChildrenIsLastChoice(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:150px;columns:2;column-gap:0;column-fill:auto">`+
		`<div style="height:100px"></div>`+
		`<div id=a style="height:10px"><div style="height:20px;contain:size"></div><div style="height:20px;contain:size"></div></div>`+
		`<div id=b style="break-before:avoid;break-inside:avoid;height:90px"></div></div>`, 400, 300)
	wantPieces(t, p, "a", [][]colPiece{{}, {{0, 10}}})
	wantPieces(t, p, "b", [][]colPiece{{}, {{10, 90}}})
}

// An avoid on the first item of a later line of a wrapping column flex
// container is one on the container's start, so the block before the
// container moves on with it when the container does not fit the column
// (observed in browsers).
func TestMulticolColumnFlexLineStartAvoidHoldsContainerToPreviousBlock(t *testing.T) {
	p := regressPage(t, `<div style="width:100px;height:100px;columns:5;column-gap:0;column-fill:auto">`+
		`<div style="height:50px;width:20px"></div><div id=b style="height:50px;width:20px"></div>`+
		`<div style="display:flex;flex-direction:column;flex-wrap:wrap;height:400px">`+
		`<div style="height:50px;width:10px"></div><div style="height:50px;width:10px"></div><div style="height:250px;width:10px"></div>`+
		`<div style="height:100px;width:10px;break-before:avoid"></div><div style="height:50px;width:10px"></div></div></div>`, 400, 300)
	wantPieces(t, p, "b", [][]colPiece{{}, {{0, 50}}})
}
