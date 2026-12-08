package onerender

import (
	"math"
	"testing"
)

// png3 is a 3 by 3 orange image.
const png3 = `url(data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAMAAAADCAYAAABWKLW/AAAAEUlEQVR4nGP438HwH4YZcHIAvXcWt9YbiPwAAAAASUVORK5CYII=)`

func listKinds(l *DisplayList, kind ItemKind) int {
	n := 0
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == kind {
			n++
		}
	}
	return n
}

// A body or root that generates no box passes its background to nobody
// (CSS Backgrounds 3 section 2.11.2).
func TestPaintCanvasIgnoresBackgroundOfBoxlessBody(t *testing.T) {
	for _, src := range []string{
		`<body style="background:red;display:none">`,
		`<body style="background:red;display:contents">`,
	} {
		_, l := paintPage(t, src)
		if n := listKinds(l, ItemFillRect); n != 0 {
			t.Errorf("%s paints %d rectangles, want none", src, n)
		}
	}
}

// background-clip: text and border-area do not apply to the canvas.
func TestPaintCanvasBackgroundIgnoresTextClip(t *testing.T) {
	_, l := paintPage(t, `<html style="background:green;background-clip:text;color:transparent">text`)
	if listKinds(l, ItemFillRect) == 0 || listKinds(l, ItemPushClipPath) != 0 {
		t.Errorf("canvas fills %d, clip paths %d; want a plain fill", listKinds(l, ItemFillRect), listKinds(l, ItemPushClipPath))
	}
}

// A box-shadow list that mixes none with shadows is invalid; the earlier
// valid declaration stays.
func TestPaintBoxShadowWithNoneInListIsDropped(t *testing.T) {
	p, l := paintPage(t, `<style>#d{width:50px;height:50px;box-shadow:green 10px 10px inset;box-shadow:none, red 0 -100px, red 100px 0}</style><div id=d></div>`)
	sh := itemsOf(p, l, "d", ItemBoxShadow)
	if len(sh) != 1 || !l.ShadowOf(sh[0]).Inset {
		t.Errorf("shadows = %v, want only the earlier inset one", sh)
	}
}

// A row's shadow follows the row box even though its background goes
// through the cells.
func TestPaintTableRowShadow(t *testing.T) {
	p, l := paintPage(t, `<div style="display:table"><div id=r style="display:table-row;background:#999;box-shadow:0 0 5px black"><div style="display:table-cell;width:40px;height:20px"></div></div></div>`)
	if n := len(itemsOf(p, l, "r", ItemBoxShadow)); n != 1 {
		t.Errorf("row paints %d shadows, want 1", n)
	}
}

// Order of border-image declarations: a longhand before the shorthand is
// reset by it, one after it applies.
func TestBorderImageLonghandOrder(t *testing.T) {
	p := newTestPage(t, `<style>
#a{border:10px solid;border-image-repeat:space;border-image:`+png3+` 1 / 1 / 0 stretch}
#b{border:10px solid;border-image:`+png3+` 1;border-image-repeat:space}
</style><div id=a></div><div id=b></div>`, 800, 600)
	a, b := p.tree.Style(byIDNoFail(p, "a")), p.tree.Style(byIDNoFail(p, "b"))
	if a.Paint.BorderImage == nil || b.Paint.BorderImage == nil {
		t.Fatal("no border image")
	}
	if a.Paint.BorderImage.RepeatX != BorderImageRepeatStretch {
		t.Errorf("shorthand after the longhand: repeat %v, want stretch", a.Paint.BorderImage.RepeatX)
	}
	if b.Paint.BorderImage.RepeatX != BorderImageRepeatSpace {
		t.Errorf("longhand after the shorthand: repeat %v, want space", b.Paint.BorderImage.RepeatX)
	}
}

