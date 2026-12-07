package onerender

import (
	"math"
	"unicode/utf8"
)

// intrinsicBox returns the min-content and max-content inline sizes of a
// box's content box (CSS Sizing 3 section 4).
func (c *layoutCtx) intrinsicBox(b *Box) (min, max float64) {
	if c.isIsland(b) {
		if !b.iintr.valid || b.iintr.vw != c.vw || b.iintr.vh != c.vh || b.iintr.fl != c.frame.flow() {
			w := c.islandIntrinsic(b)
			b.iintr = islandCache{intrinsicCache{valid: true, min: w, max: w}, c.vw, c.vh, c.frame.flow()}
		}
		return b.iintr.min, b.iintr.max
	}
	if b.intr.valid {
		return b.intr.min, b.intr.max
	}
	if c.depth > c.lim.MaxBoxDepth {
		return 0, 0
	}
	c.depth++
	c.work++
	defer func() { c.depth-- }()
	switch {
	case b.Style.Contain&(ContainSize|ContainInlineSize) != 0 && !isTableBox(b):
		// Size containment sizes the box as if it had no content (CSS
		// Containment 2 section 3.1); a table keeps its own columns. The
		// content's size is contain-intrinsic-width instead (CSS Sizing 4
		// section 5.2).
		min, max = b.Style.ContainIntrinsicW, b.Style.ContainIntrinsicW
	case c.p.ctlAutoW(b) > 0:
		min, max = c.p.ctlAutoW(b), c.p.ctlAutoW(b)
		if b.Style.Width.HasPercent() {
			// Form controls are compressible replaced elements: a percentage
			// width gives them no least width (CSS Sizing 3 section 5.2.2).
			min = 0
		}
	case b.Style.IsGridContainer() && b.Kind == BoxBlock:
		min, max = c.gridIntrinsic(b)
	case isTableBox(b):
		min, max = c.tableIntrinsic(b)
	case b.Kind == BoxReplaced:
		w := c.replacedIntrinsicWidth(b)
		min, max = w, w
		if sw, _ := c.p.replacedSpecified(b, c.frame.Vertical()); sw.HasPercent() {
			min = 0
		}
	case b.Style.IsFlexContainer():
		min, max = c.flexIntrinsic(b)
	case hasInlineContent(b):
		min, max = c.inlineIntrinsic(b)
	default:
		var floatRun float64
		for _, ch := range b.Children {
			if ch.Style.Display == DisplayNone {
				continue
			}
			if ch.OutOfFlow {
				if ch.Style.Float != FloatNone {
					cmin, cmax := c.contribution(ch)
					min = math.Max(min, cmin)
					if ch.Style.Clear != ClearNone {
						// A cleared float starts a new row of floats.
						floatRun = 0
					}
					floatRun += cmax
					max = math.Max(max, floatRun)
				}
				continue
			}
			floatRun = 0
			cmin, cmax := c.contribution(ch)
			min = math.Max(min, cmin)
			max = math.Max(max, cmax)
		}
	}
	if b.Kind == BoxBlock && b.Style.isMulticol() {
		min, max = multicolIntrinsic(b.Style, min, max)
	}
	if w := c.intrinsicBarWidth(b); w > 0 {
		min += w
		max += w
	}
	b.intr = intrinsicCache{valid: true, min: min, max: max}
	return
}

// contribution is a child's min and max contribution to its container's
// intrinsic size: its margin box width, using a specified width when it has
// one (CSS Sizing 3 section 5).
func (c *layoutCtx) contribution(b *Box) (min, max float64) {
	if isTableBox(b) {
		return c.tableContribution(b)
	}
	st := b.Style
	e := edgeSetNoPercent(st)
	bp := e.bpH()
	mm := e.ml + e.mr
	mn, mx := c.intrinsicBox(b)
	if st.Width.Kind == LengthPx || st.Width.Kind == LengthCalc && !st.Width.HasPercent() {
		w := contentFromSpecified(st.Width.Resolve(0), st, bp)
		mn, mx = w, w
	} else if st.Width.Kind == LengthMinContent {
		mx = mn
	} else if st.Width.Kind == LengthMaxContent {
		mn = mx
	}
	if sw, _ := c.p.replacedSpecified(b, c.frame.Vertical()); b.Kind == BoxReplaced && sw.HasPercent() {
		mn = 0
	}
	if v, ok := c.limitSize(st.MaxWidth, 0, false, st, bp, b, true); ok {
		mn, mx = math.Min(mn, v), math.Min(mx, v)
	}
	if v, ok := c.limitSize(st.MinWidth, 0, false, st, bp, b, false); ok {
		mn, mx = math.Max(mn, v), math.Max(mx, v)
	}
	return mn + bp + mm, mx + bp + mm
}

