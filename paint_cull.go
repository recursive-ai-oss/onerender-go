package onerender

import "math"

// Culled paint of long scrollers.
//
// A page with a very long list or a long textarea paints every row and line
// of it, though the clip of the container shows a few screens at most. A
// paint therefore leaves out boxes and lines that lie more than a margin
// (a page of the container, at least cullMinMargin px) above or below the
// band its clip shows. What is left out is outside the clip, so the pixels
// are those of a paint that leaves nothing out, at any scroll position.
//
// Nothing is left out where leaving it out could change a pixel inside the
// band: positioned, floated, transformed, replaced, atomic and table boxes,
// anything that makes a stacking context, vertical writing, boxes whose
// shadows, outlines or border images reach further than cullMaxReach, pages
// painted with tags, paged output, a page with media or animations, and
// the text of a focused editing host (typing patches the lines it painted).
// The reach of text shadows and glyphs is read from the box's own style and
// that of the text it holds directly.
//
// A list painted for scroll patching follows a scroll by moving a transform;
// the content it holds covers the band plus the margin, so a scroll further
// than the margin needs a new paint (see patchScroll).

const (
	// cullMinMargin is the least distance in px a box must lie beyond the
	// band to be left out.
	cullMinMargin = 256
	// cullMaxReach is the most ink in px a box may draw beyond its own
	// extent and still be left out; it stays well inside the margin.
	cullMaxReach = 128
	// cullMinKids is the number of children a parent needs before its
	// children are tested: a short list gains nothing.
	cullMinKids = 12
)

// cullAllowed reports whether a paint may leave things out at all.
func (p *Page) cullAllowed(opts PaintOptions, runsOff bool) bool {
	if !runsOff || opts.Tags || p.paged != nil || !p.anim.idle() {
		return false
	}
	if p.media != nil && len(p.media.list) > 0 {
		return false
	}
	return true
}

// cullBand returns the vertical band, in the coordinates the children of a
// parent painted in scope cl sit in, that the nearest clip leaves visible; ok
// is false when no band can be trusted. The result is kept on the scope.
func (q *painter) cullBand(cl *scopeNode) (lo, hi float64, ok bool) {
	if cl == nil {
		return 0, q.vpH, q.vpH > 0
	}
	switch cl.bandState {
	case 1:
		return cl.bandLo, cl.bandHi, true
	case 2:
		return 0, 0, false
	}
	switch cl.kind {
	case scopeClip:
		if cl.r.H < ListMaxCoordinate/2 && cl.r.H >= 0 {
			lo, hi, ok = cl.r.Y, cl.r.Y+cl.r.H, true
		} else {
			lo, hi, ok = q.cullBand(cl.parent)
		}
	case scopeScroll:
		if lo, hi, ok = q.cullBand(cl.parent); ok {
			lo, hi = lo-cl.r.Y, hi-cl.r.Y
		}
	default:
		lo, hi, ok = q.cullBand(cl.parent)
	}
	if ok {
		cl.bandState, cl.bandLo, cl.bandHi = 1, lo, hi
	} else {
		cl.bandState = 2
	}
	return
}

// noteCull records on the scroll scopes between cl and the clip that gave
// the band that content beyond margin m was left out, so a scroll patch knows
// how far it may move them.
func (q *painter) noteCull(cl *scopeNode, m float64) {
	for s := cl; s != nil; s = s.parent {
		if s.kind == scopeScroll && (s.cullM == 0 || m < s.cullM) {
			s.cullM = m
		}
		if s.kind == scopeClip && s.r.H < ListMaxCoordinate/2 {
			return
		}
	}
}

// cullReach is how far a style's own ink can reach beyond its box.
func cullReach(st *Style) float64 {
	r := st.FontSize
	for _, sh := range st.Paint.BoxShadow {
		r = math.Max(r, math.Abs(sh.X)+math.Abs(sh.Y)+sh.Blur*2+math.Max(sh.Spread, 0))
	}
	for _, sh := range st.Paint.TextShadow {
		r = math.Max(r, math.Abs(sh.X)+math.Abs(sh.Y)+sh.Blur*2)
	}
	if o := st.Paint.Outline; o.Style != BorderNone && o.Width > 0 || o.Auto {
		r = math.Max(r, o.Width+math.Max(o.Offset, 0)+3)
	}
	if st.Paint.BorderImage != nil {
		r = math.Inf(1)
	}
	return r
}

