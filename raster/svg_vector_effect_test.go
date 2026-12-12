package raster_test

import (
	"strconv"
	"testing"

	"recursiveai.org/go/onerender/render"
)

// vector-effect: non-scaling-stroke keeps a stroke's width whatever the
// viewBox scale does to the drawing (SVG 2 section 13.6): a 1-unit line in a
// viewBox scaled by 8 stays one pixel wide, and an uneven stretch leaves both
// strokes the same width.
func TestSVGNonScalingStroke(t *testing.T) {
	count := func(style string, w, h int, vb, par string) (maxRun int) {
		img, err := render.HTML(`<body style="margin:0"><svg width="`+strconv.Itoa(w)+`" height="`+strconv.Itoa(h)+`" viewBox="`+vb+`" preserveAspectRatio="`+par+`">`+
			`<path d="M 5 0 L 5 10" stroke="black" stroke-width="1" fill="none" `+style+`/></svg>`, "", render.Options{Width: float64(w), Height: float64(h)})
		if err != nil {
			t.Fatal(err)
		}
		row := h / 2
		dark := 0
		for x := 0; x < w; x++ {
			if c := px(img, x, row); c.R < 128 {
				dark++
			}
		}
		return dark
	}
	if got := count("", 80, 80, "0 0 10 10", "xMidYMid"); got < 6 {
		t.Fatalf("scaled stroke is %d px wide, want about 8", got)
	}
	for _, par := range []string{"xMidYMid", "none"} {
		if got := count(`vector-effect="non-scaling-stroke"`, 80, 80, "0 0 10 10", par); got < 1 || got > 2 {
			t.Errorf("%s: non-scaling stroke is %d px wide, want 1", par, got)
		}
	}
	// Stretched four times wider than high: still one pixel across.
	if got := count(`vector-effect="non-scaling-stroke"`, 160, 40, "0 0 10 10", "none"); got < 1 || got > 2 {
		t.Errorf("stretched: non-scaling stroke is %d px wide, want 1", got)
	}
}

// A style sheet rule gives the property as well as the attribute does.
func TestSVGNonScalingStrokeFromRule(t *testing.T) {
	img, err := render.HTML(`<body style="margin:0"><style>path{stroke:black;stroke-width:1;fill:none}.n{vector-effect:non-scaling-stroke}</style>`+
		`<svg width="80" height="80" viewBox="0 0 10 10"><path class="n" d="M 5 0 L 5 10"/></svg>`, "", render.Options{Width: 80, Height: 80})
	if err != nil {
		t.Fatal(err)
	}
	dark := 0
	for x := 0; x < 80; x++ {
		if px(img, x, 40).R < 128 {
			dark++
		}
	}
	if dark < 1 || dark > 2 {
		t.Errorf("a rule's non-scaling stroke is %d px wide, want 1", dark)
	}
}
