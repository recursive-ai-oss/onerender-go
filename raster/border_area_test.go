package raster_test

import (
	"image/color"
	"strings"
	"testing"
)

// png3 is a 3 by 3 orange image.
const png3 = `data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAMAAAADCAYAAABWKLW/AAAAEUlEQVR4nGP438HwH4YZcHIAvXcWt9YbiPwAAAAASUVORK5CYII=`

// The picture of a replaced element is trimmed to the curve of its content
// edge (CSS Backgrounds 3 section 5.4).
func TestReplacedImageFollowsBorderRadius(t *testing.T) {
	at := shot(t, `<img src="`+png3+`" style="display:block;width:100px;height:100px;border-radius:50%">`)
	if got := at(50, 50); got.R < 200 || got.B > 50 {
		t.Fatalf("centre = %v, want the orange picture", got)
	}
	if got := at(3, 3); got != white {
		t.Fatalf("corner = %v, want the page behind the rounded corner", got)
	}
}

// A slice of a vector border image starts on a texel boundary, so the
// neighbouring slice does not bleed into its first column.
func TestBorderImageVectorSliceEdgeIsExact(t *testing.T) {
	svg := `data:image/svg+xml,` + strings.NewReplacer("<", "%3C", ">", "%3E", "#", "%23", " ", "%20", `"`, "%27").Replace(
		`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100"><rect width="10" height="100" fill="yellow"/><rect x="10" width="60" height="100" fill="blue"/><rect x="70" width="30" height="100" fill="aqua"/></svg>`)
	at := shot(t, `<div style="width:0;height:50px;border:50px solid red;border-image:url(`+svg+`) 0 30 0 10 / 50px stretch"></div>`)
	if got := at(50, 75); got != cyan {
		t.Fatalf("first column of the right edge = %v, want aqua", got)
	}
	if got := at(0, 75); got != (color.NRGBA{255, 255, 0, 255}) {
		t.Fatalf("left edge = %v, want yellow", got)
	}
}

// background-clip: border-area keeps the background to what the border
// paints, so the gaps of a dashed border show the page.
func TestBorderAreaClipFollowsDashes(t *testing.T) {
	at := shot(t, `<div style="width:60px;height:60px;border:20px dashed transparent;background-image:linear-gradient(#00f,#00f);background-clip:border-area"></div>`)
	blue, gaps := 0, 0
	for x := 0; x < 100; x++ {
		if at(x, 10) == blueC {
			blue++
		} else if at(x, 10) == white {
			gaps++
		}
	}
	if blue == 0 || gaps == 0 {
		t.Fatalf("top border row has %d blue and %d white pixels, want dashes with gaps", blue, gaps)
	}
	if got := at(50, 50); got != white {
		t.Fatalf("padding box = %v, want white", got)
	}
}

// A border-shape with one shape strokes it centred on the half-border-box
// path, which for inset(0) is the border ring itself; border-area shows the
// background through exactly that ring.
func TestBorderAreaClipOfStrokedShape(t *testing.T) {
	at := shot(t, `<div style="box-sizing:border-box;width:100px;height:100px;border:10px solid transparent;border-shape:inset(0);background-image:linear-gradient(#0f0,#0f0);background-origin:border-box;background-clip:border-area"></div>`)
	if got := at(2, 50); got != lime {
		t.Fatalf("outer edge of the ring = %v, want the background", got)
	}
	if got := at(50, 50); got != white {
		t.Fatalf("inside the ring = %v, want white", got)
	}
}

// An image whose author lets its overflow show is not trimmed to the radii
// of its content edge.
func TestReplacedImageOverflowVisibleIgnoresBorderRadius(t *testing.T) {
	at := shot(t, `<img src="`+png3+`" style="display:block;width:100px;height:100px;border-radius:50%;overflow:visible">`)
	if got := at(3, 3); got.R < 200 {
		t.Fatalf("corner = %v, want the picture", got)
	}
}
