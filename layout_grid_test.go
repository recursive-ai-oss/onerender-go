package onerender

import (
	"fmt"
	"strings"
	"testing"
)

const gridTestCSS = `body{margin:0;font:16px/1.2 "Liberation Sans"}div{box-sizing:content-box}`

func gridPage(t testing.TB, body string, w float64) *Page {
	t.Helper()
	return newTestPage(t, "<!doctype html><style>"+gridTestCSS+"</style><body>"+body+"</body>", w, 600)
}

func TestGridTracksFrAndGaps(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:400px;grid-template-columns:100px 1fr 2fr;gap:10px 20px">`+
		`<div id=a style="height:10px"></div><div id=b></div><div id=c></div><div id=d style="height:30px"></div></div>`, 800)
	// 400 - 100 - 2*20 leaves 260 for three fr: 86.67 and 173.33.
	wantRect(t, p, "a", 0, 0, 100, 10)
	wantRect(t, p, "b", 120, 0, 86.666667, 10)
	wantRect(t, p, "c", 226.666667, 0, 173.333333, 10)
	wantRect(t, p, "d", 0, 20, 100, 30)
}

func TestGridPlacementAreasAndSpans(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:100px 100px 100px;grid-template-rows:20px 20px;`+
		`grid-template-areas:'h h h' 'n m m'">`+
		`<div id=h style="grid-area:h"></div><div id=n style="grid-area:n"></div><div id=m style="grid-area:m"></div></div>`+
		`<div style="display:grid;width:300px;grid-template-columns:repeat(3,100px);grid-auto-rows:10px">`+
		`<div id=w style="grid-column:span 2"></div><div id=x></div><div id=y style="grid-column:1/-1"></div></div>`, 800)
	wantRect(t, p, "h", 0, 0, 300, 20)
	wantRect(t, p, "n", 0, 20, 100, 20)
	wantRect(t, p, "m", 100, 20, 200, 20)
	wantRect(t, p, "w", 0, 40, 200, 10)
	wantRect(t, p, "x", 200, 40, 100, 10)
	wantRect(t, p, "y", 0, 50, 300, 10)
}

func TestGridAutoFitCollapsesEmptyTracks(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:repeat(auto-fit,minmax(50px,1fr))">`+
		`<div id=a style="height:5px"></div><div id=b></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 150, 5)
	wantRect(t, p, "b", 150, 0, 150, 5)
}

func TestSubgridColumns(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:300px;grid-template-columns:30px 40px 50px 60px;gap:5px">`+
		`<div id=s style="display:grid;grid-column:2/4;grid-template-columns:subgrid">`+
		`<div id=a style="height:10px"></div><div id=b style="height:12px"></div></div></div>`, 800)
	wantRect(t, p, "s", 35, 0, 95, 12)
	wantRect(t, p, "a", 35, 0, 40, 10)
	wantRect(t, p, "b", 80, 0, 50, 12)
}

func TestSubgridEdgesAndGap(t *testing.T) {
	// The subgrid's padding and border shrink the end tracks; its own gap
	// replaces the parent's between its tracks.
	p := gridPage(t, `<div style="display:grid;width:400px;grid-template-columns:repeat(3,60px);gap:10px">`+
		`<div id=s style="display:grid;grid-column:1/4;grid-template-columns:subgrid;column-gap:30px;padding:0 10px">`+
		`<div id=a style="height:5px"></div><div id=b></div><div id=c></div></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 200, 5)
	// Tracks 60, 60, 60 at 0, 70, 140; the subgrid adds 10 padding on each
	// side and 10 extra on each side of its inner lines.
	wantRect(t, p, "a", 10, 0, 40, 5)
	wantRect(t, p, "b", 80, 0, 40, 5)
	wantRect(t, p, "c", 150, 0, 40, 5)
}

func TestSubgridRowsAndNesting(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:200px;grid-template-columns:100px 100px;grid-template-rows:auto auto">`+
		`<div id=s style="display:grid;grid-row:1/3;grid-template-rows:subgrid">`+
		`<div id=a style="height:20px"></div><div id=b style="height:40px"></div></div></div>`+
		`<div style="display:grid;width:240px;grid-template-columns:repeat(4,60px)">`+
		`<div style="display:grid;grid-column:1/5;grid-template-columns:subgrid">`+
		`<div id=n style="display:grid;grid-column:2/4;grid-template-columns:subgrid"><div id=x></div><div id=y></div></div></div></div>`, 800)
	wantRect(t, p, "s", 0, 0, 100, 60)
	wantRect(t, p, "a", 0, 0, 100, 20)
	wantRect(t, p, "b", 0, 20, 100, 40)
	wantRect(t, p, "n", 60, 60, 120, 0)
	wantRect(t, p, "x", 60, 60, 60, 0)
	wantRect(t, p, "y", 120, 60, 60, 0)
}

