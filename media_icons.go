package onerender

// The glyphs of the built-in media controls are drawn from outlines on a
// 24-unit grid, shown at 20 units, which is how browsers size them. Each
// outline is kept as path data and parsed once.
//
// Third-party data: the outline path data below comes from Material Icons,
// Copyright Google LLC, licensed under the Apache License, Version 2.0
// (LICENSE-APACHE; https://github.com/google/material-design-icons). See
// NOTICE. The play triangle and the overflow dots are our own, fitted to
// browser output.

// mediaIconScale is the size of one grid unit of a control glyph in CSS px.
const mediaIconScale = 20.0 / 24.0

// iconOutline is a parsed outline: path verbs with their coordinates, on the
// 24-unit grid.
type iconOutline struct {
	verbs  []PathVerb
	coords []float64
}

var (
	iconVolumeUp = mustIcon("M3 9v6h4l5 5V4L7 9H3z" +
		"M16.5 12c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02z" +
		"M14 3.23v2.06c2.89.86 5 3.54 5 6.71s-2.11 5.85-5 6.71v2.06c4.01-.91 7-4.49 7-8.77s-2.99-7.86-7-8.77z")
	iconVolumeDown = mustIcon("M18.5 12c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02z" +
		"M5 9v6h4l5 5V4L9 9H5z")
	iconVolumeOff = mustIcon("M16.5 12c0-1.77-1.02-3.29-2.5-4.03v2.21l2.45 2.45c.03-.2.05-.41.05-.63z" +
		"M19 12c0 .94-.2 1.82-.54 2.64l1.51 1.51C20.63 14.91 21 13.5 21 12c0-4.28-2.99-7.86-7-8.77v2.06c2.89.86 5 3.54 5 6.71z" +
		"M4.27 3L3 4.27 7.73 9H3v6h4l5 5v-6.73l4.25 4.25c-.67.52-1.42.93-2.25 1.18v2.06c1.38-.31 2.63-.95 3.69-1.81L19.73 21 21 19.73l-9-9L4.27 3z" +
		"M12 4L9.91 6.09 12 8.18V4z")
	iconFullscreen     = mustIcon("M7 14H5v5h5v-2H7v-3z M5 10h2V7h3V5H5v5z M17 17h-3v2h5v-5h-2v3z M14 5v2h3v3h2V5h-5z")
	iconFullscreenExit = mustIcon("M5 16h3v3h2v-5H5v2z M8 8H5v2h5V5H8v3z M14 19h2v-3h3v-2h-5v5z M16 8V5h-2v5h5V8h-3z")
	iconSpeed          = mustIcon("M13.05 9.79L10 7.5v9l3.05-2.29L16 12z" +
		"M11 4.07V2.05c-2.01.2-3.84 1-5.32 2.21L7.1 5.69c1.11-.86 2.44-1.44 3.9-1.62z" +
		"M5.69 7.1L4.26 5.68C3.05 7.16 2.25 8.99 2.05 11h2.02c.18-1.46.76-2.79 1.62-3.9z" +
		"M4.07 13H2.05c.2 2.01 1 3.84 2.21 5.32l1.43-1.43c-.86-1.1-1.44-2.43-1.62-3.89z" +
		"m1.61 6.74C7.16 20.95 9 21.75 11 21.95v-2.02c-1.46-.18-2.79-.76-3.9-1.62l-1.42 1.43z" +
		"M22 12c0 5.16-3.92 9.42-8.95 9.95v-2.02C16.97 19.41 20 16.05 20 12s-3.03-7.41-6.95-7.93V2.05C18.08 2.58 22 6.84 22 12z")
	iconPause = mustIcon("M6 19h4V5H6v14z M14 5v14h4V5h-4z")
)

