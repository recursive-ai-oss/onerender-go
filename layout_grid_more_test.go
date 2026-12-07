package onerender

import (
	"fmt"
	"math"
	"testing"
)

func TestSubgridInheritsLineNamesOfItsParent(t *testing.T) {
	// CSS Grid 2 section 9: a subgrid's lines also carry the names of the
	// parent lines they coincide with.
	p := gridPage(t, `<div style="display:grid;width:100px;grid-template-columns:10px [a] 20px 30px 40px">`+
		`<div style="display:grid;grid-column:2/span 3;grid-template-columns:subgrid"><i id=x style="grid-column:a;height:5px"></i></div></div>`, 800)
	// Line "a" is the parent's second line, the subgrid's first.
	wantRect(t, p, "x", 10, 0, 20, 5)
}

func TestSubgridIgnoresSizesInTheAxisItShares(t *testing.T) {
	// CSS Grid 2 section 9: a subgrid always stretches in its subgridded axes.
	p := gridPage(t, `<div style="display:grid;grid-template:100px/100px;width:100px">`+
		`<div id=s style="display:grid;grid-template-rows:subgrid;height:50px;max-height:20px"></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 100, 100)
}

func TestRelativeOffsetPercentageFollowsAStretchedItem(t *testing.T) {
	// The grid item is stretched to its area, so a percentage offset of its
	// child resolves against that height even though measuring saw none.
	p := gridPage(t, `<div style="display:grid;width:100px;height:100px"><div><div id=r style="position:relative;height:10px;top:-100%"></div></div></div>`, 800)
	wantRect(t, p, "r", 0, -100, 100, 10)
}

func TestAutoMarginsOfAnOverflowingGridItemAreZero(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:100px;height:100px;grid-template:0/0"><div id=a style="width:100px;height:100px;margin-left:auto;margin-top:auto"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
}

func TestGridWithARatioIsAsHighAsItsTracks(t *testing.T) {
	// CSS Sizing 4 section 5.1: the automatic minimum height of a box with an
	// aspect ratio is its content height, so the tracks are not squeezed.
	p := gridPage(t, `<div id=g style="display:grid;width:100px;aspect-ratio:2;max-width:50px;align-content:center"><div id=a style="width:100px;height:100px"></div></div>`, 800)
	wantRect(t, p, "g", 0, 0, 50, 100)
	wantRect(t, p, "a", 0, 0, 100, 100)
}

func TestMaxContentTrackDoesNotWrapItsText(t *testing.T) {
	// A track sized to its item's max-content width must keep the text on one
	// line whatever fraction the width has: areas round up to 1/64 px.
	for size := 11.0; size < 20; size += 0.37 {
		p := gridPage(t, fmt.Sprintf(`<div style="display:grid;grid-auto-flow:column;gap:16px;grid-template-columns:minmax(0,auto) 1fr;width:382px;font:%vpx Arial;word-break:break-word">`+
			`<div id=a><div id=t>Fix timezone bug in exports</div><div style="font-size:12px">Support</div></div><span>Done</span><i></i></div>`, size), 800)
		if r := rectOf(t, p, "t"); r.H > size*1.5 {
			t.Fatalf("font size %v: the text wrapped, height %v", size, r.H)
		}
	}
}

func TestSubgridScrollContainerDoesNotOverflowItself(t *testing.T) {
	// The tracks of a subgrid belong to its parent: with a classic scrollbar
	// taking room from the subgrid, its content must not become scrollable
	// sideways just because the parent's track is wider than its content box.
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<style>body{margin:0}</style><div style="display:inline-grid;width:75px">`+
		`<div id=s style="display:grid;grid:auto/subgrid;height:75px;overflow:scroll"><div style="width:50px;height:50px"></div></div></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	m, ok := p.ScrollMetrics(byID(t, p, "s"))
	if !ok || m.ScrollWidth != m.ClientWidth {
		t.Errorf("subgrid scrolls sideways: %+v", m)
	}
}

func TestNestedSubgridPaddingFollowsTheRootsDirection(t *testing.T) {
	// An outer subgrid against the root's direction and an inner one back
	// along it: the inner one's left padding still sits at the left, and the
	// item keeps to its track.
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:repeat(3,100px)">`+
		`<div style="display:grid;direction:rtl;grid-column:1/span 3;grid-template-columns:subgrid">`+
		`<div style="display:grid;direction:ltr;grid-column:1/span 3;grid-template-columns:subgrid;padding-left:10px">`+
		`<i id=x style="grid-column:1;height:5px"></i></div></div></div>`, 800)
	wantRect(t, p, "x", 10, 0, 90, 5)
}

