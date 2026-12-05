package onerender

import (
	"testing"
	"time"
)

func TestNestedMulticolCarriesIntoTheNextOuterColumn(t *testing.T) {
	// CSS Multi-column 1 section 8: a nested container takes the room its
	// outer column leaves and the rest of its columns continue in the next
	// outer column. The outer columns are 100px tall; the inner container
	// starts 60px down, so its first row is 40px tall and the 60px of
	// content that does not fit goes to the second outer column.
	p := newTestPage(t, `<style>body{margin:0}</style><div id=o style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="height:60px"></div><div id=n style="columns:1;column-fill:auto"><div id=c style="height:100px"></div></div></div>`, 800, 600)
	frags := p.fragIndex()[byID(t, p, "c")]
	if len(frags) != 2 {
		t.Fatalf("content has %d pieces, want 2", len(frags))
	}
	if f := frags[0].f; !near(f.H, 40) {
		t.Errorf("first piece is %v tall, want 40", f.H)
	}
	if f := frags[1].f; !near(f.H, 60) {
		t.Errorf("second piece is %v tall, want 60", f.H)
	}
	if r := rectOf(t, p, "n"); !near(r.X, 0) {
		t.Errorf("container starts at x=%v", r.X)
	}
}

func TestOverflowOfABoxWithASetHeightCarriesOnInTheNextColumns(t *testing.T) {
	// CSS Fragmentation 3 section 4.1: in-flow content that runs past a box
	// with a set height keeps fragmenting in the columns after it.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px">`+
		`<div style="columns:2;column-gap:0;column-fill:auto"><div style="height:50px"><div id=c style="height:250px"></div></div></div></div>`, 800, 600)
	frags := p.fragIndex()[byID(t, p, "c")]
	if len(frags) != 3 {
		t.Fatalf("content has %d pieces, want 3 (two inner columns of the first row, one of the second)", len(frags))
	}
}

func TestFloatTallerThanAColumnBreaksAcrossColumns(t *testing.T) {
	// CSS Fragmentation 3 section 3.2: a float that does not fit a column
	// is fragmented like any box; one that fits is moved whole.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:3;column-gap:0;width:300px;height:100px"><div><div id=f style="float:left;width:20px;height:250px"></div><br clear=all></div><div style="height:10px"></div></div>`, 800, 600)
	if n := len(p.fragIndex()[byID(t, p, "f")]); n != 3 {
		t.Errorf("float has %d pieces, want 3", n)
	}
}

func TestBrClearMovesLaterLinesBelowFloats(t *testing.T) {
	// HTML Standard, Rendering: br[clear] maps to clear.
	p := newTestPage(t, `<style>body{margin:0}</style><div id=c style="width:100px"><div style="float:left;width:10px;height:50px"></div><br clear=all></div>`, 800, 600)
	wantRect(t, p, "c", 0, 0, 100, 50)
}

func TestForcedBreakInAColumnOfSetHeightLeavesBoxesFilling(t *testing.T) {
	// A fragmentainer of a set height is filled by the boxes a forced break
	// cuts; with an automatic height it ends where its content does.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:2;column-gap:0;column-fill:auto;width:100px;height:100px"><div id=w><div style="height:10px;break-after:column"></div><div style="height:10px"></div></div></div>`, 800, 600)
	frags := p.fragIndex()[byID(t, p, "w")]
	if len(frags) != 2 || !near(frags[0].f.H, 100) {
		t.Errorf("pieces %d, first height %v, want 2 and 100", len(frags), frags[0].f.H)
	}
}

func TestPagedColumnsTakeTheRoomTheirPageLeaves(t *testing.T) {
	// CSS Multi-column 1 section 9: columns that overflow a page continue on
	// the next. The container sits 30px down on a page that starts where a
	// forced break fell, not at a multiple of the page height, so the room
	// is the page's 160px less those 30.
	p, d := paginate(t, pagedHead+`}</style><div style="height:50px;break-after:page"></div><div style="height:30px"></div><div style="columns:2;column-gap:0"><div id=c style="height:300px"></div></div>`, PagedOptions{})
	fr := d.Fragments(byID(t, p, "c"))
	if len(fr) != 2 {
		t.Fatalf("content on %d pages, want 2: %v", len(fr), fr)
	}
	if fr[0].Page != 1 || !near(fr[0].Box.H, 130) {
		t.Errorf("first part %+v, want page 1 and 130px tall", fr[0])
	}
}

func TestDeeplyNestedColumnsStayBounded(t *testing.T) {
	// Every level lays out again for the room its outer column leaves, so
	// nesting must not multiply the passes without bound.
	open, close := "", ""
	for i := 0; i < 24; i++ {
		open += `<div style="columns:2;column-gap:0;column-fill:auto;height:60px"><div style="height:30px"></div>`
		close += `</div>`
	}
	start := time.Now()
	p := newTestPage(t, `<style>body{margin:0}</style>`+open+`<div style="height:300px"></div>`+close, 800, 600)
	_ = p
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("layout took %v", d)
	}
}