// space: with room for one tile the tile sits in the middle and is not
// repeated; the extra space also goes around the tiles of a border image.
func TestPaintBorderImageSpaceSingleTile(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="position:absolute;left:0;top:0;width:35px;height:35px;border:32px solid;border-image:`+png3+` 1 / 32px;border-image-repeat:space"></div>`)
	var single int
	for _, i := range itemsOf(p, l, "d", ItemImage) {
		if it := l.Item(i); !l.ImageOf(i).Tiled && it.Rect.W == 32 && it.Rect.H == 32 && math.Abs(it.Rect.X-33.5) < 0.6 {
			single++
		}
	}
	if single == 0 {
		t.Errorf("no single centred tile among %d images", len(itemsOf(p, l, "d", ItemImage)))
	}
}

// background-repeat: space with room for fewer than two tiles draws one.
func TestPaintBackgroundSpaceDrawsOneTile(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="width:48px;height:48px;background:`+png3+` 5px 5px / 32px 32px space"></div>`)
	imgs := itemsOf(p, l, "d", ItemImage)
	if len(imgs) != 1 || l.ImageOf(imgs[0]).Tiled {
		t.Errorf("space with one tile: %d images, tiled=%v", len(imgs), len(imgs) > 0 && l.ImageOf(imgs[0]).Tiled)
	}
}

// round in one axis with the other auto keeps the image's proportions.
func TestPaintBackgroundRoundKeepsAspect(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="width:72px;height:72px;background:`+png3+` 0 0 / 32px auto round no-repeat"></div>`)
	imgs := itemsOf(p, l, "d", ItemImage)
	if len(imgs) != 1 {
		t.Fatalf("%d images", len(imgs))
	}
	if r := l.Item(imgs[0]).Rect; math.Abs(r.W-36) > 0.01 || math.Abs(r.H-36) > 0.01 {
		t.Errorf("tile %vx%v, want 36x36", r.W, r.H)
	}
}

// Colours in the newer syntaxes interpolate in Oklab when no space is named.
func TestPaintGradientDefaultsToOklabForModernColors(t *testing.T) {
	p, l := paintPage(t, `<div id=a style="width:60px;height:20px;background:linear-gradient(to right,rgb(255,0,0),color(srgb 0 1 0))"></div>
<div id=b style="width:60px;height:20px;background:linear-gradient(to right,rgb(255,0,0),rgb(0,255,0))"></div>`)
	stops := func(id string) int {
		fills := itemsOf(p, l, id, ItemFillRect)
		if len(fills) == 0 {
			t.Fatalf("%s: no fill", id)
		}
		_, st := l.GradientOf(l.Item(fills[0]).Paint.Gradient)
		return len(st)
	}
	if a, b := stops("a"), stops("b"); a <= 2 || b != 2 {
		t.Errorf("stops: modern colours %d (want sampled), legacy %d (want 2)", a, b)
	}
}

// circle() and ellipse() take closest-corner and farthest-corner.
func TestClipPathCornerKeywords(t *testing.T) {
	ref := Rect{W: 250, H: 275}
	c := &ClipShape{Kind: ClipShapeEllipse, RKw: ExtentFarthestCorner, RKwY: ExtentClosestCorner, PosX: PxLength(175), PosY: PxLength(100)}
	_, _, rx, ry := clipEllipse(c, ref)
	if math.Abs(rx-247.487) > 0.01 || math.Abs(ry-125) > 0.01 {
		t.Errorf("ellipse radii %v, %v; want 247.487, 125", rx, ry)
	}
	c = &ClipShape{Kind: ClipShapeCircle, RKw: ExtentClosestCorner, PosX: PxLength(150), PosY: PxLength(200)}
	_, _, rx, _ = clipEllipse(c, Rect{W: 350, H: 450})
	if math.Abs(rx-250) > 0.01 {
		t.Errorf("circle radius %v, want 250", rx)
	}
}

// Percent radii of inset() are of the reference box.
func TestClipPathInsetRoundPercentOfReferenceBox(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="width:100px;height:100px;background:red;clip-path:inset(80% 0 0 round 8%)"></div>`)
	cl := itemsOf(p, l, "d", ItemPushClipRRect)
	if len(cl) != 1 {
		t.Fatalf("%d rounded clips", len(cl))
	}
	if r := l.Item(cl[0]).Radii; math.Abs(r[0]-8) > 0.01 || math.Abs(r[1]-8) > 0.01 {
		t.Errorf("radius %v, want 8 px", r[:2])
	}
}

