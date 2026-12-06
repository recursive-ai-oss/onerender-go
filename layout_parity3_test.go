package onerender

import "testing"

// A drop-down select keeps one pixel of room above and below its label
// inside whatever padding the author gives it (observed in browsers), so
// 14px text with 4px padding and a 1px border is 28px tall.
func TestSelectKeepsInnerRoomUnderAuthorPadding(t *testing.T) {
	p := regressPage(t, `<select id=s style="font:14px/20px 'Liberation Sans';padding:4px 8px;border:1px solid"><option>Aa</option></select>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.H, 28) {
		t.Errorf("select height = %v, want 28", r.H)
	}
}

// With the default padding the select is 19px tall, as before.
func TestSelectDefaultHeight(t *testing.T) {
	p := regressPage(t, `<select id=s><option>Aa</option></select>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.H, 19) {
		t.Errorf("select height = %v, want 19", r.H)
	}
}

// The label's height is whole pixels of ascent plus descent with no line
// gap, so a 20px select is 26px tall.
func TestSelectLabelHeightIgnoresLineGap(t *testing.T) {
	p := regressPage(t, `<select id=s style="font-size:20px"><option>Aa</option></select>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.H, 26) {
		t.Errorf("select height = %v, want 26", r.H)
	}
}

func borderOnPage(t *testing.T, pd *PagedDocument, i int) BorderData {
	t.Helper()
	l := NewDisplayList()
	if err := pd.PaintPage(l, i, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for k, it := range l.Items() {
		if it.Kind == ItemBorder {
			return *l.BorderOf(k)
		}
	}
	t.Fatalf("page %d has no border", i)
	return BorderData{}
}

// A box cut by a page has no border at the cut or where it resumes
// (box-decoration-break: slice).
func TestSlicedBoxHasNoBorderAtThePageBreak(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}div{border:10px solid;height:400px;box-sizing:border-box}</style><div>a</div>`, 300, 200, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	first, second := borderOnPage(t, pd, 0), borderOnPage(t, pd, 1)
	if first.Sides[2].Width != 0 || first.Sides[0].Width == 0 {
		t.Errorf("first page sides top %v bottom %v, want a top and no bottom border", first.Sides[0].Width, first.Sides[2].Width)
	}
	if second.Sides[0].Width != 0 || second.Sides[2].Width == 0 {
		t.Errorf("second page sides top %v bottom %v, want no top and a bottom border", second.Sides[0].Width, second.Sides[2].Width)
	}
}

// A block that overhangs a fixed-height parent ending exactly at the end of
// a page shows on the last page it reaches, without the parent.
func TestOverhangOfBoxEndingAtPageEndContinues(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}.p{height:200px}.c{height:500px;border:10px solid}</style><div class=p><div class=c></div></div>`, 300, 200, [4]float64{})
	if len(pd.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(pd.Pages))
	}
	for i := 2; i < len(pd.Pages); i++ {
		var boxes int
		var walk func(f *Fragment)
		walk = func(f *Fragment) {
			for _, c := range f.Children {
				if c.Kind == FragBox && c.H > 0 && c.Node != NoNode {
					boxes++
				}
				walk(c)
			}
		}
		walk(pd.Pages[i].Content)
		if boxes == 0 {
			t.Errorf("page %d shows nothing of the overhang", i)
		}
	}
}

// The margin before a grid container that moves whole onto the next page
// stays there.
func TestGridPushedToNextPageKeepsPrecedingMargin(t *testing.T) {
	_, pd := paginateHTML(t, `<style>body{margin:0}.a{height:100px;margin-bottom:20px}.g{display:grid}.g div{height:150px;contain:size}</style><div class=a></div><div class=g><div id=i></div></div>`, 300, 200, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	var item *Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		for _, c := range f.Children {
			if c.Kind == FragBox && c.H == 150 && item == nil {
				item = c
			}
			walk(c)
		}
	}
	walk(pd.Pages[1].Content)
	if item == nil {
		t.Fatal("the row is not on page 2")
	}
	y := item.Y
	for f := item.parent; f != nil && f != pd.Pages[1].Content; f = f.parent {
		y += f.Y
	}
	if !near(y, 20) {
		t.Errorf("row at y=%v on page 2, want 20", y)
	}
}

// A gradient used as list-style-image becomes the marker: a box one em
// square.
func TestGradientListMarkerIsOneEmSquare(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0"><li style="list-style-image:linear-gradient(blue,blue);font-size:20px">text</li></ul>`, 400, 300)
	var found bool
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		if f.Kind == FragBox && f.W == 20 && f.H == 20 {
			found = true
		}
		for _, c := range f.Children {
			walk(c)
		}
	}
	walk(p.Root())
	if !found {
		t.Error("no 20px square marker box")
	}
}

