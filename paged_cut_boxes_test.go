package onerender

import "testing"

// A positioned box inside a transformed box that the pages cut is placed on
// the page its untransformed position falls on, and the transform of the
// box turns it about the centre of the box's piece on that page (a piece
// without extent at the top of the page where the box has none).
func TestTransformedCutBoxPlacesPositionedDescendantsPerPage(t *testing.T) {
	_, d := paginate(t, `<style>html,body{margin:0}@page{size:300px 200px;margin:0}</style>
<div style="height:200px">first</div>
<div id="t" style="transform:rotate(180deg);height:300px">
<div id="up" style="position:absolute;width:100%;top:-200px;height:200px;transform:translateY(-200px)"></div>
<div id="in" style="position:absolute;width:100%;top:0;height:200px"></div>
<div id="down" style="position:absolute;width:100%;top:600px;height:200px;transform:translateY(-200px)"></div>
</div>`, PagedOptions{})
	if len(d.Pages) != 5 {
		t.Fatalf("%d pages, want 5", len(d.Pages))
	}
	want := map[string]int{"up": 0, "in": 1, "down": 4}
	for id, page := range want {
		n := d.p.elementByID(id)
		fr := d.Fragments(n)
		if len(fr) != 1 || fr[0].Page != page {
			t.Errorf("#%s on %v, want page %d only", id, fr, page)
		}
	}
}

// A box a forced break starts a page with keeps its negative top margin, which
// lifts it above the top of its page; it shows on the page before, that far
// above that page's end (CSS Fragmentation 3 section 5.2).
func TestNegativeMarginAfterForcedBreakShowsOnPreviousPage(t *testing.T) {
	_, d := paginate(t, `<style>html,body{margin:0}@page{size:300px 200px;margin:0}</style>
<p>The word</p><div id=a style="break-before:page;margin-top:-100px">PASS</div>`, PagedOptions{})
	fr := d.Fragments(d.p.elementByID("a"))
	if len(fr) != 1 || fr[0].Page != 0 || !near(fr[0].Box.Y, 100) {
		t.Errorf("#a on %v, want page 0 at y 100", fr)
	}
}
