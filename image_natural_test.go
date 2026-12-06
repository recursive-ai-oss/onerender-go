package onerender

import (
	"strings"
	"testing"
)

// SVG documents as data URLs: a viewBox only, a width only, a height and a
// viewBox, and no size information at all.
const (
	svgViewBoxOnly = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 20 10'%3E%3Crect width='20' height='10' fill='green'/%3E%3C/svg%3E`
	svgWidthOnly   = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='40'%3E%3Crect width='100%25' height='100%25' fill='green'/%3E%3C/svg%3E`
	svgHeightVB    = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' height='30' viewBox='0 0 20 10'%3E%3Crect width='20' height='10' fill='green'/%3E%3C/svg%3E`
	svgNoSize      = `data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg'%3E%3Crect width='100%25' height='100%25' fill='green'/%3E%3C/svg%3E`
)

// What an SVG says about its own size: absolute width and height are natural
// dimensions, a percentage or nothing is not, and the ratio comes from the
// viewBox, else from a width and height (CSS Images 3 section 5.1; SVG 2
// section 8.2).
func TestSVGNaturalDimensions(t *testing.T) {
	cases := []struct {
		name, doc string
		want      naturalDims
	}{
		{"viewBox only", `<svg viewBox="0 0 20 10"/>`, naturalDims{ratio: 2}},
		{"width only", `<svg width="40"/>`, naturalDims{w: 40, hasW: true}},
		{"height and viewBox", `<svg height="30" viewBox="0 0 20 10"/>`, naturalDims{h: 30, hasH: true, ratio: 2}},
		{"both", `<svg width="30" height="10"/>`, naturalDims{w: 30, h: 10, hasW: true, hasH: true, ratio: 3}},
		{"percent", `<svg width="100%" height="50%" viewBox="0 0 1 1"/>`, naturalDims{ratio: 1}},
		{"units", `<svg width="1in" height="12pt"/>`, naturalDims{w: 96, h: 16, hasW: true, hasH: true, ratio: 6}},
		{"zero height keeps the viewBox ratio", `<svg width="100" height="0" viewBox="0 0 1 1"/>`, naturalDims{w: 100, hasW: true, ratio: 1}},
		{"prolog and comments", "<?xml version='1.0'?><!-- <svg width='9'> --><!DOCTYPE svg [<!ENTITY a 'b'>]><svg width='5' height='5'/>", naturalDims{w: 5, h: 5, hasW: true, hasH: true, ratio: 1}},
		{"width and height beat the viewBox ratio", `<svg width="8" height="32" viewBox="0 0 4 64"/>`, naturalDims{w: 8, h: 32, hasW: true, hasH: true, ratio: 0.25}},
		{"zero viewBox side draws nothing", `<svg width="8" viewBox="0 0 0 8"/>`, naturalDims{w: 8, hasW: true, empty: true}},
		{"nothing", `<svg/>`, naturalDims{}},
		{"not svg", `<html/>`, naturalDims{}},
	}
	for _, c := range cases {
		got := svgNatural([]byte(c.doc))
		got.vbW, got.vbH = 0, 0 // the viewBox size is internal
		if got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

// An image with only a ratio has the default object size to take its width
// from the box; one with a width and no ratio keeps the default height; one
// with a height and a ratio takes its width from the ratio (CSS Images 3
// section 5.3, CSS 2.2 section 10.3.2).
func TestSVGImageUsedSizes(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;width:200px">
<img id=a src="`+svgViewBoxOnly+`"><br>
<img id=b src="`+svgWidthOnly+`"><br>
<img id=c src="`+svgHeightVB+`"><br>
<img id=d src="`+svgNoSize+`"><br>
<img id=e style="width:100px" src="`+svgViewBoxOnly+`"><br>
<img id=f style="height:20px" src="`+svgWidthOnly+`">`, 800, 600)
	for id, want := range map[string][2]float64{
		"a": {200, 100}, // ratio only: as wide as the box leaves room for
		"b": {40, 150},  // width only: the default height
		"c": {60, 30},   // height and ratio
		"d": {300, 150}, // nothing: the default object size
		"e": {100, 50},
		"f": {40, 20},
	} {
		r := rectOf(t, p, id)
		if !near(r.W, want[0]) || !near(r.H, want[1]) {
			t.Errorf("#%s is %vx%v, want %vx%v", id, r.W, r.H, want[0], want[1])
		}
	}
}

// With no ratio there is nothing to preserve, so contain and cover give the
// image the whole area, whatever width it has; with a ratio they fit it
// (CSS Backgrounds 3 section 3.9).
func TestLayerSizeWithoutRatio(t *testing.T) {
	area := Rect{W: 100, H: 60}
	contain := &BgLayer{SizeKw: SizeContain}
	cover := &BgLayer{SizeKw: SizeCover}
	widthOnly := naturalDims{w: 8, hasW: true}
	ratio := naturalDims{ratio: 2}
	for _, c := range []struct {
		ly   *BgLayer
		nat  naturalDims
		w, h float64
	}{
		{contain, widthOnly, 100, 60},
		{cover, widthOnly, 100, 60},
		{contain, ratio, 100, 50},
		{cover, ratio, 120, 60},
	} {
		if w, h := layerSize(c.ly, area, c.nat); !near(w, c.w) || !near(h, c.h) {
			t.Errorf("%+v: %vx%v, want %vx%v", c.nat, w, h, c.w, c.h)
		}
	}
	// auto auto: the natural width, and the height the default size gives.
	auto := &BgLayer{}
	if w, h := layerSize(auto, area, widthOnly); !near(w, 8) || !near(h, 60) {
		t.Errorf("width only, auto: %vx%v", w, h)
	}
	if w, h := layerSize(auto, area, ratio); !near(w, 100) || !near(h, 50) {
		t.Errorf("ratio only, auto: %vx%v", w, h)
	}
}

// A vector image is drawn afresh at the size it is shown, so one with no
// natural size fills the box and the picture is placed by its own
// preserveAspectRatio; a ratio-only image under object-fit: none is as big
// as the content box lets it be.
func TestSVGImageDrawnAtConcreteSize(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><img id=i style="width:100px;height:100px;object-fit:none" src="`+svgViewBoxOnly+`">`)
	idx := itemsOf(p, l, "i", ItemImage)
	if len(idx) != 1 {
		t.Fatalf("%d image items", len(idx))
	}
	if r := l.Item(idx[0]).Rect; !near(r.X, 0) || !near(r.Y, 25) || !near(r.W, 100) || !near(r.H, 50) {
		t.Errorf("image drawn at %+v, want 100x50 centred in the box", r)
	}
	svg, ok := p.ImageSVG(l.ImageOf(idx[0]).Image)
	if !ok || !strings.Contains(string(svg), `width="100" height="50"`) {
		t.Errorf("markup %q does not carry the concrete size", svg)
	}
}

// An embedded object whose data is an image shows it like an img, and a
// video with no frames shows its poster (HTML Standard sections 4.8.7 to
// 4.8.9).
func TestEmbeddedImageResources(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0">
<embed id=e src="`+svgHeightVB+`" style="display:block">
<object id=o data="`+svgHeightVB+`" style="display:block"></object>
<video id=v poster="`+svgHeightVB+`" style="display:block"></video>
<embed id=n src="data:text/plain,hello">`, 800, 600)
	for _, id := range []string{"e", "o", "v"} {
		if r := rectOf(t, p, id); !near(r.W, 60) || !near(r.H, 30) {
			t.Errorf("#%s is %vx%v, want 60x30", id, r.W, r.H)
		}
	}
	if p.boxOf[byID(t, p, "n")] != nil {
		t.Error("an embed that names no image got a box")
	}
}

// The width and height attributes of an svg element are presentational
// hints: an author declaration, even auto, wins over them; a zero dimension
// does not give a degenerate ratio.
func TestSVGSizeAttributesAreHints(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><style>#b{width:auto;height:auto}</style>
<svg id=a width="50" height="20"></svg><br>
<svg id=b width="100" height="0" viewBox="0 0 1 1"></svg>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.W, 50) || !near(r.H, 20) {
		t.Errorf("#a is %vx%v", r.W, r.H)
	}
	if r := rectOf(t, p, "b"); !near(r.W, 100) || !near(r.H, 100) {
		t.Errorf("#b is %vx%v, want 100x100", r.W, r.H)
	}
}

// An svg with a percentage width contributes the default object width to a
// shrink-to-fit parent, and an svg with only a ratio contributes nothing
// (CSS Sizing 3 section 5.2.2); a flex item holding it shrinks to the room.
func TestSVGIntrinsicContribution(t *testing.T) {
	p := newTestPage(t, `<div style="display:flex;align-items:center;width:100px;height:100px">
<div style="line-height:0"><svg id=s height="100%" width="100%" viewBox="0 0 1 1"></svg></div></div>
<div id=m style="width:max-content;line-height:0"><svg viewBox="0 0 1 1"></svg></div>
<div id=n style="width:max-content;line-height:0"><svg></svg></div>`, 800, 600)
	wantRect(t, p, "s", 8, 8, 100, 100)
	if r := rectOf(t, p, "m"); !near(r.W, 0) {
		t.Errorf("a ratio-only svg made a %v wide box", r.W)
	}
	if r := rectOf(t, p, "n"); !near(r.W, 300) {
		t.Errorf("an svg with no size made a %v wide box", r.W)
	}
}

// A ratio-only svg flex item with a margin stretches into the room the margin
// leaves (CSS Flexbox 1 section 9.2; CSS 2.2 section 10.3.3).
func TestSVGFlexItemMarginRoom(t *testing.T) {
	p := newTestPage(t, `<div style="display:flex;width:150px"><svg id=s viewBox="0 0 200 200" style="margin-right:50px;flex:1 0 auto"></svg></div>`, 800, 600)
	wantRect(t, p, "s", 8, 8, 100, 100)
}

// min-height and max-height with a content keyword on a replaced element are
// its natural height (CSS Sizing 3 section 5.1).
func TestReplacedContentKeywordHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0">
<svg id=a width="0" height="100" style="width:100px;height:10px;min-height:min-content"></svg><br>
<svg id=b width="0" height="100" style="width:100px;height:1000px;max-height:min-content"></svg>`, 800, 600)
	for _, id := range []string{"a", "b"} {
		if r := rectOf(t, p, id); !near(r.H, 100) {
			t.Errorf("#%s is %v high, want 100", id, r.H)
		}
	}
}

