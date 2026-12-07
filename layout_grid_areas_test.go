package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestGridShorthandTakesFontRelativeLengths(t *testing.T) {
	// The grid shorthand is validated with its lengths resolved, so em units
	// in the track lists do not make it invalid.
	p := gridPage(t, `<div style="display:grid;font-size:10px;grid:2em 3em / 40px"><div id=a></div><div id=b></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 40, 20)
	wantRect(t, p, "b", 0, 20, 40, 30)
}

func TestSubgridInTheOppositeDirectionStartsAtTheFarEdge(t *testing.T) {
	// CSS Grid 2 section 9: the first line of a subgrid whose direction is
	// opposite to its parent's is the parent's last line it spans. Its padding
	// is physical, so the left padding shrinks the track at the left.
	p := gridPage(t, `<div style="display:grid;width:90px;grid-template-columns:30px 30px 30px">`+
		`<div style="display:grid;direction:rtl;grid-column:1/4;grid-template-columns:subgrid;padding-left:10px">`+
		`<i id=a style="grid-column:1;height:5px"></i><i id=b style="grid-column:3;height:5px"></i></div></div>`, 800)
	// Track 1 of the subgrid is the parent's third track (60..90); track 3 is
	// the parent's first, cut to 10..30 by the padding.
	wantRect(t, p, "a", 60, 0, 30, 5)
	wantRect(t, p, "b", 10, 0, 20, 5)
}

func TestSubgridPlacedPastItsParentsTracksSharesNothingThere(t *testing.T) {
	// A subgrid that spans more lines than its parent has leaves the extra
	// tracks implicit and empty; the ones that exist keep their sizes.
	p := gridPage(t, `<div style="display:grid;width:60px;grid-template-columns:30px 30px">`+
		`<div style="display:grid;grid-template-columns:subgrid;grid-column:2/span 3">`+
		`<i id=a style="grid-column:1;height:5px"></i><i id=b style="grid-column:3;height:5px"></i></div></div>`, 800)
	wantRect(t, p, "a", 30, 0, 30, 5)
	r := rectOf(t, p, "b")
	if r.W != 0 || !near(r.X, 60) {
		t.Errorf("item in an implicit subgrid track = %v, want zero width at 60", r)
	}
}

func TestSubgridNeedsNoIndependentFormattingContext(t *testing.T) {
	// CSS Grid 2 section 9: an item with layout containment is not a subgrid,
	// so its rows are its own and the item fills the 100px row it is placed in.
	html := func(contain string) string {
		return `<div style="display:grid;grid-template-rows:0 100px;width:100px"><div style="display:grid;grid-template-rows:subgrid;grid-row:1/3;` +
			contain + `"><i id=a style="grid-row:1"></i></div></div>`
	}
	if r := rectOf(t, gridPage(t, html(""), 800), "a"); r.H != 0 {
		t.Errorf("item in a subgrid row of height 0 = %v", r)
	}
	if r := rectOf(t, gridPage(t, html("contain:layout"), 800), "a"); !near(r.H, 100) {
		t.Errorf("item in the rows of a contained grid = %v, want height 100", r)
	}
}

func TestGridTracksAreScrollableOverflow(t *testing.T) {
	// CSS Overflow 3 section 2.2: a 150px track in a 100px scroll container
	// makes it scrollable though no item reaches it.
	p := gridPage(t, `<div id=g style="display:grid;grid:150px/150px;width:100px;height:100px;overflow:auto"></div>`, 800)
	m, ok := p.ScrollMetrics(byID(t, p, "g"))
	if !ok || m.ScrollWidth != 150 || m.ScrollHeight != 150 {
		t.Errorf("scroll size = %dx%d, want 150x150", m.ScrollWidth, m.ScrollHeight)
	}
}

func TestGridRowsLeaveRoomForTheHorizontalScrollbar(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<style>body{margin:0}</style><div id=g style="display:grid;overflow-x:scroll;width:200px;height:50px"><div id=x></div></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	m, _ := p.ScrollMetrics(byID(t, p, "g"))
	if m.VerticalBar || m.ScrollHeight != m.ClientHeight {
		t.Errorf("a stretched row overflows its container: %+v", m)
	}
	if r := rectOf(t, p, "x"); !near(r.H, float64(m.ClientHeight)) {
		t.Errorf("item height %v, want %d", r.H, m.ClientHeight)
	}
}

func TestPositionedDescendantUsesTheGridAreaOfItsContainer(t *testing.T) {
	// CSS Grid 2 section 9.4: a positioned box whose containing block is a
	// grid container is bounded by the area its grid-placement properties
	// name, also when it is not a child of the container.
	p := gridPage(t, `<div style="position:relative;display:grid;width:200px;height:200px;grid-template:100px 100px/100px 100px">`+
		`<div><div id=a style="position:absolute;grid-column:2;grid-row:2;left:0;top:0;width:50%;height:50%"></div></div></div>`, 800)
	wantRect(t, p, "a", 100, 100, 50, 50)
}

func TestPositionedBoxWithEqualLinesRunsToThePaddingEdge(t *testing.T) {
	// CSS Grid 2 section 8.3: equal start and end lines drop the end line;
	// for a positioned box the area then reaches the padding edge.
	p := gridPage(t, `<div style="position:relative;display:grid;width:100px;height:100px;grid-template:50px 50px/50px 50px">`+
		`<div id=a style="position:absolute;grid-area:2/2/2/2;width:100%;height:100%"></div></div>`, 800)
	wantRect(t, p, "a", 50, 50, 50, 50)
}

func TestGridAreasShareEdgesOnQuarterUnits(t *testing.T) {
	// Flexible tracks that do not divide the space evenly still abut: area
	// origins sit on 1/64 px steps, so painting, which rounds the origin and
	// the size separately, leaves no gap between neighbours.
	var b strings.Builder
	b.WriteString(`<div style="display:grid;width:100px;grid-template-columns:repeat(99,1fr)">`)
	for i := 0; i < 99; i++ {
		fmt.Fprintf(&b, `<i id=i%d style="height:5px"></i>`, i)
	}
	b.WriteString(`</div>`)
	p := gridPage(t, b.String(), 800)
	for i := 0; i < 99; i++ {
		r := rectOf(t, p, fmt.Sprintf("i%d", i))
		if v := r.X * 64; v != math.Floor(v) {
			t.Fatalf("item %d starts at %v, not on a 1/64 step", i, r.X)
		}
		if v := r.W * 64; v != math.Floor(v) {
			t.Fatalf("item %d is %v wide, not on a 1/64 step", i, r.W)
		}
	}
}