// edgeSetNoPercent resolves margins and paddings with percentages as 0.
func edgeSetNoPercent(st *Style) edgeSet {
	return resolveEdges(st, 0)
}

// inlineIntrinsic measures an inline formatting context: the widest word
// chunk for min-content, the widest line without soft wraps for max-content.
func (c *layoutCtx) inlineIntrinsic(b *Box) (min, max float64) {
	in := inlineIn{w: 1e7, dir: b.Style.Direction, measure: true}
	defer c.p.fpool.releasePieces(c.p.fpool.markPieces())
	pa := c.buildPara(b, in, true)
	c.buildAtoms(pa)
	line := 0.0 // width of the current line (max-content)
	lineTrail := 0.0
	lineFloats := 0
	chunk := 0.0 // width of the current chunk (min-content)
	chunkTrail := 0.0
	// The indent sits before the first chunk, so the first line can never be
	// narrower than that chunk plus the indent (CSS Text 3 section 7.1;
	// browsers count it in min-content too). A percentage counts as zero
	// while sizing (CSS Sizing 3 section 5.2.1).
	firstIndent := 0.0
	if ind := b.Style.TextIndent; ind.IsLengthPercentage() && !b.Style.TextIndentHanging {
		firstIndent = math.Max(ind.Resolve(0), 0)
	}
	flushChunk := func() {
		if w := chunk - chunkTrail; w > 0 || chunk > 0 {
			if firstIndent != 0 {
				w += firstIndent
				firstIndent = 0
			}
			if w > min {
				min = w
			}
		}
		chunk, chunkTrail = 0, 0
	}
	// Hanging punctuation lies outside the line, so it does not widen the
	// box: an opening mark on the first line, and a closing mark or stop that
	// hangs even when it fits on the last (CSS Text 3 section 8.1).
	firstHang, lastText, firstLine := 0.0, -1, true
	if b.Style.HangingPunctuation&HangFirst != 0 {
		firstHang = firstHangWidth(pa, 0)
	}
	flushLine := func(last bool) {
		w := line - lineTrail
		if firstLine {
			w -= firstHang
			firstLine = false
		}
		if last && lastText >= 0 {
			if hw, always := endHang(pa.atoms, lastText, pa, true); always {
				w -= hw
			}
		}
		if w > max {
			max = w
		}
		line, lineTrail, lineFloats = 0, 0, 0
	}
	for k := range pa.atoms {
		a := &pa.atoms[k]
		switch a.kind {
		case aFloat:
			cmin, cmax := c.contribution(pa.items[a.item].box)
			if cmin > min {
				min = cmin
			}
			if pa.items[a.item].box.Style.Clear != ClearNone && lineFloats > 0 {
				// A cleared float starts a new row once floats precede it.
				flushLine(false)
			}
			lineFloats++
			// A float shares its line with the text around it (CSS 2.2
			// section 9.5).
			line += cmax
			lineTrail = 0
			continue
		case aAbs:
			continue
		}
		if a.breakBefore || a.kind == aBreak && false {
			flushChunk()
		}
		w := a.w
		if a.kind == aAtomic {
			cmin, cmax := c.contribution(pa.items[a.item].box)
			w = cmax
			if cmin > min {
				min = math.Max(min, cmin)
			}
			// the atomic's min size counts toward the chunk through w; use max for the line
			chunk += cmin
			line += cmax
			chunkTrail, lineTrail = 0, 0
			continue
		}
		prevChunkTrail, prevLineTrail := chunkTrail, lineTrail
		if st := pa.items[a.item].st; a.kind == aText && a.p != nil && st != nil && !st.NoWrap && (st.OverflowWrap == OverflowWrapAnywhere || st.WordBreak == WordBreakBreakWord) {
			// Every character boundary is a soft wrap opportunity for
			// overflow-wrap: anywhere, and for word-break: break-word, which
			// acts as it, so the widest cluster is the min-content width of
			// the atom (CSS Text 3 section 5.5).
			flushChunk()
			// Spaces that hang at the end of a line are not part of any cluster
			// that has to fit.
			end := a.e
			for end > a.s && pa.ps[end-1] == ' ' && (a.trail > 0 || a.hang > 0) {
				end--
			}
			prev := a.p.xAt(a.s)
			widest := 0.0
			for _, ct := range a.p.cuts {
				if off := int(ct.off); off > a.s && off < end {
					widest, prev = math.Max(widest, ct.x-prev), ct.x
				}
			}
			if end > a.s {
				widest = math.Max(widest, a.p.xAt(end)-prev)
			}
			min = math.Max(min, widest)
		} else {
			chunk += w
		}
		line += w
		if a.kind == aText {
			chunkTrail, lineTrail = a.trail, a.trail
			if a.hang > 0 {
				chunkTrail = a.hang
			}
			if a.hangIdeo {
				// Ideographic spaces at the end of a line hang, so they do
				// not widen the box (CSS Text 3 section 4.1.3).
				chunkTrail, lineTrail = a.hang+a.trail, a.hang+a.trail
				if a.hang+a.trail >= a.w-1e-9 {
					chunkTrail, lineTrail = chunkTrail+prevChunkTrail, lineTrail+prevLineTrail
				}
			}
			if a.allSpace {
				// Spaces after text hang with whatever hung before them; the
				// text itself stays in the width.
				chunkTrail, lineTrail = prevChunkTrail+w, prevLineTrail+w
			}
		} else if w != 0 {
			chunkTrail, lineTrail = 0, 0
		}
		if a.kind == aBreak || a.kind == aText && a.e > a.s && pa.ps[a.e-1] == '\n' && pa.brk[a.e]&2 != 0 {
			flushChunk()
			flushLine(false)
		}
		if a.kind == aText && a.e > a.s {
			lastText = k
		}
	}
	flushChunk()
	flushLine(true)
	// text-indent adds to the first line of max-content
	// A percentage in the indent counts as zero while sizing (CSS Sizing 3
	// section 5.2.1).
	if ind := b.Style.TextIndent; ind.IsLengthPercentage() {
		if v := ind.Resolve(0); v != 0 {
			max = math.Max(max+v, 0)
		}
	}
	return
}

