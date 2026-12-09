package raster_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// Geometry properties a rule sets on a shape stand for its attributes (SVG 2
// section 4.2).
func TestSVGGeometryPropertiesFromRules(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><style>rect{width:20px;height:10px;fill:green}</style><svg width="40" height="20"><rect/></svg>`, "", render.Options{Width: 40, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	green := color.NRGBA{0, 128, 0, 255}
	if a, b, c := px(img, 19, 9), px(img, 21, 9), px(img, 19, 11); a != green || b == green || c == green {
		t.Errorf("rect edges: %v %v %v, want a 20x10 green rectangle", a, b, c)
	}
}

// Font-relative and viewport units in shape attributes resolve against the
// element's font and the viewport, and the root's font for rem.
func TestSVGAttributeUnits(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0;font-size:10px"><style>:root{font-size:20px}</style><svg width="100" height="20"><rect width="2em" height="10" fill="green"/><rect y="10" width="1rem" height="10" fill="blue"/></svg>`, "", render.Options{Width: 100, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	green, blue := color.NRGBA{0, 128, 0, 255}, color.NRGBA{0, 0, 255, 255}
	if a, b := px(img, 19, 5), px(img, 21, 5); a != green || b == green {
		t.Errorf("2em edge: %v then %v, want green up to x=20", a, b)
	}
	if a, b := px(img, 19, 15), px(img, 21, 15); a != blue || b == blue {
		t.Errorf("1rem edge: %v then %v, want blue up to x=20", a, b)
	}
}

// An svg inherits stroke properties from the HTML around it, and math
// functions in them resolve.
func TestSVGInheritsStrokeFromHTML(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><div style="stroke:green;stroke-width:calc(2px * 3)"><svg width="20" height="20"><line x1="0" y1="10" x2="20" y2="10"/></svg></div>`, "", render.Options{Width: 20, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	green := color.NRGBA{0, 128, 0, 255}
	if a, b, c := px(img, 10, 7), px(img, 10, 12), px(img, 10, 14); a != green || b != green || c == green {
		t.Errorf("line rows 7, 12, 14: %v %v %v, want a 6px green line over rows 7 to 12", a, b, c)
	}
}

// Font rules reach the text of an svg.
func TestSVGTextTakesFontFromRules(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><style>text{font:40px/1 "Liberation Mono";fill:green}</style><svg width="100" height="60"><text x="0" y="45">X</text></svg>`, "", render.Options{Width: 100, Height: 60})
	if err != nil {
		t.Fatal(err)
	}
	green := false
	for y := 0; y < 20; y++ { // a 40px capital reaches above row 20; 16px text would not
		for x := 0; x < 100; x++ {
			if c := px(img, x, y); c.G > 100 && c.R < 50 {
				green = true
			}
		}
	}
	if !green {
		t.Error("no text pixels in the top rows: the font size did not reach the svg text")
	}
}

// An offset-path of path() moves an SVG shape: the anchor lands on the point of
// the path and the shape turns with it (CSS Motion Path 1 section 2).
func TestSVGOffsetPath(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><svg width="100" height="100"><rect x="50" y="50" width="20" height="10" fill="green" style="transform-box:fill-box;transform-origin:0 0;offset-path:path('M10,10v100');offset-distance:0;offset-anchor:0 0"/></svg>`, "", render.Options{Width: 100, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	// The path starts at (10,10) heading down, so the shape turns a quarter
	// turn about its corner: 10 wide by 20 tall, hanging left of x=10.
	green := color.NRGBA{0, 128, 0, 255}
	if a, b, c := px(img, 5, 20), px(img, 15, 20), px(img, 5, 35); a != green || b == green || c == green {
		t.Errorf("got %v %v %v, want green at (5,20) only", a, b, c)
	}
}
