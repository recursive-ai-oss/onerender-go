package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// gridSizes lays out html with scripting on (a canvas is then replaced) and
// returns the border boxes (width, height, x, y) of the elements with the given ids.
func gridSizes(t *testing.T, html string, ids ...string) map[string][4]float64 {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scripting: true})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	out := map[string][4]float64{}
	for id := NodeID(1); int(id) < p.Tree().Len(); id++ {
		if p.Tree().Kind(id) != NodeElement {
			continue
		}
		v, _ := p.Tree().Attr(id, "id")
		for _, want := range ids {
			if v == want {
				if r := p.Rects(id); len(r) > 0 {
					out[v] = [4]float64{r[0].W, r[0].H, r[0].X, r[0].Y}
				}
			}
		}
	}
	return out
}

func TestGridItemPercentHeightUsesFixedRow(t *testing.T) {
	// The rows are 100px whatever the columns do, so the canvas's percentage
	// height gives its column the width its ratio asks for.
	got := gridSizes(t, `<div id=g style="display:inline-grid;grid-template-rows:100px"><canvas id=c width=10 height=10 style="height:100%"></canvas></div>`, "c", "g")
	if got["g"][0] != 100 {
		t.Fatalf("grid is %v wide, want 100", got["g"][0])
	}
	if got["c"][0] != 100 || got["c"][1] != 100 {
		t.Fatalf("canvas %v, want 100x100", got["c"])
	}
}

func TestGridColumnsResolveAgainAfterRows(t *testing.T) {
	// The first item stretches into a row that is as tall as the second item;
	// the canvas inside it takes that height once the rows are known, which
	// widens the column (CSS Grid 2 section 12.7).
	got := gridSizes(t, `<div style="display:grid;width:0;grid-template:auto/auto auto"><div id=a><canvas width=10 height=10 style="height:100%"></canvas></div><div><div style="height:100px"></div></div></div>`, "a")
	if got["a"][0] != 100 || got["a"][1] != 100 {
		t.Fatalf("item %v, want 100x100", got["a"])
	}
}

func TestGridStretchedReplacedTakesWidthFromRow(t *testing.T) {
	got := gridSizes(t, `<div id=g style="display:inline-grid;grid-template-rows:80px"><canvas id=c width=20 height=10 style="align-self:stretch"></canvas></div>`, "c", "g")
	if got["g"][0] != 160 {
		t.Fatalf("grid is %v wide, want 160", got["g"][0])
	}
	if got["c"][0] != 160 || got["c"][1] != 80 {
		t.Fatalf("canvas %v, want 160x80", got["c"])
	}
}

func TestGridReplacedPercentMaxWidthCompresses(t *testing.T) {
	got := gridSizes(t, `<div style="width:100px;display:grid"><canvas id=c width=500 height=500 style="width:200px;max-width:100%"></canvas></div>`, "c")
	if got["c"][0] != 100 {
		t.Fatalf("canvas %v, want width 100", got["c"])
	}
}

func TestGridFlexRowsUnderOneShareContentHeight(t *testing.T) {
	// Two 0.4fr rows give the container 80px from a 100px item; sized again
	// at that height each row is 32px, the body margin adding 8 (CSS Grid 2 section 12.7.1).
	got := gridSizes(t, `<div style="display:grid;width:100px;grid-template-rows:repeat(2,minmax(0,.4fr))"><div style="width:100px;height:100px"></div><div id=b style="height:5px"></div></div>`, "b")
	if y := got["b"][3]; y != 8+32 {
		t.Fatalf("second row starts at %v, want 40", y)
	}
}

func TestGridPreservedWhiteSpaceMakesNoItem(t *testing.T) {
	got := gridSizes(t, `<div id=g style="display:grid;white-space:pre">
  <div id=i style="width:30px;height:10px"></div> 	
</div>`, "g", "i")
	if got["i"][3] != got["g"][3] || got["g"][1] != 10 {
		t.Fatalf("grid %v item %v: white space only text made an item", got["g"], got["i"])
	}
}

func TestGridMinContentSpanningFlexTrackNeedsNoMinimum(t *testing.T) {
	// An item that spans a flexible track has no automatic minimum, so it
	// asks nothing of a min-content container (CSS Grid 2 section 6.6).
	got := gridSizes(t, `<div id=g style="display:grid;width:min-content;grid-template-columns:1fr 30px"><div style="grid-column:1/span 2"><div style="width:300px;height:5px"></div></div></div>`, "g")
	if got["g"][0] != 30 {
		t.Fatalf("grid is %v wide, want 30", got["g"][0])
	}
}

func TestGridAutoMinimumCapKeepsBorders(t *testing.T) {
	// A fixed maximum caps the automatic minimum of the content, not of the
	// item's border and padding (CSS Grid 2 section 6.6).
	got := gridSizes(t, `<div id=g style="display:inline-grid;grid-template-columns:minmax(auto,0)"><div style="border:2px solid"><div style="width:100px;height:5px"></div></div></div>`, "g")
	if got["g"][0] != 4 {
		t.Fatalf("grid is %v wide, want 4", got["g"][0])
	}
}

func TestGridStretchOneAxisKeepsNaturalOtherAxis(t *testing.T) {
	// A replaced item with no ratio that stretches in one axis only keeps its
	// natural size in the other.
	got := gridSizes(t, `<div style="display:grid;height:250px;width:350px"><svg id=s style="align-self:stretch"></svg></div>`, "s")
	if got["s"][0] != 300 || got["s"][1] != 250 {
		t.Fatalf("svg %v, want 300x250", got["s"])
	}
}
