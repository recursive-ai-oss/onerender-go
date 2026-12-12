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

// The x and y properties a rule gives stand for the attributes (SVG 2
// section 4.2), and the HTML inside answers hit tests through the same
// placement.
func TestForeignObjectGeometryPropertiesAndHit(t *testing.T) {
	p := regressPage(t, `<style>#fo{x:30px;y:12px}</style><svg width=200 height=100 style="display:block"><foreignObject id=fo x=5 y=5 width=40 height=20><div id=d style="height:10px">hi</div></foreignObject></svg>`, 400, 300)
	wantRect(t, p, "fo", 30, 12, 40, 20)
	res, ok := p.HitTest(35, 15)
	if !ok || res.Element != byID(t, p, "d") {
		t.Errorf("hit = %v %v, want the div", res.Element, ok)
	}
	if res, ok := p.HitTest(10, 15); !ok || res.Element == byID(t, p, "d") || res.Element == byID(t, p, "fo") {
		t.Errorf("hit outside the box = %v", res.Element)
	}
}

// A userSpaceOnUse filter region is in the user space of the svg, where the
// foreignObject's box stands at the element's x and y, not at the origin.
func TestForeignObjectFilterRegionInUserSpace(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><svg width=200 height=100 style="display:block"><defs><filter id=f filterUnits=userSpaceOnUse x=0 y=0 width=100 height=50><feFlood flood-color=red /></filter></defs><foreignObject x=30 y=10 width=40 height=20 style="filter:url(#f)"><div>hi</div></foreignObject></svg>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for i, it := range l.Items() {
		if it.Kind != ItemPushFilter {
			continue
		}
		for _, op := range l.FilterOf(i) {
			found = true
			if op.Region.X > 0.01 || op.Region.Y > 0.01 || op.Region.X+op.Region.W < 99.9 || op.Region.Y+op.Region.H < 49.9 {
				t.Errorf("region %v does not hold the user space rectangle 0,0,100,50", op.Region)
			}
		}
	}
	if !found {
		t.Fatal("no filter pushed")
	}
}

// An svg inserted into a foreignObject's HTML, with foreignObject elements of
// its own, lays out as a fresh page does (the replaced svg box must not build
// its elements as flow content).
func TestForeignObjectNestedSVGInsertedIncrementally(t *testing.T) {
	runIncremental(t, 6142, 1, true, incMode{foreign: true, extra: incAbsolute})
}