// cullableBox reports whether a block-level fragment may be left out when it
// lies beyond the band.
func cullableBox(c *Fragment) bool {
	cb := c.Box
	if cb == nil || cb.Style == nil || c.Kind != FragBox {
		return false
	}
	st := cb.Style
	if st.Position != PositionStatic || st.Float != FloatNone || cb.Atomic || cb.OutOfFlow || cb.Kind == BoxReplaced || st.WritingMode.Vertical() {
		return false
	}
	switch st.Display {
	case DisplayTable, DisplayInlineTable, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup,
		DisplayTableCell, DisplayTableColumn, DisplayTableColumnGroup, DisplayTableCaption:
		return false
	case DisplayTableRow:
		// A row paints its own background and its cells, all inside the row's
		// extent (CSS 2.2 section 17.5.1: the cells of a row lie in it), as
		// long as no cell is positioned: a sticky or relative cell can show
		// where its row is not.
		if !tableRowCullable(c) {
			return false
		}
	}
	if cb.cd().collB != nil || cb.cd().collapsedTable || c.cd().clampSet || boxEstablishesStackingContext(cb) {
		return false
	}
	ps := &st.Paint
	if ps.Clip != nil || len(ps.Masks) > 0 || len(ps.Filter) > 0 || ps.FilterRef != "" || len(ps.Backdrop) > 0 || ps.Blend != BlendNormal || st.Opacity < 1 {
		return false
	}
	return cullReach(st) <= cullMaxReach
}

// tableRowCullable reports whether the cells of a row fragment draw inside the
// row's own box: none is positioned, transformed or reaches far with its ink.
func tableRowCullable(row *Fragment) bool {
	for _, cell := range row.Children {
		if cell.Kind != FragBox || cell.Box == nil || cell.Box.Style == nil {
			return false
		}
		cs := cell.Box.Style
		if cs.Position != PositionStatic || cs.Transform != "" || cs.WritingMode.Vertical() || cullReach(cs) > cullMaxReach ||
			boxEstablishesStackingContext(cell.Box) {
			return false
		}
	}
	return true
}

// cullableLine reports whether a line fragment may be left out, and marks the
// inline boxes in it as met, so a box that goes on in a later line does not
// look like a first piece.
func (q *painter) cullableLine(c *Fragment) bool {
	if c.Kind != FragLine {
		return false
	}
	ok := true
	stack := q.pool.getFrames()
	stack = append(stack, paintStackFrame{f: c})
	for len(stack) > 0 && ok {
		f := stack[len(stack)-1].f
		stack = stack[:len(stack)-1]
		for _, k := range f.Children {
			switch k.Kind {
			case FragText:
				if k.Box != nil && k.Box.Style != nil && cullReach(k.Box.Style) > cullMaxReach {
					ok = false
				}
			case FragInline:
				st := (*Style)(nil)
				if k.Box != nil {
					st = k.Box.Style
				}
				if st == nil || st.Position != PositionStatic || st.WritingMode.Vertical() || cullReach(st) > cullMaxReach {
					ok = false
					break
				}
				stack = append(stack, paintStackFrame{f: k})
			default:
				ok = false
			}
			if !ok {
				break
			}
		}
	}
	if ok {
		// Mark only when the line is really left out.
		stack = append(stack[:0], paintStackFrame{f: c})
		for len(stack) > 0 {
			f := stack[len(stack)-1].f
			stack = stack[:len(stack)-1]
			for _, k := range f.Children {
				if k.Kind == FragInline {
					q.seen[k.Node] = true
					stack = append(stack, paintStackFrame{f: k})
				}
			}
		}
	}
	q.pool.putFrames(stack)
	return ok
}

// culled reports whether child ch of a parent, painted with its top at top
// in the coordinates of the band lo..hi, is left out.
func (q *painter) culled(ch *Fragment, top, lo, hi, m float64) bool {
	switch ch.Kind {
	case FragBox:
		if ch.Box == nil || ch.Box.Style == nil {
			return false
		}
		if top+ch.H >= lo-m && top <= hi+m {
			return false // quick: the box itself reaches the margin
		}
		ov := fragOverflow(ch)
		y0, y1 := top+math.Min(ov.Y, 0), top+math.Max(ov.Y+ov.H, ch.H)
		if y1 >= lo-m && y0 <= hi+m {
			return false
		}
		return cullableBox(ch)
	case FragLine:
		if top+ch.H >= lo-m && top <= hi+m {
			return false
		}
		return q.cullableLine(ch)
	}
	return false
}

