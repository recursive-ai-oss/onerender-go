package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// Content one pixel past a border box whose edges lie on pixel boundaries is
// content, not an anti-aliasing fringe, so a filter referring to the element
// sees it (Filter Effects 1 section 4.3).
func TestSVGFilterSeesOverflowPastPixelAlignedBox(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><svg width="0" height="0"><filter id="f" color-interpolation-filters="sRGB"><feColorMatrix values="1 0 0 0 0, 0 1 0 0 0, 0 0 1 0 0, 0 0 0 1 0"/></filter></svg>
<div style="position:absolute;left:10px;top:10px;width:30px;height:20px;background:#00f;filter:url(#f)"><div style="position:absolute;left:0;top:20px;width:30px;height:1px;background:#000"></div></div>`, 60, 50, render.Options{})
	want(t, "inside the box", at(20, 15), color.NRGBA{0, 0, 255, 255})
	want(t, "row past the box", at(20, 30), color.NRGBA{0, 0, 0, 255})
}

// A filter that gives x and y but no width or height keeps the default size of
// 120% of the box, so the region still reaches past the far edges (Filter
// Effects 1 section 4.3).
func TestSVGFilterRegionKeepsDefaultSize(t *testing.T) {
	at := renderPage(t, `<body style="margin:0"><svg width="0" height="0"><filter id="f" x="-0.2" y="-0.2" color-interpolation-filters="sRGB"><feOffset dx="-20" dy="0"/></filter></svg>
<div style="position:absolute;left:40px;top:10px;width:100px;height:20px;background:#00f;filter:url(#f)"></div>`, 200, 50, render.Options{})
	want(t, "shifted box start", at(21, 20), color.NRGBA{0, 0, 255, 255})
	want(t, "shifted box end", at(118, 20), color.NRGBA{0, 0, 255, 255})
	want(t, "past the shifted box", at(125, 20), color.NRGBA{255, 255, 255, 255})
}