var _ = utf8.RuneError

// intrinsicBarWidth is the room a scroll container's vertical scrollbar and
// gutters add to its intrinsic inline sizes.
func (c *layoutCtx) intrinsicBarWidth(b *Box) float64 {
	if c.p.opts.Scrollbars != ScrollbarsClassic || b.ovProp {
		return 0
	}
	st := b.Style
	bars := barSet{v: st.OverflowY == OverflowScroll || st.OverflowY == OverflowAuto && b.bars.v}
	rm := barRoomFor(st, st.OverflowY, bars, c.p.opts.Scrollbars)
	return rm.l + rm.r
}

// multicolIntrinsic turns the intrinsic sizes of a multi-column container's
// content into the container's: its max-content holds every column side by
// side, and no column is narrower than column-width (CSS Multi-column 1
// section 3.4).
func multicolIntrinsic(st *Style, min, max float64) (float64, float64) {
	gap := st.FontSize
	if st.ColumnGap.Kind != LengthAuto {
		gap = math.Max(0, st.ColumnGap.Resolve(0))
	}
	if st.ColumnWidthSet {
		min = math.Max(min, st.ColumnWidth)
		max = math.Max(max, st.ColumnWidth)
	}
	if st.ColumnCount > 1 {
		n := float64(min64i(st.ColumnCount, maxColumns))
		max = n*max + (n-1)*gap
	}
	return min, math.Max(min, max)
}

func min64i(a, b int) int {
	if a < b {
		return a
	}
	return b
}