// A clip rectangle whose right edge is before the left shows nothing.
func TestClipPropertyReversedEdgesClipEverything(t *testing.T) {
	st := parseClipProperty("rect(0, -50px, 200px, 50px)")
	if st == nil {
		t.Fatal("not parsed")
	}
	for i, l := range st.Pts {
		if l.Px != 0 || l.Pct != 0 {
			t.Errorf("point %d = %v, want the empty shape", i, l)
		}
	}
}

// Viewport scrollbars are not part of the root element's opacity group.
func TestRootOpacityLeavesViewportScrollbars(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<style>html{opacity:.5}</style><body><div style="height:3000px"></div>`)); err != nil {
		t.Fatal(err)
	}
	l := paintList(t, p)
	found := false
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind == ItemFillRect && it.Rect.W == 15 && it.Rect.X == 785 {
			found = true
			if it.Parent != -1 {
				t.Errorf("scrollbar track sits inside item %d", it.Parent)
			}
		}
	}
	if !found {
		t.Error("no scrollbar track")
	}
}

// A clipPath rectangle may give its size in px.
func TestClipPathReferenceAcceptsPxLengths(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="width:50px;height:50px;background:green;clip-path:url(#c)"></div><svg><clipPath id=c><rect width="30px" height="20"/></clipPath></svg>`)
	if n := len(itemsOf(p, l, "d", ItemPushClipPath)); n != 1 {
		t.Errorf("%d clip paths, want 1", n)
	}
}

// clip-path: margin-box on a rounded box curves the margin edge: each radius
// grows by the margins beside it.
func TestClipPathMarginBoxGrowsRadii(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="float:left;width:50px;height:50px;margin:25px;border-radius:50px;background:green;clip-path:margin-box"></div>`)
	cl := itemsOf(p, l, "d", ItemPushClipRRect)
	if len(cl) != 1 {
		t.Fatalf("%d rounded clips", len(cl))
	}
	it := l.Item(cl[0])
	if it.Rect.W != 100 || it.Radii[0] != 50 || it.Radii[1] != 50 {
		t.Errorf("clip %v radii %v, want a 100 px box with 50 px radii", it.Rect, it.Radii)
	}
}

// A CSS-wide keyword on a border-image longhand takes the parent's value; the
// replay of declarations in source order must not read it as a length.
func TestBorderImageOutsetInherit(t *testing.T) {
	p := newTestPage(t, `<style>
#o{border-image-outset:5px;padding:10px}
#c{border:10px solid;border-image:`+png3+` 2}
</style><div id=o><div id=c style="border-image-outset:inherit"></div></div>`, 800, 600)
	b := p.tree.Style(byIDNoFail(p, "c")).Paint.BorderImage
	if b == nil {
		t.Fatal("no border image")
	}
	if b.Outset[0].Kind != LengthPx || b.Outset[0].Px != 5 {
		t.Errorf("inherited outset %+v, want 5px", b.Outset[0])
	}
}

// A stop at an infinite position (division by zero, the infinity constant)
// is a very distant stop, not an automatic one (CSS Values 4 section 10.9).
func TestGradientInfiniteStopPosition(t *testing.T) {
	for _, s := range []string{"calc(1px / 0)", "calc(Infinity * 1px)", "calc(infinity*1px)"} {
		g, ok := parseGradient("linear-gradient(to right in srgb, lime 100px, red "+s+")", Color{})
		if !ok || len(g.Stops) != 2 {
			t.Fatalf("%s: no gradient", s)
		}
		if p := g.Stops[1].Pos; !g.Stops[1].HasPos || p.Kind != LengthPx || p.Px < 1e6 {
			t.Errorf("%s: stop position %+v, want a distant px length", s, p)
		}
	}
}

// A repeating radial gradient whose centre is astronomically far away still
// paints its single colour.
func TestPaintHugeRadialGradientCentre(t *testing.T) {
	p, l := paintPage(t, `<div id=d style="width:30px;height:30px;background-image:repeating-radial-gradient(closest-corner circle at 99999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999999%, green, green)"></div>`)
	if n := len(itemsOf(p, l, "d", ItemFillRect)); n == 0 {
		t.Errorf("no background painted")
	}
}