func TestSubgridContributesToParentTracks(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:400px;grid-template-columns:auto auto auto">`+
		`<div id=s style="display:grid;grid-column:1/3;grid-template-columns:subgrid"><div id=a style="width:80px;height:5px"></div><div id=b style="width:30px;height:5px"></div></div>`+
		`<div id=c style="grid-column:3;width:10px;height:5px"></div></div>`, 800)
	// Auto tracks grow equally from their base sizes to fill the width.
	ra, rb, rc := rectOf(t, p, "a"), rectOf(t, p, "b"), rectOf(t, p, "c")
	if ra.W < 80 || rb.W < 30 || rc.W < 10 {
		t.Fatalf("tracks smaller than their items: %v %v %v", ra, rb, rc)
	}
	// The items' own widths set the base sizes; the 400 - 120 free pixels
	// are shared equally, so the second and third tracks start at 173.3 and
	// 296.7.
	if !near(rb.X, 173.333333) || !near(rc.X, 296.666667) {
		t.Fatalf("tracks are not shared as expected: %v %v %v", ra, rb, rc)
	}
}

func TestSubgridLineNames(t *testing.T) {
	p := gridPage(t, `<div style="display:grid;width:180px;grid-template-columns:[a] 50px [b] 60px [c] 70px [d]">`+
		`<div style="display:grid;grid-column:a/d;grid-template-columns:subgrid [x] [y] [z] [w]">`+
		`<div id=i style="grid-column:y/w;height:5px"></div></div></div>`, 800)
	wantRect(t, p, "i", 50, 0, 130, 5)
}