// An svg with no size takes the size the page gave it, and a background in
// the root's style paints the whole image.
func TestSVGForDrawingSizesAndFillsRoot(t *testing.T) {
	in := []byte(`<svg xmlns='http://www.w3.org/2000/svg' style='background: blue'></svg>`)
	got := string(svgForDrawing(svgAtSize(in, 300, 150, svgNatural(in), false)))
	want := `<svg xmlns="http://www.w3.org/2000/svg" style="background: blue" width="300" height="150"><rect width="100%" height="100%" fill="blue"/></svg>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	sized := `<svg width='10' height='10'><circle r='3'/></svg>`
	if got := string(svgForDrawing([]byte(sized))); got != sized {
		t.Errorf("a sized svg without a background changed: %s", got)
	}
}

func firstChildBox(t *testing.T, p *Page, id string) *Fragment {
	t.Helper()
	var found *Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		if f.Node != NoNode && attrOr(p.tree, f.Node, "id") == id && found == nil {
			found = f
		}
		for _, c := range f.Children {
			walk(c)
		}
	}
	walk(p.Root())
	if found == nil || len(found.Children) == 0 {
		t.Fatalf("no fragment for %s", id)
	}
	return found.Children[0]
}

// The marker of an empty list item sits where it does on the first line of
// one with text: the line's baseline is the same either way.
func TestEmptyListItemMarkerSitsOnTheTextBaseline(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0"><li id=a style="list-style-image:url(data:image/svg+xml,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20width%3D%2715%27%20height%3D%2715%27%3E%3C%2Fsvg%3E)">&nbsp;</li><li id=b style="list-style-image:url(data:image/svg+xml,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20width%3D%2715%27%20height%3D%2715%27%3E%3C%2Fsvg%3E)"></li></ul>`, 400, 300)
	a, b := firstChildBox(t, p, "a"), firstChildBox(t, p, "b")
	if a.Y != b.Y || a.H != b.H {
		t.Errorf("marker of the item with text at y=%v h=%v, of the empty one at y=%v h=%v", a.Y, a.H, b.Y, b.H)
	}
}

// Appearance-disabling properties set to revert leave a control's native
// look alone; any other author value turns it off.
func TestRevertedBorderKeepsNativeLook(t *testing.T) {
	p := regressPage(t, `<button id=a style="border-top-style:revert;background-color:revert">x</button><button id=b style="border-top-style:solid">x</button>`, 400, 300)
	if p.tree.nodes[byID(t, p, "a")].style.nat.css {
		t.Error("a reverted border counted as author styling")
	}
	if !p.tree.nodes[byID(t, p, "b")].style.nat.css {
		t.Error("a solid border did not count as author styling")
	}
}

// The font-feature-settings descriptor of an @font-face rule gives the
// face's default features; the style's own settings replace them by tag.
func TestFaceFeatureDefaultsYieldToStyle(t *testing.T) {
	face := &FontFace{features: []FontFeature{{"smcp", 1}, {"liga", 0}}}
	st := NewStyle()
	got := fontFeatures(st, face)
	if len(got) != 2 || got[0].Value != 1 || got[1].Value != 0 {
		t.Fatalf("defaults = %v", got)
	}
	st.FontFeatures = []FontFeature{{"smcp", 0}}
	got = fontFeatures(st, face)
	if len(got) != 2 || got[0].Value != 0 {
		t.Errorf("with a style setting = %v, want smcp replaced", got)
	}
}

// An outside marker sits before the first line's text, so a text indent
// moves it too.
func TestOutsideMarkerFollowsTextIndent(t *testing.T) {
	p := regressPage(t, `<ul style="margin:0;padding:0"><li id=a>x</li><li id=b style="text-indent:20px">x</li></ul>`, 400, 300)
	a, b := firstChildBox(t, p, "a"), firstChildBox(t, p, "b")
	if !near(b.X-a.X, 20) {
		t.Errorf("marker moved by %v, want the 20px indent", b.X-a.X)
	}
}

// A gradient stop keeps the colour it names even where it lies outside the
// sRGB gamut, so interpolating in a wider space passes through it; a plain
// colour is clamped.
func TestGradientStopKeepsWideGamutColour(t *testing.T) {
	g, ok := parseGradient("linear-gradient(in lch, red, lch(42 119 171), blue)", Color{})
	if !ok || len(g.Stops) != 3 {
		t.Fatalf("parse failed: %v %v", ok, g)
	}
	if c := g.Stops[1].Color; !(c.R < 0 || c.G < 0 || c.B < 0 || c.R > 1 || c.G > 1 || c.B > 1) {
		t.Errorf("stop colour %v was clamped", c)
	}
	if c, _ := cssColor("lch(42 119 171)", Color{}); c.R < 0 || c.G < 0 || c.B < 0 || c.R > 1 || c.G > 1 || c.B > 1 {
		t.Errorf("plain colour %v was not clamped", c)
	}
}

// A single top or bottom keyword in transform-origin sets the vertical
// offset and leaves the horizontal one centred; two keywords may come in
// either order (CSS Transforms 1 section 6).
func TestTransformOriginKeywords(t *testing.T) {
	c, p0, p100 := PercentLength(50), PercentLength(0), PercentLength(100)
	cases := []struct {
		in   string
		x, y Length
	}{
		{"top", c, p0},
		{"bottom", c, p100},
		{"left", p0, c},
		{"right top", p100, p0},
		{"top right", p100, p0},
		{"bottom left", p0, p100},
		{"center", c, c},
	}
	for _, tc := range cases {
		x, y := parseOriginPair(splitSpaces(tc.in), c, c)
		if x != tc.x || y != tc.y {
			t.Errorf("%q = %v %v, want %v %v", tc.in, x, y, tc.x, tc.y)
		}
	}
}

// The two lines of a double border in a collapsing table are drawn across
// the whole collapsed border, not once for each half.
func TestCollapsedDoubleBorderKeepsItsStyle(t *testing.T) {
	p := regressPage(t, `<table style="border-collapse:collapse;border:6px double"><tr><td>x</td></tr></table>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	widest := 0.0
	for i, it := range l.Items() {
		if it.Kind != ItemBorder {
			continue
		}
		for _, s := range l.BorderOf(i).Sides {
			if s.Style == BorderDouble && s.Width > widest {
				widest = s.Width
			}
		}
	}
	if widest < 6 {
		t.Errorf("widest double side is %v, want the whole 6px border", widest)
	}
}
