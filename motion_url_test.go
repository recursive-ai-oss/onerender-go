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
