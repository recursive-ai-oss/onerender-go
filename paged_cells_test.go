package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// pageBoxes returns where the element with the given id is on the pages of
// src, laid out on 300px by 300px pages.
func pageBoxes(t *testing.T, src, id string) ([]PageFragment, *PagedDocument) {
	t.Helper()
	p, pd := paginateHTML(t, `<style>body{margin:0;font:10px/20px sans-serif}td{padding:0}table{width:100%;border-collapse:collapse}</style>`+src, 300, 300, [4]float64{})
	el := p.Document().ElementByID(id)
	return pd.Fragments(p.NodeOf(el)), pd
}

// A cell a page break cuts shows its content from its top, and the row of a
// cell that spans rows carries on with it.
func TestPagedCutCells(t *testing.T) {
	src := `<div style="height:277px"></div><table><tr id="row"><td rowspan="2" style="width:100px"><div id="span" style="height:37px">w</div></td><td><div style="height:23px"></div></td></tr><tr id="next"><td><div style="height:100px"></div></td></tr></table>`
	span, _ := pageBoxes(t, src, "span")
	if len(span) != 2 || span[0].Box.Y != 277 || span[0].Box.H != 23 || span[1].Box.Y != 0 || span[1].Box.H != 14 {
		t.Errorf("content of the spanning cell: %+v", span)
	}
	row, _ := pageBoxes(t, src, "row")
	if len(row) != 2 || row[1].Box.W != 100 || row[1].Box.H != 100 {
		t.Errorf("row of the spanning cell: %+v", row)
	}
	next, _ := pageBoxes(t, src, "next")
	if len(next) != 1 || next[0].Box.X != 100 || next[0].Box.W != 200 {
		t.Errorf("row beside it: %+v", next)
	}
}

// Scroll containers break across pages on paper, and what paint containment
// clips makes no pages.
func TestPagedClippingBoxes(t *testing.T) {
	for _, o := range []string{"auto", "scroll"} {
		box, _ := pageBoxes(t, `<div style="height:250px"></div><div id="box" style="overflow:`+o+`"><div style="height:40px"></div><div style="height:40px"></div></div>`, "box")
		if len(box) != 2 || box[0].Page != 0 {
			t.Errorf("overflow %s: %+v", o, box)
		}
	}
	_, pd := pageBoxes(t, `<div id="box" style="contain:paint;height:60px"><div style="height:900px">w</div></div>`, "box")
	if len(pd.Pages) != 1 {
		t.Errorf("contain: paint: %d pages", len(pd.Pages))
	}
}

// Every cell a long table is cut through shows its content from its top, not
// only those of the first pages: the breaks are tried all at once.
func TestPagedCutCellsOnEveryPage(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<table>`)
	for i := range 40 {
		fmt.Fprintf(&b, `<tr><td rowspan="5"><div id="c%d" style="height:20px">w</div></td><td><div style="height:70px"></div></td></tr>`, i)
		b.WriteString(strings.Repeat(`<tr><td><div style="height:70px"></div></td></tr>`, 4))
	}
	b.WriteString(`</table>`)
	for _, id := range []string{"c0", "c20", "c39"} {
		at, pd := pageBoxes(t, b.String(), id)
		// Centred, the content would be 165px below the top of its cell.
		if len(at) != 1 {
			t.Fatalf("%s: %+v", id, at)
		}
		if y := at[0].Box.Y; math.Mod(float64(at[0].Page)*300+y, 70) > 1 && y != 0 {
			t.Errorf("%s on page %d of %d at %v, not at the top of its cell", id, at[0].Page, len(pd.Pages), y)
		}
	}
}
