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
			if it.f.Kind == FragBox && it.f.Node == node && !it.f.ghost {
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
