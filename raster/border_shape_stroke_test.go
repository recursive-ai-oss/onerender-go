package raster_test

import (
	"bytes"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// The stroke of a border-shape is the area an SVG renderer gives the same
// polygon stroked with miter joins, edge pixels included: the parts of the
// stroke are merged before they are filled, so two parts that share an edge
// pixel do not add their coverage.
func TestBorderShapeStrokeEqualsSVGPolygonStroke(t *testing.T) {
	shape := `<body style="margin:0"><div style="position:absolute;top:20px;left:0;width:190px;height:190px;box-sizing:content-box;border-shape:shape(from 0% 0%, line to 100% 0%, line to 50% 100%, close);border:10px solid purple;background:green"></div>`
	ref := `<body style="margin:0"><svg viewBox="0 0 200 200" xmlns="http://www.w3.org/2000/svg" style="position:absolute;top:20px;left:0;width:200px;height:200px;overflow:visible;stroke:purple;stroke-width:10px;border:5px solid transparent;fill:green"><polygon points="0,0 200,0, 100,200"/></svg>`
	o := render.Options{Width: 240, Height: 240}
	a, err := render.HTML(shape, "", o)
	if err != nil {
		t.Fatal(err)
	}
	b, err := render.HTML(ref, "", o)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		n, worst := 0, 0
		for i := range a.Pix {
			if d := int(a.Pix[i]) - int(b.Pix[i]); d != 0 {
				n++
				worst = max(worst, d, -d)
			}
		}
		t.Fatalf("%d channels differ, by up to %d levels", n, worst)
	}
}
