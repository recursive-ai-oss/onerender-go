package onerender

import "testing"

func TestPagesHaveNoViewportScrollbar(t *testing.T) {
	doc := parseHTML(t, `<style>html,body{margin:0}@page{size:300px 200px;margin:10px 20px}</style><div style="width:100vw;height:100vh;background:#0f0"></div><div style="width:100vw;height:100vh;background:#00f"></div>`)
	p := NewPage(Options{Width: 800, Height: 600, Print: true, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	d := p.Paginate(PagedOptions{Width: 300, Height: 200})
	if len(d.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(d.Pages))
	}
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect || it.Kind == ItemFillPath || it.Kind == ItemBorder {
			n++
			if it.Kind == ItemFillRect && it.Rect != (Rect{20, 10, 260, 180}) {
				t.Errorf("rectangle %v, want only the box over the whole page area", it.Rect)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d shapes painted, want the box alone", n)
	}
	if p.opts.Scrollbars != ScrollbarsClassic {
		t.Error("the page's scrollbar mode was not restored")
	}
}

func TestCanvasBackgroundRunsOnAcrossPages(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:300px 100px;margin:0}html,body{margin:0}body{background:linear-gradient(red,blue) 0 0/40px 150px no-repeat}</style><div style="height:90px;break-after:page"></div><div style="height:90px">b</div>`, PagedOptions{})
	if len(d.Pages) != 2 {
		t.Fatalf("%d pages", len(d.Pages))
	}
	var got [2]Rect
	for i := range got {
		l := NewDisplayList()
		if err := d.PaintPage(l, i, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.Items() {
			if it.Kind == ItemFillRect {
				got[i] = it.Rect
				break
			}
		}
	}
	// The picture is 150px tall: 100px on the first page, the last 50px on
	// the second, which starts one page area down the document.
	if got[0] != (Rect{0, 0, 40, 100}) || got[1] != (Rect{0, 0, 40, 50}) {
		t.Errorf("pieces %v %v", got[0], got[1])
	}
}

func TestPageViewportUnitsUseDefaultPageBox(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:200vh 100vw;margin:10vw}</style><p>x`, PagedOptions{Width: 480, Height: 288})
	pb := d.Pages[0]
	if pb.Size != [2]float64{576, 480} || pb.Margin != [4]float64{48, 48, 48, 48} {
		t.Errorf("size %v margin %v", pb.Size, pb.Margin)
	}
}

func TestPageWidthAndHeightResizeThePageBox(t *testing.T) {
	_, d := paginate(t, `<style>@page{width:150vw;height:200vh;margin:0;margin-top:20vw;size:1234px}</style><p>x`, PagedOptions{Width: 480, Height: 288})
	if s := d.Pages[0].Size; s != [2]float64{720, 576 + 96} {
		t.Errorf("size %v", s)
	}
}

func TestPageOrientationTurnsTheSheet(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:200px 100px;margin:0;page-orientation:rotate-right}html,body{margin:0}</style><div style="height:100px;background:red"></div>`, PagedOptions{})
	pb := d.Pages[0]
	if pb.Rotation != 90 || pb.PrintSize() != [2]float64{100, 200} {
		t.Fatalf("rotation %d, sheet %v", pb.Rotation, pb.PrintSize())
	}
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if k := l.Item(0).Kind; k != ItemPushTransform {
		t.Errorf("first item %v, want the quarter turn", k)
	}
	if x, y := l.Item(0).Matrix.Apply(0, 0); x != 100 || y != 0 {
		t.Errorf("origin maps to %v,%v, want the sheet's top right corner", x, y)
	}
}

func TestNegativePageMarginsGrowThePageArea(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:300px;margin:-20px}html,body{margin:0}</style><div style="height:340px">x</div>`, PagedOptions{})
	if len(d.Pages) != 1 || d.Pages[0].Area != (Rect{-20, -20, 340, 340}) {
		t.Errorf("%d pages, area %v", len(d.Pages), d.Pages[0].Area)
	}
}

func TestPageNamesOfFlexItemsAndEmptyBoxesAreIgnored(t *testing.T) {
	_, d := paginate(t, `<style>html,body{margin:0}</style><div>a</div><div style="display:flex"><div style="page:b">b</div><div style="page:c">c</div></div><div>d</div>`, PagedOptions{})
	if len(d.Pages) != 1 {
		t.Errorf("flex items: %d pages, want 1", len(d.Pages))
	}
	_, d = paginate(t, `<style>html,body{margin:0}</style><div>a</div><div style="page:b;height:0">b</div><div>c</div>`, PagedOptions{})
	if len(d.Pages) != 1 {
		t.Errorf("zero height: %d pages, want 1", len(d.Pages))
	}
}

func TestPageFontShorthandReachesMarginBoxes(t *testing.T) {
	_, d := paginate(t, `<style>@page{margin:50px 100px;font:20px Ahem;@top-left{content:"xx";text-align:left}}</style><p>x`, PagedOptions{})
	mbs := d.Pages[0].MarginBoxes
	if len(mbs) != 1 {
		t.Fatalf("%d margin boxes", len(mbs))
	}
	// Ahem's glyphs are as wide as the font is tall, so two of them are 40px.
	if c := mbs[0].TextCenter[0] - mbs[0].Rect.X; c < 19.9 || c > 20.1 {
		t.Errorf("text centre %v from the box's left edge, want 20", c)
	}
}

func TestAbsoluteBoxEndingOnPageEdgeMakesNoExtraPage(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:100px 100px;margin:0}html,body{margin:0}</style><div style="position:absolute;top:0;left:0;width:10px;height:200px;overflow:clip;contain:size"><div style="height:99px"></div><div style="height:99px"></div><div style="height:99px"></div></div>a<div style="break-before:page">b</div>`, PagedOptions{})
	if len(d.Pages) != 2 {
		t.Errorf("%d pages, want 2", len(d.Pages))
	}
}