// The overflow of an svg element is hidden unless the author says otherwise,
// so as a flex item it has no automatic minimum size and shrinks.
func TestSVGFlexItemShrinks(t *testing.T) {
	p := newTestPage(t, `<div style="display:flex;width:100px;height:100px"><svg id=s style="flex-grow:1"><rect width=150 height=150 /></svg></div>`, 800, 600)
	if r := rectOf(t, p, "s"); !near(r.W, 100) {
		t.Errorf("svg flex item is %v wide, want 100", r.W)
	}
}

// A CSS transform on an svg element is written in the transform attribute's
// own grammar, an invalid one is dropped so the attribute stands, and an
// invalid transform-origin attribute is ignored.
func TestSVGCSSTransformMarkup(t *testing.T) {
	markup := func(inner string) string {
		p := newTestPage(t, `<svg id=s>`+inner+`</svg>`, 800, 600)
		m, ok := svgMarkupStyled(p.tree, byID(t, p, "s"), p.svgCascade, p.svgClipDefs)
		if !ok {
			t.Fatal("no markup")
		}
		return m
	}
	if m := markup(`<rect width="1" height="1" style="transform: translateY(-100px)" transform="scale(0.5)"/>`); !strings.Contains(m, `transform="matrix(1 0 0 1 0 -100)"`) || strings.Contains(m, "scale(0.5)") || strings.Contains(m, "translateY") {
		t.Errorf("valid style transform: %s", m)
	}
	if m := markup(`<rect width="1" height="1" style="transform: scale(invalid)" transform="rotate(90)"/>`); !strings.Contains(m, `transform="rotate(90)"`) || strings.Contains(m, "invalid") {
		t.Errorf("invalid style transform: %s", m)
	}
	if m := markup(`<rect width="1" height="1" transform-origin="bottom top"/>`); strings.Contains(m, "transform-origin") {
		t.Errorf("invalid origin kept: %s", m)
	}
	if m := markup(`<rect width="1" height="1" transform-origin="bottom left"/>`); !strings.Contains(m, `transform-origin="bottom left"`) {
		t.Errorf("valid origin dropped: %s", m)
	}
}

// overflow: visible written by the author on an img lets the picture spill
// past the content box; without it the box clips (CSS Overflow 3).
func TestImageOverflowVisibleSpills(t *testing.T) {
	draw := func(style string) Rect {
		p, l := paintPage(t, `<body style="margin:0"><img id=i style="width:25px;height:50px;object-fit:none;`+style+`" src="`+svgHeightVB+`">`)
		idx := itemsOf(p, l, "i", ItemImage)
		if len(idx) != 1 {
			t.Fatalf("%d image items", len(idx))
		}
		return l.Item(idx[0]).Rect
	}
	if r := draw(""); r.W > 25.01 {
		t.Errorf("clipped image is %v wide", r.W)
	}
	if r := draw("overflow:visible"); !near(r.W, 60) {
		t.Errorf("overflowing image is %v wide, want 60", r.W)
	}
}