func TestQueryContainerKeepsItsBaseline(t *testing.T) {
	// A query container is an independent formatting context but, unlike
	// layout containment, does not stop its baseline from lining up with the
	// text beside it.
	page := func(extra string) float64 {
		p := gridPage(t, `<div><span id=t>baseline</span> <div style="display:inline-block;width:100px;height:100px;`+extra+`">aligned</div></div>`, 800)
		return rectOf(t, p, "t").Y
	}
	if a, b := page(""), page("container-type:inline-size"); a != b {
		t.Errorf("text beside a query container at y=%v, want %v", b, a)
	}
}

func TestRowsKeepExactEdgesForFragmentation(t *testing.T) {
	// Row areas are not rounded to layout units: fragmentation compares their
	// edges with the space left on the page.
	p := gridPage(t, `<div style="display:grid;grid-template-rows:115.2px 115.2px"><div id=a></div><div id=b></div></div>`, 800)
	if r := rectOf(t, p, "b"); r.Y != 115.2 {
		t.Errorf("second row starts at %v, want 115.2", r.Y)
	}
}

func TestNamesBeforeARepeatSitOnItsFirstLineOnly(t *testing.T) {
	// CSS Grid 2 section 7.2.3.1: a name list before repeat() merges with the
	// first line of the first repetition, not of every one.
	p := gridPage(t, `<div style="display:grid;grid-template-columns:30px [a] repeat(2,30px) [a] 30px">`+
		`<i id=x style="grid-column:a 2/span 1;height:5px"></i></div>`, 800)
	wantRect(t, p, "x", 90, 0, 30, 5)
}

func TestAbsoluteBoxWithANamedSpanEndsAtThatLine(t *testing.T) {
	// CSS Grid 2 section 8.3.1: span <name> runs to the next line with the
	// name, for an absolutely positioned box too.
	p := gridPage(t, `<div style="display:grid;position:relative;width:300px;grid-template-columns:30px [a] 30px 30px [a] 30px">`+
		`<b id=x style="position:absolute;left:0;right:0;top:0;height:5px;grid-column:a/span a"></b></div>`, 800)
	wantRect(t, p, "x", 30, 0, 60, 5)
}

func TestGridBaselineIsSynthesizedFromAnItemWithoutText(t *testing.T) {
	// CSS Box Alignment 3 section 9.1: an item with no baseline of its own
	// gets one on the bottom edge of its border box, so an inline-grid of
	// such items sits on the line with that edge on the text's baseline, not
	// with its own bottom margin edge there.
	p := gridPage(t, `<div style="font:16px/20px Ahem"><span id=s>XX</span><div id=g style="display:inline-grid;padding:10px 0 30px">`+
		`<div id=i style="width:20px;height:40px"></div></div></div>`, 800)
	s, i := rectOf(t, p, "s"), rectOf(t, p, "i")
	// Ahem's ascent is 0.8em, so the baseline is 12.8px below the span's top.
	if got, want := i.Y+i.H, s.Y+12.8; math.Abs(got-want) > 1 {
		t.Errorf("item bottom = %v, want the baseline at %v", got, want)
	}
}

func TestGridRowsIgnoreTheContainersMaxHeight(t *testing.T) {
	// An auto row keeps the height its item's content asks for even when the
	// container's max-height is smaller; the item overflows the container.
	p := gridPage(t, `<div id=g style="display:grid;width:100px;max-height:10px">`+
		`<div id=i style="min-height:0;height:auto;font:100px/1 Ahem">X</div></div>`, 800)
	if r := rectOf(t, p, "g"); !near(r.H, 10) {
		t.Errorf("container height = %v, want 10", r.H)
	}
	if r := rectOf(t, p, "i"); !near(r.H, 100) {
		t.Errorf("item height = %v, want 100", r.H)
	}
}
