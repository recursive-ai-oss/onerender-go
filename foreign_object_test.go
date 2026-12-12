package onerender

import "testing"

// The HTML in a foreignObject is laid out at the element's x and y in the
// user space of the svg, through the view box and the transforms above it.
func TestForeignObjectPlacedThroughViewBoxAndTransform(t *testing.T) {
	p := regressPage(t, `<svg id=s width=200 height=100 viewBox="0 0 100 50" style="display:block"><g transform="translate(10 5)"><foreignObject id=fo x=5 y=5 width=40 height=20><div id=d style="height:10px;background:red">hi</div></foreignObject></g></svg>`, 400, 300)
	wantRect(t, p, "fo", 30, 20, 80, 40)
	wantRect(t, p, "d", 30, 20, 80, 20)
}

// preserveAspectRatio centres a view box that does not fill the viewport.
func TestForeignObjectMeetCentres(t *testing.T) {
	p := regressPage(t, `<svg width=200 height=100 viewBox="0 0 100 100" style="display:block"><foreignObject id=fo width=40 height=20><div id=d>hi</div></foreignObject></svg>`, 400, 300)
	wantRect(t, p, "fo", 50, 0, 40, 20)
}