// A subgrid with no parent grid behaves as if its tracks were none.
func TestSubgridWithoutParent(t *testing.T) {
	p := gridPage(t, `<div id=s style="display:grid;width:100px;grid-template-columns:subgrid"><div id=a style="height:7px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 7)
}

func TestGridHostileTemplates(t *testing.T) {
	// Huge repeat counts, spans and track lists stay bounded.
	for _, css := range []string{
		"grid-template-columns:repeat(1000000000,1px)",
		"grid-template-columns:repeat(auto-fill,0px)",
		"grid-template-columns:repeat(auto-fit,minmax(0,0))",
		"grid-template-rows:repeat(20000,1px);grid-template-columns:repeat(20000,1px)",
		"grid-template-columns:subgrid;grid-template-rows:subgrid;grid-column:span 99999;grid-row:-99999/99999",
	} {
		p := gridPage(t, `<div style="display:grid;`+css+`"><div style="grid-column:span 100000"></div><div style="grid-row:99999/span 5"></div><div></div></div>`, 800)
		if p.Root().H < 0 {
			t.Fatalf("%s: negative height", css)
		}
	}
	// A deep chain of subgrids does not recurse without bound.
	var sb strings.Builder
	sb.WriteString(`<div style="display:grid;grid-template-columns:1fr 2fr;width:300px">`)
	const depth = 200
	for i := 0; i < depth; i++ {
		sb.WriteString(`<div style="display:grid;grid-template-columns:subgrid;grid-column:1/3">`)
	}
	sb.WriteString(`<div id=leaf style="height:3px"></div>`)
	sb.WriteString(strings.Repeat("</div>", depth+1))
	p := gridPage(t, sb.String(), 800)
	if r := rectOf(t, p, "leaf"); r.H != 3 {
		t.Fatalf("leaf = %v", r)
	}
}

// incGrid shapes grid containers, items and subgrids for the property test.
var incGrid = []string{
	"display:grid", "display:grid;grid-template-columns:1fr 2fr", "display:grid;grid-template-columns:repeat(3,40px);gap:4px",
	"display:grid;grid-template-columns:repeat(auto-fill,minmax(50px,1fr))", "display:grid;grid-template-rows:20px auto;grid-auto-flow:column",
	"display:grid;grid-template-columns:subgrid;grid-column:1/3", "display:grid;grid-template-rows:subgrid;grid-row:1/3;padding:3px",
	"display:grid;grid-template-columns:subgrid;grid-template-rows:subgrid;grid-column:span 2;gap:6px",
	"grid-column:span 2", "grid-row:2/4", "grid-column:1/-1", "grid-area:2/2", "justify-self:center", "align-self:end", "order:-1",
	"justify-content:space-between", "align-items:center", "grid-auto-rows:minmax(10px,auto)", "gap:5px 9px", "margin:0 auto",
}

// TestIncrementalGrid drives random edits over documents full of grid
// containers and subgrids; each step must equal a full layout.
func TestIncrementalGrid(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(7000+s), sets, s%2 == 0, incMode{extra: incGrid})
	}
}

func FuzzGridLayout(f *testing.F) {
	f.Add(`<div style="display:grid;grid-template-columns:1fr 2fr"><div style="display:grid;grid-column:1/3;grid-template-columns:subgrid"><div>a</div><div>b</div></div></div>`, ``, 300.0)
	f.Add(`<div id=g><div></div><div></div><div></div></div>`, `#g{display:grid;grid-template:'a b' 10px 'c c' 1fr / auto-fill;gap:calc(1px/0)}`, 50.0)
	f.Add(`<div id=g><div style="grid-area:z"></div></div>`, `#g{display:inline-grid;grid-template-columns:[z-start] repeat(auto-fit,minmax(3px,1fr)) [z-end];grid-auto-flow:dense column}`, 1e6)
	f.Add(`<div class=g><div class=s><div class=s style="writing-mode:vertical-lr;grid-template-rows:subgrid;grid-template-columns:initial;grid-column:1/span 4"><div style="grid-row:y 5"></div><div style="grid-row:y -5"></div></div></div></div>`, `.g{display:inline-grid;grid-auto-columns:15px}.s{display:grid;grid-template-columns:subgrid repeat(auto-fill,[y]) [z];grid-column:3/span 4}`, 800.0)
	f.Add(`<div class=g><div class=s><i style="grid-column:-9/-8;grid-row:7">a</i><i style="grid-column:9/span 3">b</i></div></div>`, `.g{display:grid;grid-template-columns:20px 20px 20px;grid-template-rows:subgrid}.s{display:grid;grid-column:2/span 1;grid-template-columns:subgrid;grid-template-rows:subgrid}`, 300.0)
	f.Fuzz(func(t *testing.T, html, css string, w float64) {
		if !(w >= 0 && w < 1e9) {
			return
		}
		src := "<style>" + css + "</style>" + html
		p := fuzzPage(t, src, w, 300)
		if p == nil {
			return
		}
		p.Layout()
		checkGeometry(t, p)
		first := dumpGeometry(p)
		q := fuzzPage(t, src, w, 300)
		q.Layout()
		if dumpGeometry(q) != first {
			t.Fatal("two pages from the same input differ")
		}
	})
}

func gridBenchHTML(n int) string {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0;font:14px/1.2 "Liberation Sans"}.g{display:grid;grid-template-columns:repeat(10,1fr);gap:4px}.s{display:grid;grid-template-columns:subgrid;grid-column:span 2}</style><div class=g>`)
	for i := 0; i < n; i++ {
		switch {
		case i%20 == 0:
			fmt.Fprintf(&sb, `<div class=s><div>a%d</div><div>b</div></div>`, i)
		default:
			fmt.Fprintf(&sb, `<div style="height:%dpx">c%d</div>`, 10+i%7, i)
		}
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

// BenchmarkGridLayout1000 lays out a grid of 1,000 items, some of them
// subgrids, after a width change.
func BenchmarkGridLayout1000(b *testing.B) {
	doc := benchDoc(b, gridBenchHTML(1000))
	p := benchPage(b, doc, 1000, 600)
	if p.Root().H < 100 {
		b.Fatalf("grid is only %v px tall", p.Root().H)
	}
	w := 1000.0
	b.ReportAllocs()
	for b.Loop() {
		if w == 1000 {
			w = 900
		} else {
			w = 1000
		}
		p.SetViewport(w, 600)
		p.Layout()
	}
}
