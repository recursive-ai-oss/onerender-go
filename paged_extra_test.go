package onerender

import (
	"errors"
	"testing"
)

// paginateHTML loads src for print at the given page and paginates it.
func paginateHTML(t *testing.T, src string, w, h float64, margin [4]float64) (*Page, *PagedDocument) {
	t.Helper()
	p := NewPage(Options{Width: w - margin[1] - margin[3], Height: h - margin[0] - margin[2], Print: true, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	return p, p.Paginate(PagedOptions{Width: w, Height: h, Margin: margin})
}

func TestPaginateViewportUnitsFollowPageArea(t *testing.T) {
	// The @page margins make the page area 420 by 248; 100vw must be that,
	// not the size the page was created with.
	_, pd := paginateHTML(t, `<style>@page{margin:10px 20px 30px 40px} body{margin:0} div{width:100vw;height:100vh;background:red}</style><div>a</div>`,
		480, 288, [4]float64{48, 48, 48, 48})
	root := pd.Pages[0].Content
	div := root.Children[0].Children[0]
	if div.W != 420 || div.H != 248 {
		t.Fatalf("div is %vx%v, want 420x248", div.W, div.H)
	}
}

func TestPageMarginEmAndInherit(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{margin:4em} html{margin:0.5in}</style>x`, 480, 288, [4]float64{48, 48, 48, 48})
	if a := pd.Pages[0].Area; a.X != 64 || a.Y != 64 {
		t.Fatalf("em margins: area %v", a)
	}
	_, pd = paginateHTML(t, `<style>@page{margin:13px;margin:inherit} html{margin:0.5in}</style>x`, 480, 288, [4]float64{48, 48, 48, 48})
	if a := pd.Pages[0].Area; a.X != 48 || a.Y != 48 {
		t.Fatalf("inherited margin: area %v", a)
	}
}

func TestPageBoxPaddingAndBorder(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{margin:10px;border:5px solid red;padding:20px}</style>x`, 400, 300, [4]float64{})
	pb := pd.Pages[0]
	if pb.Area != (Rect{35, 35, 330, 230}) {
		t.Fatalf("area %v", pb.Area)
	}
	if pb.Border != [4]float64{5, 5, 5, 5} || pb.Padding != [4]float64{20, 20, 20, 20} || pb.BorderColor.R != 1 {
		t.Fatalf("border %v padding %v colour %v", pb.Border, pb.Padding, pb.BorderColor)
	}
}

func TestAbsoluteBoxesExtendThePages(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}</style><div style="position:absolute;height:300vh">x</div>`, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(pd.Pages))
	}
}

func TestMonolithicOverflowCarriesOn(t *testing.T) {
	// A box with size containment 350vh tall reaches four pages; the text
	// after it is on the fourth.
	_, pd := paginateHTML(t, `<style>body{margin:0}</style><div style="contain:size;width:50px;height:350vh;background:hotpink"></div><p style="margin:0">after</p>`,
		480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 4 {
		t.Fatalf("%d pages, want 4", len(pd.Pages))
	}
	for i, pb := range pd.Pages[:3] {
		found := false
		for _, k := range pb.Content.Children[0].Children {
			if k.Box != nil && k.Box.Style.Contain&ContainSize != 0 {
				found = true
			}
		}
		if !found {
			t.Errorf("page %d holds no piece of the tall box", i+1)
		}
	}
}

func TestFixedBoxInsidePositionedBoxUsesViewport(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div style="position:absolute;top:50vh"><div style="height:250vh"></div><div id="f" style="position:fixed;top:0">fixed text here</div></div>`, 384, 192)
	f := byID(t, p, "f")
	r, ok := p.BoundingClientRect(f)
	if !ok || r.W < 50 || r.Y != 0 {
		t.Fatalf("fixed box %v ok=%v", r, ok)
	}
}

func TestReversedFlexBreaksInVisualOrder(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0} .f{display:flex;flex-direction:column-reverse}</style>
<div class="f"><div>4</div><div style="break-before:page">3</div><div>2</div><div>1</div></div>`, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
}

func TestPaintPage(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{@top-center{content:"Head";background:#ccffcc}} body{margin:0;background:#ffffcc}</style><div style="height:300px">x</div>`,
		480, 288, [4]float64{48, 48, 48, 48})
	l := NewDisplayList()
	for i := range pd.Pages {
		if err := pd.PaintPage(l, i, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if l.Len() == 0 {
			t.Fatalf("page %d painted nothing", i+1)
		}
	}
	if err := pd.PaintPage(l, len(pd.Pages), PaintOptions{}); !errors.Is(err, ErrNoSuchPage) {
		t.Fatalf("out of range: %v", err)
	}
	// Page 1 holds the margin box's fill and the canvas colour.
	if err := pd.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var margin, canvas bool
	for _, it := range l.Items() {
		if it.Kind != ItemFillRect {
			continue
		}
		switch {
		case it.Paint.Color.R > 0.79 && it.Paint.Color.R < 0.81 && it.Rect == pd.Pages[0].MarginBoxes[0].Rect:
			margin = true
		case it.Paint.Color.R == 1 && it.Paint.Color.B < 0.81 && it.Rect.X == 48 && it.Rect.W == 384:
			canvas = true
		}
	}
	if !margin || !canvas {
		t.Fatalf("margin box fill %v, canvas fill %v", margin, canvas)
	}
}

// Layers order @page rules by the layer statement, not by source order
// (CSS Cascade 5 section 6.4.1); an unlayered rule beats any layer.
func TestPageRulesFollowLayerOrder(t *testing.T) {
	_, d := paginate(t, `<style>@layer low, high;
@layer high{@page{margin:0}}
@layer low{@page{margin:30px}}
div{height:10px}</style><div></div>`, PagedOptions{})
	if m := d.Pages[0].Margin; m != [4]float64{0, 0, 0, 0} {
		t.Errorf("margin %v, want 0 from the later layer", m)
	}
	_, d = paginate(t, `<style>@layer high{@page{margin:0}}
@page{margin:30px}
div{height:10px}</style><div></div>`, PagedOptions{})
	if m := d.Pages[0].Margin; m != [4]float64{30, 30, 30, 30} {
		t.Errorf("margin %v, want 30 from the unlayered rule", m)
	}
}
