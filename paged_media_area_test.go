package onerender

import "testing"

// fragByID returns the first fragment under f whose element has the id.
func fragByID(p *Page, f *Fragment, id string) *Fragment {
	stack := []*Fragment{f}
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if c.Node != NoNode && c.Kind == FragBox && attrOr(p.tree, c.Node, "id") == id {
			return c
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			stack = append(stack, c.Children[i])
		}
	}
	return nil
}

// Media features of a paged document see the default page area, the paged
// options' size less their margins, whatever size @page gives the pages
// (CSS Paged Media 3 section 6).
func TestPaginateMediaFeaturesSeeDefaultPageArea(t *testing.T) {
	const src = `<style>@page{size:10in;margin:2in}
#b{margin:0;width:100px;height:100px;background:red}
@media (min-width:4in) and (max-width:5in) and (min-height:2in) and (max-height:3in){#b{background:green}}</style><p id=b>x`
	p, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	body := fragByID(p, pd.Pages[0].Content, "b")
	if body == nil {
		t.Fatal("no fragment")
	}
	if got := body.Box.Style.BackgroundColor; got.R != 0 || got.G < 0.4 || got.A != 1 {
		t.Fatalf("body background = %v, want green: the media query should match the 4in by 2in default page area", got)
	}
}

// Viewport units of a document whose first page has a name keep that page's
// area for every later page.
func TestPaginateViewportUnitsKeepFirstPageArea(t *testing.T) {
	const src = `<style>@page{size:300px 400px;margin:0}@page smaller{size:200px}body{margin:0}</style>
<div style="page:smaller">text</div><div id=sq style="width:100vw;height:100vh"></div>`
	p, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	sq := fragByID(p, pd.Pages[1].Content, "sq")
	if sq == nil {
		t.Fatal("no fragment")
	}
	if sq.W != 200 || sq.H != 200 {
		t.Fatalf("square is %vx%v, want 200x200", sq.W, sq.H)
	}
}

// After pagination the page lays out for its own viewport again: viewport
// units no longer see the last page's area.
func TestPaginateRestoresViewportUnits(t *testing.T) {
	const src = `<style>@page{size:200px;margin:0}body{margin:0}</style><div id=sq style="width:100vw;height:100vh"></div>`
	p, _ := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	p.Layout()
	sq := fragByID(p, p.Root(), "sq")
	if sq == nil || sq.W != 384 || sq.H != 192 {
		t.Fatalf("square after pagination: %+v, want 384x192", sq)
	}
}

// A positioned box with automatic offsets that sits between two blocks a
// forced break parts stays on the page of the block above it; one that is the
// first thing inside the block below goes with that block.
func TestPaginateStaticPositionAtForcedBreak(t *testing.T) {
	const src = `<style>p{margin:0}.o{position:absolute;width:10px;height:10px}</style>
<p>a</p><div id=between class=o></div><p style="break-before:page">b</p>
<div style="break-before:page"><div id=inside class=o></div>c</div>`
	p, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(pd.Pages))
	}
	for _, tc := range []struct {
		id   string
		page int
	}{{"between", 0}, {"inside", 2}} {
		for i, pg := range pd.Pages {
			if got := fragByID(p, pg.Content, tc.id) != nil; got != (i == tc.page) {
				t.Errorf("%s on page %d = %v, want it on page %d only", tc.id, i, got, tc.page)
			}
		}
	}
}

// In a vertical root an absolutely positioned box shows on the page its
// offsets put it on, even where the in-flow blocks of that page end sooner.
func TestPaginateVerticalAbsoluteBoxOnFirstPage(t *testing.T) {
	const src = `<style>@page{size:400px 300px;margin:0}html{writing-mode:vertical-lr}body{margin:0}</style>
<div id=abs style="position:absolute;right:10px;top:0;width:60px;height:30px"></div>
<div style="width:300px;height:50px;break-inside:avoid"></div><div style="width:400px;height:50px;break-inside:avoid"></div>`
	p, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	if fragByID(p, pd.Pages[0].Content, "abs") == nil {
		t.Error("the positioned box is missing from the first page")
	}
}

// A page painted after pagination shows the styles it was laid out with: the
// canvas takes the background a media query chose for the default page area,
// even though the page itself was created with another viewport.
func TestPaginatedCanvasKeepsMediaChosenBackground(t *testing.T) {
	const src = `<!DOCTYPE html><style>@page{size:10in;margin:2in}
body{margin:0;width:4in;height:3in;background:red}
@media (min-width:4in) and (max-width:5in) and (min-height:2in) and (max-height:3in){body{background:green}}</style>text`
	p := NewPage(Options{Width: 800, Height: 600, Print: true, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	pd := p.Paginate(PagedOptions{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}})
	l := NewDisplayList()
	if err := pd.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect {
			if c := it.Paint.Color; c.R != 0 || c.G < 0.4 {
				t.Fatalf("canvas fill %v, want green", c)
			}
			return
		}
	}
	t.Fatal("no canvas fill")
}