// mustIcon parses SVG-style path data made of M, L, H, V, C, S and Z commands
// in absolute and relative form; the data is part of the program, so a
// mistake in it is a programming error.
func mustIcon(d string) iconOutline {
	var o iconOutline
	var x, y, sx, sy, lcx, lcy float64
	var haveC bool
	var cmd byte
	i := 0
	num := func() float64 {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		j := i
		if j < len(d) && (d[j] == '-' || d[j] == '+') {
			j++
		}
		seenDot := false
		for j < len(d) {
			if d[j] >= '0' && d[j] <= '9' {
				j++
			} else if d[j] == '.' && !seenDot {
				seenDot = true
				j++
			} else {
				break
			}
		}
		if j == i {
			panic("icon path: number expected")
		}
		v, ok := parseSimpleFloat(d[i:j])
		if !ok {
			panic("icon path: bad number " + d[i:j])
		}
		i = j
		return v
	}
	move := func(px, py float64) {
		o.verbs = append(o.verbs, VerbMove)
		o.coords = append(o.coords, px, py)
	}
	line := func(px, py float64) {
		o.verbs = append(o.verbs, VerbLine)
		o.coords = append(o.coords, px, py)
	}
	for {
		for i < len(d) && (d[i] == ' ' || d[i] == ',') {
			i++
		}
		if i >= len(d) {
			break
		}
		if c := d[i]; c >= 'A' && c <= 'z' {
			cmd = c
			i++
		}
		rel := cmd >= 'a'
		base := func() (float64, float64) {
			if rel {
				return x, y
			}
			return 0, 0
		}
		bx, by := base()
		switch cmd | 0x20 {
		case 'm':
			x, y = bx+num(), by+num()
			sx, sy = x, y
			move(x, y)
			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
			haveC = false
		case 'l':
			x, y = bx+num(), by+num()
			line(x, y)
			haveC = false
		case 'h':
			x = bx + num()
			line(x, y)
			haveC = false
		case 'v':
			y = by + num()
			line(x, y)
			haveC = false
		case 'c', 's':
			var c1x, c1y float64
			if cmd|0x20 == 'c' {
				c1x, c1y = bx+num(), by+num()
			} else if haveC {
				c1x, c1y = 2*x-lcx, 2*y-lcy
			} else {
				c1x, c1y = x, y
			}
			c2x, c2y := bx+num(), by+num()
			ex, ey := bx+num(), by+num()
			o.verbs = append(o.verbs, VerbCubic)
			o.coords = append(o.coords, c1x, c1y, c2x, c2y, ex, ey)
			x, y, lcx, lcy, haveC = ex, ey, c2x, c2y, true
		case 'z':
			o.verbs = append(o.verbs, VerbClose)
			x, y = sx, sy
			haveC = false
		default:
			panic("icon path: unknown command")
		}
	}
	return o
}

// parseSimpleFloat reads a plain decimal number (sign, digits, one dot).
func parseSimpleFloat(s string) (float64, bool) {
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	var v, frac float64
	scale := 1.0
	seen := false
	dot := false
	for k := 0; k < len(s); k++ {
		switch ch := s[k]; {
		case ch == '.':
			dot = true
		case ch >= '0' && ch <= '9':
			seen = true
			if dot {
				scale /= 10
				frac += float64(ch-'0') * scale
			} else {
				v = v*10 + float64(ch-'0')
			}
		default:
			return 0, false
		}
	}
	if !seen {
		return 0, false
	}
	v += frac
	if neg {
		v = -v
	}
	return v, true
}

// emit appends the outline to b with the grid point (12, 12) at (cx, cy) and
// one grid unit being s px.
func (o *iconOutline) emit(b *PathBuilder, cx, cy, s float64) {
	k := 0
	pt := func() (float64, float64) {
		px, py := cx+(o.coords[k]-12)*s, cy+(o.coords[k+1]-12)*s
		k += 2
		return px, py
	}
	for _, v := range o.verbs {
		switch v {
		case VerbMove:
			b.MoveTo(pt())
		case VerbLine:
			b.LineTo(pt())
		case VerbCubic:
			x1, y1 := pt()
			x2, y2 := pt()
			x3, y3 := pt()
			b.CubicTo(x1, y1, x2, y2, x3, y3)
		case VerbClose:
			b.Close()
		}
	}
}

// circlePath adds a circle as four cubic curves.
func circlePath(b *PathBuilder, cx, cy, r float64) {
	const k = 0.5522847498307936
	b.MoveTo(cx+r, cy)
	b.CubicTo(cx+r, cy+k*r, cx+k*r, cy+r, cx, cy+r)
	b.CubicTo(cx-k*r, cy+r, cx-r, cy+k*r, cx-r, cy)
	b.CubicTo(cx-r, cy-k*r, cx-k*r, cy-r, cx, cy-r)
	b.CubicTo(cx+k*r, cy-r, cx+r, cy-k*r, cx+r, cy)
	b.Close()
}
