package onerender

import (
	"math"
	"strings"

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
// container's content box (CSS Overflow 4 section 3.3). Only containers whose
// lines run in the reading direction of a left-to-right inline axis are
// handled; in a vertical mode the line runs down the page (up for
// sideways-lr).
func (q *painter) ellipsisCut(f *Fragment) (ellCut, bool) {
	if q.vcutSet {
		return q.vcut, q.vcutOK
	}
	line := f.parent
	for line != nil && line.Kind != FragLine {
		line = line.parent
	}
	if line == nil || line.parent == nil {
		return ellCut{}, false
	}
	cont := line.parent
	if cont.Kind != FragBox || cont.Box == nil {
		return ellCut{}, false
	}
	if text, ok := q.clampEll[line]; ok {
		// The block ellipsis of a line-clamped container follows the last
		// text of its last line, which is painted whole (CSS Overflow 4
		// section 3.1.1).
		if q.clampLast[line] == f {
			// Trailing white space hangs and does not move the ellipsis.
			end, room := len(strings.TrimRight(f.Text, " \t\n\r")), 0.0
			for _, r := range f.Runs {
				for i, a := range r.Advances {
					if i < len(r.Clusters) && r.Clusters[i] < end {
						room += a
					}
				}
			}
			return ellCut{room: room + 1e-4, ell: q.shapeEllipsis(text, cont.Box.Style), ellText: text}, true
		}
		return ellCut{}, false
	}
	if vertical := cont.Box.Style.WritingMode.Vertical(); vertical && !cont.clipY || !vertical && !cont.clipX {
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
		f         *Fragment
		left, top float64
	}
	var leaves []leaf
	type frame struct {
		f        *Fragment
		off, top float64
	}
	stack := []frame{{line, 0, 0}}
	for len(stack) > 0 && len(leaves) < 1<<16 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fr.f.Kind == FragText {
			leaves = append(leaves, leaf{fr.f, fr.off, fr.top})
			continue
		}
		for i := len(fr.f.Children) - 1; i >= 0; i-- {
			c := fr.f.Children[i]
			stack = append(stack, frame{c, fr.off + c.X, fr.top + c.Y})
		}
	}
	// Along the line: the horizontal axis, or the vertical one in a vertical
	// mode, measured from where the line starts.
	mode := cont.Box.Style.WritingMode
	vertical := mode.Vertical()
	bottomUp := mode.flow() == flowSLR
	limit := cont.padL + cont.contW - line.X
	if vertical {
		limit = cont.padT + cont.contH - line.Y
		if bottomUp {
			limit = line.Y + line.H - cont.padT
		}
	}
	along := func(l leaf) (start, length float64) {
		switch {
		case bottomUp:
			return line.H - (l.top + l.f.H), l.f.H
		case vertical:
			return l.top, l.f.H
		}
		return l.left, l.f.W
	}
	end := 0.0
	for _, l := range leaves {
		s, n := along(l)
		end = math.Max(end, s+n)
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
		start, length := along(l)
		switch {
		case done:
			cuts[l.f] = ellCut{hide: true}
		case start+length <= budget+1e-6:
			// kept whole
		default:
			cuts[l.f] = ellCut{room: math.Max(budget-start, 0), ell: ell, ellText: text}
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