// cullKidsInfo says whether the children of a long block can be searched for
// the range a band reaches: they are all blocks that may be left out, lie
// in order, and draw nothing outside their own boxes, so the ones a band
// keeps are one run of the list. It is good for the layout and restyle counts
// it was made at.
type cullKidsInfo struct {
	stamp [4]int
	ok    bool
	// keep lists, in order, the children that are never left out (a scroller,
	// a positioned box); they are kept wherever they lie.
	keep []int32
}

// cullRange returns the children of p, a long parent, that lie within the
// margin m of the band lo..hi (in the coordinates children are painted in,
// where the parent's own origin is at py+dy), as the run kids[a:b], and
// ok false when the parent has to be tested child by child. It is the same
// set culled would keep: every child outside the run is culled.
func (q *painter) cullRange(p *Fragment, py, dy, lo, hi, m float64) (a, b int, keep []int32, ok bool) {
	info := q.p.cullInfo(p)
	if !info.ok {
		return 0, 0, nil, false
	}
	a, b = cullRun(p, py+dy, lo, hi, m)
	return a, b, info.keep, true
}

// cullRun is the run of p's children whose boxes reach the margin m around the
// band lo..hi, where base is the parent's origin in the band's coordinates.
func cullRun(p *Fragment, base, lo, hi, m float64) (a, b int) {
	kids := p.Children
	// First child whose bottom reaches the margin above the band.
	low, high := 0, len(kids)
	for low < high {
		mid := int(uint(low+high) >> 1)
		if base+kids[mid].Y+kids[mid].H >= lo-m {
			high = mid
		} else {
			low = mid + 1
		}
	}
	a = low
	// First child whose top lies past the margin below the band.
	low, high = a, len(kids)
	for low < high {
		mid := int(uint(low+high) >> 1)
		if base+kids[mid].Y > hi+m {
			high = mid
		} else {
			low = mid + 1
		}
	}
	return a, low
}

// cullInfo is the search information of p's children, kept for the layouts
// and restyles it was made at.
func (pg *Page) cullInfo(p *Fragment) cullKidsInfo {
	stamp := [4]int{pg.layouts, pg.paintGen, pg.editLayouts, pg.recolLayouts}
	info, have := pg.cullKids[p]
	if !have || info.stamp != stamp {
		info = searchableKids(p)
		info.stamp = stamp
		if pg.cullKids == nil || len(pg.cullKids) > 64 {
			pg.cullKids = map[*Fragment]cullKidsInfo{}
		}
		pg.cullKids[p] = info
	}
	return info
}

// searchable reports whether the children of p qualify for [painter.cullRange]:
// they lie in order, and each that can be left out draws inside its own box.
func searchableKids(p *Fragment) cullKidsInfo {
	var info cullKidsInfo
	if p.parent == nil {
		return info
	}
	prevY, prevB := math.Inf(-1), math.Inf(-1)
	for i, ch := range p.Children {
		if ch.Kind != FragBox || ch.Box == nil || ch.Box.Style == nil || ch.Y < prevY || ch.Y+ch.H < prevB {
			return cullKidsInfo{}
		}
		prevY, prevB = ch.Y, ch.Y+ch.H
		if !cullableBox(ch) {
			if len(info.keep) >= 64 {
				return cullKidsInfo{}
			}
			info.keep = append(info.keep, int32(i))
			continue
		}
		if ov := fragOverflow(ch); !clipsContent(ch) && (ov.Y < 0 || ov.Y+ov.H > ch.H) {
			return cullKidsInfo{}
		}
	}
	info.ok = true
	return info
}

// restampCarried makes the search information a layout of a block alone has
// carried over the count that layout has just raised, so that it still reads as
// current: nothing else changed the fragments it describes.
func (pg *Page) restampCarried() {
	for _, f := range pg.cullCarry {
		if info, ok := pg.cullKids[f]; ok && info.stamp == [4]int{pg.layouts, pg.paintGen, pg.editLayouts - 1, pg.recolLayouts} {
			info.stamp[2] = pg.editLayouts
			pg.cullKids[f] = info
		}
	}
	clear(pg.cullCarry)
	pg.cullCarry = pg.cullCarry[:0]
}
