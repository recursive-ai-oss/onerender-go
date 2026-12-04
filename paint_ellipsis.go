package onerender

import (
	"math"

	"recursiveai.org/go/onefont"
)

// ellCut says how one text fragment paints on a line that text-overflow
// shortens: hidden entirely, or cut to room px of glyphs with the ellipsis
// run following.
type ellCut struct {
	hide    bool
	room    float64
	ell     *GlyphRun
	ellText string
}

// ellipsisCut returns the cut of a text fragment, ok false when its line is
// painted whole. The line is shortened when its block container clips the
// inline axis, text-overflow is not clip and the line's content ends past the
// container's content box (CSS Overflow 4 section 3.3). Only left-to-right
// containers are handled.
func (q *painter) ellipsisCut(f *Fragment) (ellCut, bool) {
	if f.Box != nil && f.Box.Style.WritingMode.Vertical() {
		return ellCut{}, false
	}
	line := f.parent
	for line != nil && line.Kind != FragLine {
		line = line.parent
	}
	if line == nil || line.parent == nil {
		return ellCut{}, false
	}
	cont := line.parent
	if cont.Kind != FragBox || cont.Box == nil || !cont.clipX {
		return ellCut{}, false
	}
	cs := cont.Box.Style
	if cs.Paint.TextOverflow == "" || cs.Direction == DirectionRTL {
		return ellCut{}, false
	}
	if c, ok := q.ell[line]; ok {
		cut, ok := c[f]
		return cut, ok
	}
	cuts := q.lineEllipsis(line, cont)
	if q.ell == nil {
		q.ell = map[*Fragment]map[*Fragment]ellCut{}
	}
	q.ell[line] = cuts
	cut, ok := cuts[f]
	return cut, ok
}

// lineEllipsis works out the cuts of every text fragment on a line.
func (q *painter) lineEllipsis(line, cont *Fragment) map[*Fragment]ellCut {
	type leaf struct {
		f    *Fragment
		left float64
	}
	var leaves []leaf
	type frame struct {
		f   *Fragment
		off float64
	}
	stack := []frame{{line, 0}}
	for len(stack) > 0 && len(leaves) < 1<<16 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fr.f.Kind == FragText {
			leaves = append(leaves, leaf{fr.f, fr.off})
			continue
		}
		for i := len(fr.f.Children) - 1; i >= 0; i-- {
			c := fr.f.Children[i]
			stack = append(stack, frame{c, fr.off + c.X})
		}
	}
	limit := cont.padL + cont.contW - line.X
	end := 0.0
	for _, l := range leaves {
		end = math.Max(end, l.left+l.f.W)
	}
	if len(leaves) == 0 || end <= limit+1e-6 {
		return nil
	}
	cs := cont.Box.Style
	text := cs.Paint.TextOverflow
	ell := q.shapeEllipsis(text, cs)
	ew := 0.0
	if ell != nil {
		for _, a := range ell.Advances {
			ew += a
		}
	}
	budget := limit - ew
	cuts := map[*Fragment]ellCut{}
	done := false
	for _, l := range leaves {
		switch {
		case done:
			cuts[l.f] = ellCut{hide: true}
		case l.left+l.f.W <= budget+1e-6:
			// kept whole
		default:
			cuts[l.f] = ellCut{room: math.Max(budget-l.left, 0), ell: ell, ellText: text}
			done = true
		}
	}
	return cuts
}

// shapeEllipsis shapes the replacement string with the container's font.
func (q *painter) shapeEllipsis(text string, st *Style) *GlyphRun {
	if text == "" {
		return nil
	}
	lc := &layoutCtx{p: q.p, fonts: q.p.fonts, ts: q.p.ts, lim: q.p.limits}
	defer q.p.fpool.releasePieces(q.p.fpool.markPieces())
	ps := []byte(text)
	levels := make([]onefont.BidiLevel, 1)
	ps2 := lc.shapePieces(ps, 0, len(ps), st, levels, func(int) int { return 0 }, nil)
	if len(ps2) == 0 {
		return nil
	}
	r := &GlyphRun{Face: ps2[0].face, Size: ps2[0].size}
	for _, p := range ps2 {
		if p.face != r.Face {
			break
		}
		r.Glyphs = append(r.Glyphs, p.glyphs...)
		r.Advances = append(r.Advances, p.adv...)
		for _, c := range p.cl {
			r.Clusters = append(r.Clusters, int(c))
		}
	}
	return r
}
