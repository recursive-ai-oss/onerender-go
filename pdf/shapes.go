package pdf

import (
	"math"

	"recursiveai.org/go/onerender"
)

const kappa = 0.5522847498307936

// rectOp writes the rectangle as a subpath.
func (c *content) rectOp(r onerender.Rect) { c.op("re", r.X, r.Y, r.W, r.H) }

// rrectOp writes a rounded rectangle as one closed subpath. The radii are
// those of [onerender.Radii]: horizontal and vertical for the top-left,
// top-right, bottom-right and bottom-left corners.
func (c *content) rrectOp(r onerender.Rect, ra onerender.Radii) {
	if ra.IsZero() {
		c.rectOp(r)
		return
	}
	ra = ra.Limit(r.W, r.H)
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	c.op("m", x0+ra[0], y0)
	c.op("l", x1-ra[2], y0)
	c.arc(x1-ra[2], y0, x1, y0+ra[3], ra[2], ra[3], 0)
	c.op("l", x1, y1-ra[5])
	c.arc(x1, y1-ra[5], x1-ra[4], y1, ra[4], ra[5], 1)
	c.op("l", x0+ra[6], y1)
	c.arc(x0+ra[6], y1, x0, y1-ra[7], ra[6], ra[7], 2)
	c.op("l", x0, y0+ra[1])
	c.arc(x0, y0+ra[1], x0+ra[0], y0, ra[0], ra[1], 3)
	c.op("h")
}

// arc writes a quarter ellipse from (ax, ay) to (bx, by) as one Bezier curve;
// corner says which quadrant it is (0 top-right, 1 bottom-right, 2
// bottom-left, 3 top-left).
func (c *content) arc(ax, ay, bx, by, rx, ry float64, corner int) {
	if !(rx > 0 && ry > 0) {
		c.op("l", bx, by)
		return
	}
	k := kappa
	switch corner {
	case 0: // (x1-rx, y0) -> (x1, y0+ry)
		c.op("c", ax+float64(rx*k), ay, bx, by-float64(ry*k), bx, by)
	case 1: // (x1, y1-ry) -> (x1-rx, y1)
		c.op("c", ax, ay+float64(ry*k), bx+float64(rx*k), by, bx, by)
	case 2: // (x0+rx, y1) -> (x0, y1-ry)
		c.op("c", ax-float64(rx*k), ay, bx, by+float64(ry*k), bx, by)
	default: // (x0, y0+ry) -> (x0+rx, y0)
		c.op("c", ax, ay-float64(ry*k), bx-float64(rx*k), by, bx, by)
	}
}

// pathOps writes a display-list path. A quadratic curve becomes the cubic
// with the same shape. A figure that was not started by a move is skipped.
func (c *content) pathOps(p onerender.Path) {
	var cx, cy float64
	started := false
	k := 0
	for _, v := range p.Verbs {
		n := v.Coords()
		if k+n > len(p.Coords) {
			return
		}
		co := p.Coords[k : k+n]
		k += n
		switch v {
		case onerender.VerbMove:
			c.op("m", co[0], co[1])
			cx, cy, started = co[0], co[1], true
		case onerender.VerbLine:
			if started {
				c.op("l", co[0], co[1])
				cx, cy = co[0], co[1]
			}
		case onerender.VerbQuad:
			if started {
				c.op("c", cx+float64(2*(co[0]-cx))/3, cy+float64(2*(co[1]-cy))/3,
					co[2]+float64(2*(co[0]-co[2]))/3, co[3]+float64(2*(co[1]-co[3]))/3, co[2], co[3])
				cx, cy = co[2], co[3]
			}
		case onerender.VerbCubic:
			if started {
				c.op("c", co[0], co[1], co[2], co[3], co[4], co[5])
				cx, cy = co[4], co[5]
			}
		case onerender.VerbClose:
			if started {
				c.op("h")
			}
		}
	}
}

// polyOp writes a closed polygon.
func (c *content) polyOp(pts [][2]float64) {
	for i, p := range pts {
		if i == 0 {
			c.op("m", p[0], p[1])
		} else {
			c.op("l", p[0], p[1])
		}
	}
	c.op("h")
}

func unionR(a, b onerender.Rect) onerender.Rect {
	if a.W <= 0 || a.H <= 0 {
		return b
	}
	if b.W <= 0 || b.H <= 0 {
		return a
	}
	x0, y0 := math.Min(a.X, b.X), math.Min(a.Y, b.Y)
	x1, y1 := math.Max(a.X+a.W, b.X+b.W), math.Max(a.Y+a.H, b.Y+b.H)
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func grow(r onerender.Rect, d float64) onerender.Rect {
	return onerender.Rect{X: r.X - d, Y: r.Y - d, W: r.W + 2*d, H: r.H + 2*d}
}
