package onerender

import "testing"

// offset-path: url() follows the outline of the SVG shape it names, in the
// user space whose origin is the coord-box corner (Motion Path 1 section 2.1).
func TestMotionPathURLShapes(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}
#w{width:400px;height:200px}
#b{width:50px;height:50px;offset-rotate:0deg;offset-path:url(#s);%s}</style>
<div id=w><div id=b></div></div>
<svg width=400 height=200><defs>%s</defs></svg>`
	cases := []struct {
		name, decl, shape string
		x, y              float64
	}{
		// The anchor is the box centre, so the box sits 25px up and left of
		// the point on the outline.
		{"path", "offset-distance:100px", `<path id="s" d="m 100 60 v 200"/>`, 75, 35 + 100},
		{"rect clockwise from its corner", "offset-distance:300px", `<rect id="s" x="100" width="200" height="200"/>`, 275, 75},
		{"circle starts on the right", "offset-distance:25%", `<circle id="s" cx="150" cy="100" r="50"/>`, 125, 125},
		{"ellipse", "offset-distance:25%", `<ellipse id="s" cx="200" cy="100" rx="100" ry="50"/>`, 175, 125},
		{"line", "offset-distance:10px", `<line id="s" x1="10" y1="20" x2="110" y2="20"/>`, 20 - 25 + 0, 20 - 25},
		{"polygon wraps", "offset-distance:400px", `<polygon id="s" points="0,0 100,0 100,100 0,100"/>`, -25, -25},
	}
	for _, c := range cases {
		src := page
		i := indexOf(src, "%s")
		src = src[:i] + c.decl + src[i+2:]
		j := indexOf(src, "%s")
		src = src[:j] + c.shape + src[j+2:]
		r := rectOf(t, newTestPage(t, src, 500, 400), "b")
		if !near(r.X, c.x) || !near(r.Y, c.y) {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.name, r.X, r.Y, c.x, c.y)
		}
	}
}

// The outline is placed against the chosen coord-box and the box's own layout
// position, relative offsets included, plays no part (Motion Path 1 section 2.1).
func TestMotionPathURLCoordBox(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}
#o{width:300px;height:100px;padding:50px;border:50px solid black}
#b{position:relative;left:100px;width:50px;height:50px;offset-rotate:0deg;offset-path:url(#s) %s}</style>
<div id="o"><div id="b"></div></div>
<svg width="400" height="200"><rect id="s" x="%s" y="%s" width="100" height="100"/></svg>`
	cases := []struct {
		box, x, y string
		wx, wy    float64
	}{
		{"border-box", "150", "100", 125, 75},
		{"padding-box", "100", "50", 50 + 100 - 25, 50 + 50 - 25},
		{"content-box", "50", "0", 100 + 50 - 25, 100 - 25},
	}
	for _, c := range cases {
		src := page
		for _, v := range []string{c.box, c.x, c.y} {
			i := indexOf(src, "%s")
			src = src[:i] + v + src[i+2:]
		}
		r := rectOf(t, newTestPage(t, src, 500, 400), "b")
		if !near(r.X, c.wx) || !near(r.Y, c.wy) {
			t.Errorf("%s: got (%v, %v), want (%v, %v)", c.box, r.X, r.Y, c.wx, c.wy)
		}
	}
}

// A path element's direction at the start of a closed outline is that of its
// first segment, not a bisector with the closing one.
func TestMotionPathURLStartDirection(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}#b{width:50px;height:50px;offset-path:url(#s)}</style>
<div id="b"></div><svg width="400" height="200"><rect id="s" x="150" y="100" width="100" height="100"/></svg>`
	r := rectOf(t, newTestPage(t, page, 500, 400), "b")
	if !near(r.X, 125) || !near(r.Y, 75) || !near(r.W, 50) || !near(r.H, 50) {
		t.Errorf("got %v, want an unrotated 50px box at (125, 75)", r)
	}
}

// A shape() offset path stays open unless it says close: past its end the
// box stops there instead of running back along an implied closing line.
func TestMotionShapeStaysOpen(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}#b{width:100px;height:100px;offset-rotate:0deg;
offset-path:shape(from 50px 50px, hline by 600px, vline to 450px);offset-distance:%s}</style><div id="b"></div>`
	for _, c := range []struct {
		dist   string
		wx, wy float64
	}{{"800px", 600, 200}, {"5000px", 600, 400}} {
		src := page[:indexOf(page, "%s")] + c.dist + page[indexOf(page, "%s")+2:]
		r := rectOf(t, newTestPage(t, src, 800, 600), "b")
		if !near(r.X, c.wx) || !near(r.Y, c.wy) {
			t.Errorf("distance %s: got (%v, %v), want (%v, %v)", c.dist, r.X, r.Y, c.wx, c.wy)
		}
	}
}

// A ray(sides) that starts on the edge of the containing block and points
// inwards reaches the opposite edge.
func TestMotionRaySidesFromEdge(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}#c{width:100px;height:100px}
#b{position:relative;width:50px;height:50px;transform-origin:0 0;offset-path:ray(90deg sides);offset-distance:100%;offset-position:auto;offset-anchor:0 0;offset-rotate:0deg}</style>
<div id="c"><div id="b"></div></div>`
	r := rectOf(t, newTestPage(t, page, 400, 400), "b")
	if !near(r.X, 100) || !near(r.Y, 0) {
		t.Errorf("got (%v, %v), want (100, 0)", r.X, r.Y)
	}
}

// On a circle the direction at a sampled vertex is the tangent, whichever way
// the sampling falls.
func TestMotionPathURLCircleTangent(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0}#b{width:50px;height:50px;offset-path:url(#s);offset-distance:25%}</style>
<div id="b"></div><svg width="400" height="200"><circle id="s" cx="150" cy="100" r="50"/></svg>`
	r := rectOf(t, newTestPage(t, page, 500, 400), "b")
	// A quarter turn from the rightmost point faces left: the box is turned
	// half a turn about its centre at (150, 150).
	if !near(r.X, 125) || !near(r.Y, 125) || !near(r.W, 50) || !near(r.H, 50) {
		t.Errorf("got %v, want a 50px box at (125, 125)", r)
	}
}
