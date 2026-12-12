package onerender

import "recursiveai.org/go/oneimage"

// resolveStrokeOverlaps rewrites a stroke made of overlapping polygons (one
// per segment and join) as non-overlapping polygons that cover the same area.
// Filled as they are, the parts would add their partial coverage where they
// share an edge pixel, so a pixel half covered by two abutting parts would
// look fully covered; resolved, the edge pixels get the coverage of the union
// (the same thing an SVG renderer does with a stroke). A path that cannot be
// resolved is returned unchanged.
func resolveStrokeOverlaps(p Path) Path {
	if len(p.Verbs) == 0 {
		return p
	}
	var b oneimage.PathBuilder
	ci := 0
	for _, v := range p.Verbs {
		switch v {
		case VerbMove:
			b.MoveTo(p.Coords[ci], p.Coords[ci+1])
			ci += 2
		case VerbLine:
			b.LineTo(p.Coords[ci], p.Coords[ci+1])
			ci += 2
		case VerbQuad:
			b.QuadTo(p.Coords[ci], p.Coords[ci+1], p.Coords[ci+2], p.Coords[ci+3])
			ci += 4
		case VerbCubic:
			b.CubicTo(p.Coords[ci], p.Coords[ci+1], p.Coords[ci+2], p.Coords[ci+3], p.Coords[ci+4], p.Coords[ci+5])
			ci += 6
		case VerbClose:
			b.Close()
		}
	}
	op, err := b.Path()
	if err != nil {
		return p
	}
	res, err := op.Resolve(oneimage.FillNonZero)
	if err != nil {
		return p
	}
	figs, err := res.Flatten(oneimage.DefaultFlatnessTolerance)
	if err != nil {
		return p
	}
	var out PathBuilder
	for _, f := range figs {
		for i, pt := range f.Points {
			if i == 0 {
				out.MoveTo(pt.X, pt.Y)
			} else {
				out.LineTo(pt.X, pt.Y)
			}
		}
		if len(f.Points) > 0 {
			out.Close()
		}
	}
	return out.P
}
