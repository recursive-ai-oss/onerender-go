package onerender

import (
	"cmp"
	"math"
	"slices"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
)

// paintText paints one text fragment: text shadows, underlines and
// overlines, the glyph runs, then line-through (CSS Text Decoration 3
// section 2: underlines and overlines paint below the text, line-through
// above it).
func (q *painter) paintText(op *paintOp) {
	if f := op.f; f.Box != nil && f.Box.Style.WritingMode.Vertical() && len(f.Runs) > 0 && f.Node != NoNode {
		q.paintVerticalText(op)
		return
	}
	q.paintTextLine(op)
}

// paintTextLine paints a text fragment whose lines run left to right.
func (q *painter) paintTextLine(op *paintOp) {
	f := op.f
	if f.Box == nil {
		return
	}
	if len(f.Runs) == 0 {
		// An empty line of a textarea has no glyphs, but its line break can be
		// selected.
		if f.Node != NoNode && q.p.tree.nodes[f.Node].synth && !skipVisible(f.Box.Style) {
			q.l.SetNode(f.Node)
			q.paintFieldSelection(op, f.Node)
		}
		return
	}
	st := f.Box.Style
	if skipVisible(st) {
		return
	}
	mst := st
	if f.cd().textSt != nil {
		mst = f.cd().textSt
	}
	met := q.p.fonts.resolve(mst).metrics(mst.FontSize)
	base := op.y + met.ascent
	l := q.l
	node := f.Node
	if node == NoNode {
		return
	}
	l.SetNode(node)
	drawBase := base
	if q.p.tree.nodes[node].synth {
		// Browsers draw the baseline of horizontal text on a whole device
		// pixel. A control's inner text sits where its box is centred, often
		// at a fraction (a time field's at 12.4 px), so the glyph rows would
		// otherwise blur across two pixel rows.
		drawBase = q.snap(base)
	} else if !turnedFrame(st) {
		// The same holds for text in the document: lines that baseline
		// alignment or fractional margins leave at a fraction draw the same
		// rows as lines at the nearest whole pixel. A font whose glyph boxes
		// tile its em keeps fractional metrics, and its baseline is measured
		// from the rounded ascent.
		ra := math.Round(float64(met.ascent*q.dpr)) / q.dpr
		if ra == met.ascent || onlyPrimaryFace(f, q.p.fonts.resolve(mst)) {
			drawBase = q.snap(op.y+ra) - (ra - met.ascent)
		}
	}
	if q.p.tree.nodes[node].synth {
		q.paintPreedit(op, node, st.Color)
	} else if q.p.docComposing() {
		q.paintHostPreedit(op, node, st.Color)
	}
	selSpans := q.paintSelection(op, node)
	if found := q.paintFind(op, node); len(found) > 0 {
		selSpans = findOverSelection(selSpans, found)
	}
	spell := q.paintSpelling(op, node, base, met)
	decos := q.decorationsOf(f.Box)
	for _, d := range decos {
		q.paintDecoLines(node, d, op, base, met, false)
	}
	seq := int(q.seq[node])
	q.seq[node]++
	cut, hasCut := q.ellipsisCut(f)
	if hasCut && cut.hide {
		return
	}
	if hasCut {
		spell = nil // a cut line keeps one colour; the stretches are not mapped through the cut
	}
	selPass := false
	emit := func(shadow int, col Color, dx, dy, blur float64) {
		pen := op.x + dx
		room := math.Inf(1)
		if hasCut {
			room = cut.room
		}
		skip, skipW := 0.0, 0.0
		if hasCut && cut.rtl {
			skip = cut.skip
		}
		for ri, r := range f.Runs {
			if len(r.Glyphs) == 0 {
				continue
			}
			used := 0.0
			n, lo := len(r.Glyphs), 0
			if hasCut {
				// A right-to-left line hides the characters its string covers
				// at the start of the fragment.
				for lo < len(r.Glyphs) && skip > 1e-6 {
					skip -= r.Advances[lo]
					skipW += r.Advances[lo]
					pen += r.Advances[lo]
					lo++
				}
				n = lo
				for n < len(r.Glyphs) && used+r.Advances[n] <= room+1e-6 {
					used += r.Advances[n]
					n++
				}
				if n < len(r.Glyphs) && n > lo && len(r.Clusters) == len(r.Glyphs) {
					// Whole characters are hidden for the string, never part
					// of one (CSS Overflow 4 section 3.3: a grapheme cluster).
					if m := graphemeStart(f.Text, r.Clusters, lo, n); m < n {
						for ; n > m; n-- {
							used -= r.Advances[n-1]
						}
					}
				}
				room -= used
				if n == lo {
					continue
				}
			}
			r := r
			if n < len(r.Glyphs) || lo > 0 {
				// the line ends inside this run: the ellipsis follows the glyphs kept
				t := *r
				t.Glyphs, t.Advances, t.Clusters = r.Glyphs[lo:n], r.Advances[lo:n], r.Clusters[lo:n]
				if r.OffsetX != nil {
					t.OffsetX, t.OffsetY = r.OffsetX[lo:n], r.OffsetY[lo:n]
				}
				r = &t
			}
			xs, cl := q.pool.glyphBufs(len(r.Glyphs))
			runText, runLo := f.runSource(f.Runs[ri])
			var ys []float64
			if r.OffsetY != nil {
				ys = r.OffsetY
			}
			x := 0.0
			squeeze := r.tcy > 0 && r.tcy < 1
			for i := range r.Glyphs {
				if squeeze {
					xs[i] = x / r.tcy
				} else {
					xs[i] = x
				}
				if r.OffsetX != nil {
					xs[i] += r.OffsetX[i]
				}
				x += r.Advances[i]
				cl[i] = int32(r.Clusters[i] - runLo)
			}
			part := partText
			if shadow > 0 {
				part = partTextShadow
			}
			if selPass {
				part = partSelText
			}
			sb, ss := r.Face.synthesis(st)
			drawFace := q.p.runFace(r.Face, mst)
			if r.upright && r.tcy == 0 {
				// Upright characters are turned back one by one, each about
				// the centre of its own cell along the line, and centred in
				// the cell whatever its horizontal advance (CSS Writing Modes
				// 4 section 5.1).
				cy := base + dy - (met.ascent-met.descent)/2
				k := r.Face.scale(r.Size)
				// A glyph of a face other than the line's primary one is centred
				// by its own face's ascent and descent: its em box lies on the
				// central baseline of the line, whatever the primary face's
				// metrics put there (observed in browsers).
				gdx := q.uprightFaceShift(r, st, met)
				if ss != 0 {
					// Synthetic italic in upright text leans along the line: the
					// run is sheared vertically about its centre line (css-fonts
					// issue 2869). Seen from one turned frame the cells line up
					// down the line, so the run is a single path and abutting
					// cells leave no seams.
					n := len(r.Glyphs)
					gx, gyv := make([]float64, n), make([]float64, n)
					var cx0, w0 float64
					for i := 0; i < n; i++ {
						cell := r.Advances[i] - st.LetterSpacing
						ci := pen + xs[i] + cell/2
						wi := cell
						if r.Face.Face != nil {
							if a := float64(r.Face.Face.Advance(onefont.GlyphID(r.Glyphs[i]))) * k; a > 0 {
								wi = a
							}
						}
						if i == 0 {
							cx0, w0 = ci, wi
						}
						gx[i] = (w0 - wi) / 2
						gyv[i] = ci - cx0
						if ys != nil {
							gyv[i] += ys[i]
						}
					}
					id := 1<<22 + (seq*8+ri)*1024*2 + shadow
					turnedG := l.PushTransform(q.uid(node, partTextTurn, id), uprightMatrix(cx0, cy)) == nil
					skewed := l.PushTransform(q.uid(node, partTextTurn, id+1<<21), Matrix{1, ss, 0, 1, 0, -ss * cx0}) == nil
					l.DrawGlyphRun(q.uid(node, part, id), GlyphRunSpec{
						Face: drawFace, Size: r.Face.drawSize(r.Size), Origin: [2]float64{cx0 - w0/2 + gdx, base + dy}, Color: col,
						Glyphs: r.Glyphs, X: gx, Y: gyv, Clusters: cl, Text: runText, RTL: r.RTL, Blur: blur, Shadow: shadow > 0, SynthBold: sb, SynthSlant: 0,
						Bounds: Rect{cx0 - w0/2 + gdx, base + dy - met.ascent, w0, met.ascent + met.descent + gyv[n-1]},
					})
					if skewed {
						_ = l.PopTransform()
					}
					if turnedG {
						_ = l.PopTransform()
					}
					pen += x
					continue
				}
				for i := range r.Glyphs {
					cell := r.Advances[i]
					cell -= st.LetterSpacing
					cx := pen + xs[i] + cell/2
					w := cell
					if r.Face.Face != nil {
						if a := float64(r.Face.Face.Advance(onefont.GlyphID(r.Glyphs[i]))) * k; a > 0 {
							w = a
						}
					}
					id := 1<<22 + ((seq*8+ri)*512+i%512)*2 + shadow
					turnedG := l.PushTransform(q.uid(node, partTextTurn, id), uprightMatrix(cx, cy)) == nil
					var gy []float64
					if ys != nil {
						gy = ys[i : i+1]
					}
					l.DrawGlyphRun(q.uid(node, part, id), GlyphRunSpec{
						Face: drawFace, Size: r.Face.drawSize(r.Size), Origin: [2]float64{cx - w/2 + gdx, base + dy}, Color: col,
						Glyphs: r.Glyphs[i : i+1], X: []float64{0}, Y: gy, Clusters: cl[i : i+1], Text: runText, RTL: r.RTL, Blur: blur, Shadow: shadow > 0, SynthBold: sb, SynthSlant: ss,
						Bounds: Rect{cx - w/2 + gdx, base + dy - met.ascent, w, met.ascent + met.descent},
					})
					if turnedG {
						_ = l.PopTransform()
					}
				}
				pen += x
				continue
			}
			turned := false
			if r.upright {
				// An upright run of a vertical line is turned back about the
				// centre of its em box (CSS Writing Modes 4 section 5.1).
				turned = l.PushTransform(q.uid(node, partTextTurn, 1000+seq*8+ri+shadow*2048), uprightMatrix(pen+x/2, base+dy-(met.ascent-met.descent)/2)) == nil
			}
			squeezed := false
			bw := x
			if squeeze {
				bw = x / r.tcy
				// A combined cell wider than one em is drawn compressed
				// along the line, about the start of the cell (CSS Writing
				// Modes 4 section 9.1.3).
				squeezed = l.PushTransform(q.uid(node, partTextTurn, 1<<20+seq*8+ri+shadow*2048), Matrix{r.tcy, 0, 0, 1, pen - pen*r.tcy, 0}) == nil
			}
			l.DrawGlyphRun(q.uid(node, part, seq*8+ri+shadow*2048), GlyphRunSpec{
				Face: drawFace, Size: r.Face.drawSize(r.Size), Origin: [2]float64{pen, drawBase + dy}, Color: col,
				Glyphs: r.Glyphs, X: xs, Y: ys, Clusters: cl, Text: runText, RTL: r.RTL, Blur: blur, Shadow: shadow > 0, SynthBold: sb, SynthSlant: ss,
				Bounds: Rect{pen, base + dy - met.ascent, bw, met.ascent + met.descent},
			})
			if squeezed {
				_ = l.PopTransform()
			}
			if turned {
				_ = l.PopTransform()
			}
			pen += x
		}
		if hasCut && cut.ell != nil {
			// The ellipsis takes its baseline and colour from the block
			// container, not from the inline box it replaces text of (CSS
			// Overflow 4 section 3.3).
			ebase, ecol, emet := base, col, met
			ells := cut.ell
			est := st
			if line, off := lineAbove(f); line != nil && line.parent != nil && line.parent.Box != nil {
				cst := line.parent.Box.Style
				est = cst
				emet = q.p.fonts.resolve(cst).metrics(cst.FontSize)
				if skipVisible(cst) {
					// The string takes the container's visibility, not that of
					// the text it replaces.
					ells = nil
				}
				if !q.vcutSet {
					// In a vertical line the fragment is painted in a turned
					// frame where the ellipsis keeps the text's own baseline.
					ebase = op.y - off + line.baseline
				}
				if shadow == 0 {
					ecol = cst.Color
					if f.cd().hasTextColor && f.Box.Style.Color == cst.Color {
						// The first line of the block is styled by ::first-line,
						// ellipsis included.
						ecol = f.cd().textColor
					}
				}
			}
			part := partText
			if shadow > 0 {
				part = partTextShadow
			}
			epen := pen
			if cut.rtl {
				// Right against the characters kept.
				epen = op.x + dx + skipW - ellWidth(cut.ell)
			}
			for k, er := range ells {
				run := er.run
				xs, cl := q.pool.glyphBufs(len(run.Glyphs))
				w := 0.0
				for i := range run.Glyphs {
					xs[i] = w
					w += run.Advances[i]
					cl[i] = int32(run.Clusters[i])
				}
				id := seq*8 + 7 + shadow*2048
				if k > 0 {
					id = 1<<26 + (seq*64+k)*4096 + shadow
				}
				l.DrawGlyphRun(q.uid(node, part, id), GlyphRunSpec{
					Face: q.p.runFace(run.Face, est), Size: run.Face.drawSize(run.Size), Origin: [2]float64{epen, ebase + dy}, Color: ecol,
					Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: er.text, RTL: run.RTL, Blur: blur,
					Bounds: Rect{epen, ebase + dy - emet.ascent, w, emet.ascent + emet.descent},
				})
				epen += w
			}
		}
	}
	textColor := st.Color
	if st.HasTextFill {
		// -webkit-text-fill-color paints the glyphs in place of color.
		textColor = st.TextFill
	}
	if f.cd().hasTextColor {
		textColor = f.cd().textColor
	}
	// pass paints the shadows and then the glyphs of the fragment, each
	// shadow offset shifted into the clip so that it follows its glyphs.
	clipN, seq0 := 0, seq
	pass := func(sh []ShadowSpec, col Color, lo, hi float64) {
		clipped := !(math.IsInf(lo, -1) && math.IsInf(hi, 1))
		draw := func(shadow int, c Color, dx, dy, blur float64) {
			if !clipped {
				emit(shadow, c, dx, dy, blur)
				return
			}
			clipN++
			seq = seq0 + clipN*4096 // each clipped pass is its own item
			const big = 1e6
			x0, x1 := math.Max(lo+dx, -big), math.Min(hi+dx, big)
			r := Rect{op.x + x0, base - big/2, x1 - x0, big}
			if l.PushClipRect(q.uid(node, partSpellClip, clipN), r) == nil {
				emit(shadow, c, dx, dy, blur)
				_ = l.PopClip()
			}
			seq = seq0
		}
		for i := len(sh) - 1; i >= 0; i-- {
			dx, dy := sh[i].X, sh[i].Y
			if q.vcutSet && st.WritingMode.Vertical() {
				// Shadow offsets are physical: the turned frame of a vertical line
				// takes them back through the turn (CSS Text Decoration 3 section
				// 4.2).
				if st.WritingMode.flow() == flowSLR {
					dx, dy = -dy, dx
				} else {
					dx, dy = dy, -dx
				}
			}
			draw(i+1, sh[i].Color, dx, dy, sh[i].Blur)
		}
		draw(0, col, 0, 0, 0)
	}
	if len(spell) == 0 {
		prev := math.Inf(-1)
		if len(st.Paint.TextShadow) == 0 && !hasCut {
			// Selected glyphs are drawn in the highlight text colour only: the
			// glyphs in the text's own colour stop where the highlight begins,
			// so their edges leave no dark fringe under the highlighted ones
			// (observed in browsers).
			for _, sp := range selSpans {
				if sp.fg == textColor {
					continue
				}
				lo, hi := sp.r.X-op.x, sp.r.X+sp.r.W-op.x
				if lo > prev {
					pass(nil, textColor, prev, lo)
				}
				prev = math.Max(prev, hi)
			}
		}
		pass(st.Paint.TextShadow, textColor, prev, math.Inf(1))
	} else {
		// The marked stretches take the rule's colour and shadows where it
		// declares them; the text between them keeps its own.
		prev := math.Inf(-1)
		for _, sp := range spell {
			if sp.lo > prev {
				pass(st.Paint.TextShadow, textColor, prev, sp.lo)
			}
			sh, col := st.Paint.TextShadow, textColor
			if sp.st.hasShadow {
				sh = sp.st.shadow
			}
			if sp.st.hasColor {
				col = sp.st.color
			}
			pass(sh, col, sp.lo, sp.hi)
			prev = sp.hi
		}
		pass(st.Paint.TextShadow, textColor, prev, math.Inf(1))
	}
	if len(selSpans) > 0 && !hasCut {
		// The selected glyphs again in the highlight text colour, clipped to
		// the highlight.
		selPass = true
		for i, sp := range selSpans {
			if sp.fg == textColor {
				continue
			}
			if l.PushClipRect(q.uid(node, partSelClip, i), sp.r) == nil {
				emit(0, sp.fg, 0, 0, 0)
				_ = l.PopClip()
			}
		}
		selPass = false
	}
	emphLo, emphHi := 0.0, math.Inf(1)
	if hasCut {
		if cut.rtl {
			emphLo = cut.skip
		} else {
			emphHi = cut.room
		}
	}
	if st.Emph.Mark != "" && !(hasCut && cut.hide) {
		q.paintEmphasis(op, base, met, textColor, emphLo, emphHi)
	}
	for _, d := range decos {
		q.paintDecoLines(node, d, op, base, met, true)
	}
}

// sameDeco reports whether two decorations are equal; an automatic offset is
// NaN, which never equals itself, so it is compared apart.
func sameDeco(a, b *DecorationSpec) bool {
	if a.Lines == 0 || math.IsNaN(a.Offset) != math.IsNaN(b.Offset) {
		return false
	}
	x, y := *a, *b
	x.Offset, y.Offset = 0, 0
	if !math.IsNaN(a.Offset) {
		x.Offset, y.Offset = a.Offset, b.Offset
	}
	return x == y
}

type decoRef struct {
	node NodeID
	box  *Box
	spec *DecorationSpec
}

// decorationsOf collects the decorations that apply to text in a box: those
// of the box and of every ancestor up to the block container that sets them
// (text-decoration propagates to in-flow inline descendants).
func (q *painter) decorationsOf(b *Box) []decoRef {
	out := q.pool.decos[:0]
	for a := b; a != nil; a = a.Parent {
		// A text box carries a copy of its parent's decoration: the parent
		// is the decorating box and draws the line once.
		copied := a.Kind == BoxText && a.Parent != nil && a.Parent.Style != nil && a.Parent.Style.Paint.Deco.Lines != 0
		if a.Kind == BoxText && !copied && a.Style != nil {
			// Text under an anonymous box that a block inside the decorating
			// inline made carries the same copy; the decorating ancestor draws.
			for u, depth := a.Parent, 0; u != nil && depth < 4096 && !copied; u, depth = u.Parent, depth+1 {
				copied = u.Style != nil && sameDeco(&u.Style.Paint.Deco, &a.Style.Paint.Deco)
			}
		}
		if a.Style != nil && a.Style.Paint.Deco.Lines != 0 && !copied {
			// An inline box split around a block is several boxes of one
			// element: its decoration is drawn once for the text, by the
			// nearest of them.
			dup := false
			for _, o := range out {
				if o.node == a.Node && a.Node != NoNode {
					dup = true
				}
			}
			if !dup {
				out = append(out, decoRef{a.Node, a, &a.Style.Paint.Deco})
			}
		}
		// CSS Text Decoration 3 section 2: a decoration reaches the in-flow
		// block children of the decorating box too (its EXAMPLE 1); floats,
		// absolutely positioned boxes and atomic inlines are left out.
		if a.Atomic || a.OutOfFlow {
			break
		}
		// A block inside an inline box is a block child of that inline, so
		// the inline's decoration reaches its text too (CSS 2.2 section
		// 9.2.1.1 splits the inline around the block; the decorating box
		// stays the inline element).
		if a.Kind == BoxBlock && len(a.cd().around) > 0 {
			for k := len(a.cd().around) - 1; k >= 0; k-- {
				n := a.cd().around[k]
				st := q.p.tree.nodes[n].style
				if st == nil || st.Paint.Deco.Lines == 0 {
					continue
				}
				dup := false
				for _, o := range out {
					if o.node == n {
						dup = true
					}
				}
				if !dup {
					out = append(out, decoRef{n, a, &st.Paint.Deco})
				}
			}
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	q.pool.decos = out
	return out
}

// decoFontSize is the font size that decoration offsets and thickness
// follow for the text of box b.
func decoFontSize(b *Box) float64 {
	if b.cd().decoSize > 0 {
		return b.cd().decoSize
	}
	return b.Style.FontSize
}

// decoFontSizeFor is the font size the decoration of box d follows for the
// text of box b: the decorating box's own, so that the line is uniform across
// the descendants that set other sizes (CSS Text Decoration 3 section 2.2).
// The text of an initial letter keeps the size it is given.
func decoFontSizeFor(b, d *Box) float64 {
	if b.cd().decoSize > 0 || d == nil {
		return decoFontSize(b)
	}
	if d.Kind != BoxInline {
		// A decoration that reached the text through in-flow block
		// children belongs, for its metrics, to the block that holds the
		// text's lines (section 2's EXAMPLE 1).
		cb := b.Parent
		for depth := 0; cb != nil && (cb.Kind == BoxInline || cb.Kind == BoxText) && depth < 4096; depth++ {
			cb = cb.Parent
		}
		if cb != nil && cb != d {
			return decoFontSize(cb)
		}
	}
	return decoFontSize(d)
}

// decoShift is how far the baseline of the text of f lies below the baseline
// of the box d belongs to: the baseline of its line when that box is a block
// container, its own when it is an inline box. A decoration is drawn along
// that baseline whatever vertical-align the boxes between them have (CSS 2.2
// section 16.3.1: the lines of all the descendants are at the same position).
func (q *painter) decoShift(f *Fragment, d decoRef, textAscent float64) float64 {
	if d.box == nil || f.Box == nil || f.Box.Style.WritingMode.Vertical() || d.box.Style.WritingMode.Vertical() {
		return 0
	}
	rel := textAscent
	for c, depth := f, 0; c != nil && depth < 4096; c, depth = c.parent, depth+1 {
		switch {
		case c.Kind == FragLine:
			if d.box.Style.Display.IsInlineLevel() {
				return 0
			}
			return rel - c.baseline
		case c.Kind == FragInline && c.Box == d.box:
			st := d.box.Style
			m := q.p.fonts.resolve(st).metrics(st.FontSize)
			return rel - (st.BorderWidth[EdgeTop] + st.Padding[EdgeTop].Resolve(0) + m.ascent)
		}
		rel += c.Y
	}
	return 0
}

func (q *painter) paintDecoLines(owner NodeID, d decoRef, op *paintOp, base float64, met fontMetrics, over bool) {
	s := d.spec
	if owner == NoNode {
		return
	}
	// The lines follow the decorating box's baseline; the glyphs keep theirs.
	shift := q.decoShift(op.f, d, met.ascent)
	lbase, ly := base-shift, op.y-shift
	if s.FromFont && decoFontSizeFor(op.f.Box, d.box) <= 0 {
		// The font's recommended thickness scales with the size, so text of
		// size zero has a line of no thickness.
		return
	}
	thick := s.Thickness
	if ut := q.fromFontThickness(d, met); s.FromFont && ut > 0 {
		// from-font takes the thickness the font file recommends (CSS Text
		// Decoration 3 section 2.2); it scales with the font's size-adjust
		// and follows the design a variable font is set at.
		thick = math.Round(ut*q.dpr) / q.dpr
	} else if thick <= 0 {
		// text-decoration-thickness: auto (CSS Text Decoration 3 section 2.2)
		// is left to the UA; observed in browsers, it is a tenth of the font
		// size cut to whole device pixels, and one pixel at least.
		thick = math.Floor(decoFontSizeFor(op.f.Box, d.box)/10*q.dpr) / q.dpr
	} else {
		thick = math.Round(thick*q.dpr) / q.dpr
	}
	thick = math.Max(thick, 1/q.dpr)
	col := s.Color
	if col.A <= 0 {
		return
	}
	x0, w := op.x, op.f.W
	// text-decoration-inset moves the ends of the line of the decorating box
	// (CSS Text Decoration 4 section 2.9.1); lo and hi bound what is drawn.
	lo, hi := q.decoInset(op, d, x0, w, thick)
	lo, hi, gaps := q.skipSpaces(op, d, lo, hi)
	if hi <= lo {
		return
	}
	// A wavy line keeps one phase along the decorating box (CSS Text
	// Decoration 4 section 3.1): the wave is measured from where that box
	// starts on its line, not from each piece of text.
	origin := q.decoOriginX(op, d)
	// The end that text-decoration-inset moved stays where the inset puts it,
	// antialiased, when the text it trims is right to left; in left-to-right
	// text it snaps to a device pixel like any box edge (both observed in
	// browsers).
	insetR := hi < x0+w && fragmentHasRTL(op.f)
	emit := func(kind uint8, a, b, top float64) {
		a, b = math.Max(a, lo), math.Min(b, hi)
		for _, g := range gaps {
			// The spaces text-decoration-skip-spaces leaves bare cut the line.
			if g[1] <= a || g[0] >= b {
				continue
			}
			if g[0] > a {
				q.decoLine(owner, s, kind, a, top, g[0]-a, thick, col, a-origin, false)
			}
			a = g[1]
		}
		if b > a {
			q.decoLine(owner, s, kind, a, top, b-a, thick, col, a-origin, insetR && b == hi)
		}
	}
	// text-decoration-skip-ink is inherited and describes the text the line
	// crosses, so the text's own box says whether to skip, not the box the
	// decoration came from (CSS Text Decoration 4 section 3.5; a ::marker's
	// own value counts under a list's underline).
	skip := s.SkipInk
	if op.f.Box != nil && op.f.Box.Style != nil {
		skip = op.f.Box.Style.Paint.Deco.SkipInk
	}
	line := func(kind uint8, top float64) {
		// A line carried to another box's baseline does not sit beside this
		// text's ink to skip it.
		if skip == SkipInkNone || s.Wavy || kind == 3 || shift != 0 {
			emit(kind, lo, hi, top)
			return
		}
		if lo < x0 {
			emit(kind, lo, x0, top)
		}
		if hi > x0+w {
			emit(kind, x0+w, hi, top)
		}
		// Underlines and overlines leave gaps around glyph ink (CSS Text
		// Decoration 4 section 3.4).
		ext := thick
		if s.Style == BorderDouble {
			ext = 3 * thick
		}
		spans := q.inkSpans(op.f, base, top, top+ext, inkPad(thick))
		at := 0.0
		for _, sp := range spans {
			if sp[0] > at+1e-6 {
				emit(kind, x0+at, x0+math.Min(sp[0], w), top)
			}
			at = math.Max(at, sp[1])
			if at >= w {
				return
			}
		}
		emit(kind, x0+at, x0+w, top)
	}
	// In vertical text left and right set which side the underline is on, and
	// the line is aligned to that edge of the text as for under; an overline
	// that would share the side with it swaps to the other (CSS Text
	// Decoration 4 section 2.7). The side an underline takes by default
	// follows the language (the UA style sheet of that section: Japanese,
	// Korean and Mongolian right, Chinese left).
	side := decoUnderSide(d)
	if side == 1 && d.spec.UnderSide == 0 && decoLangSide(d) == 0 && fragmentHasUpright(op.f) {
		// Upright text with no language side keeps its automatic underline
		// where the line is drawn for horizontal text; only sideways text
		// takes the left side beside the em box.
		side = 0
	}
	// For upright text with no language that sets a side, the left of vertical
	// text is its natural under side: an underline asked for there keeps the usual place
	// beside the baseline, and an overline sent there by right takes the
	// underline's place (observed in browsers).
	naturalUnder := side != 0 && d.spec.UnderSide != 0 && decoLangSide(d) == 0 && fragmentHasUpright(op.f)
	if naturalUnder && side == 1 {
		side = 0
	}
	if side != 0 {
		belowIsLeft := op.f.Box.Style.WritingMode.flow() != flowSLR
		underBelow := (side == 1) == belowIsLeft
		off := s.Offset
		if math.IsNaN(off) {
			off = 0
			if d.spec.UnderSide == 0 && decoLangSide(d) == 0 {
				// With no language side the automatic offset leaves one
				// device pixel between the em box and the line (observed in
				// browsers).
				off = 1 / q.dpr
			}
		}
		// The edges are those of the em box, which sits on the central
		// baseline, not of the content area of the font the line is
		// measured with: text in another font keeps the same edges.
		em := decoFontSizeFor(op.f.Box, d.box)
		centre := lbase - (met.ascent-met.descent)/2
		underEdge, overEdge := centre+em/2, centre-em/2
		if !over {
			if s.Lines&DecoUnderline != 0 {
				if underBelow {
					line(1, underEdge+off)
				} else {
					line(1, overEdge-thick-off)
				}
			}
			if s.Lines&DecoOverline != 0 {
				if underBelow {
					line(2, overEdge-thick)
				} else if naturalUnder {
					line(2, math.Floor(lbase)+math.Round(decoFontSizeFor(op.f.Box, d.box)/14))
				} else {
					line(2, underEdge)
				}
			}
			return
		}
	}
	if !over {
		if s.Lines&DecoUnderline != 0 {
			if !math.IsNaN(s.Offset) {
				line(1, math.Floor(lbase)+s.Offset)
			} else if s.Under {
				// under: below the font's descent, observed in browsers to
				// leave half the line's thickness beyond it
				line(1, math.Floor(lbase)+met.descent+thick/2)
			} else {
				// observed in browsers: the underline sits about size/14 below the baseline
				line(1, math.Floor(lbase)+math.Round(decoFontSizeFor(op.f.Box, d.box)/14))
			}
		}
		if s.Lines&DecoOverline != 0 {
			// observed in browsers: the overline sits just above the top of the
			// font's ascent, its whole thickness outside it
			top := ly
			if d.box != nil && d.box != op.f.Box && !d.box.Style.WritingMode.Vertical() && !op.f.Box.Style.WritingMode.Vertical() {
				// The lines of all the descendants sit where the decorating
				// box's own would: above the ascent of its font, not of the
				// text's (CSS 2.2 section 16.3.1).
				st := d.box.Style
				top = lbase - q.p.fonts.resolve(st).metrics(st.FontSize).ascent
			}
			line(2, math.Floor(top)-thick)
		}
		return
	}
	if s.Lines&DecoLineThrough != 0 {
		line(3, math.Floor(lbase)-op.f.Box.Style.FontSize*0.3-thick/2)
	}
}

// inkPad is how far a skip-ink gap reaches beyond the ink: one and a half
// thicknesses matches what browsers draw for ordinary text sizes, but the gap
// stays a small distance and does not keep growing with a very thick line
// (CSS Text Decoration 4 section 3.4; the cap is observed in browsers).
func inkPad(thick float64) float64 { return math.Min(thick*1.5, 10) }

// decoOriginX is the x at which the decorating box d starts on the line that
// holds the text of op: the start of its inline box there, or of the line for
// a block container.
func (q *painter) decoOriginX(op *paintOp, d decoRef) float64 {
	x := op.x
	for c, depth := op.f, 0; c != nil && depth < 4096; c, depth = c.parent, depth+1 {
		if c.Kind == FragLine || (c.Kind == FragInline && c.Box == d.box) {
			return x
		}
		x -= c.X
	}
	return op.x
}

// decoLine draws one piece of a decoration line. phase is the distance of x
// from the start of the decorating box on its line, which a wavy line
// continues its wave through.
func (q *painter) decoLine(owner NodeID, s *DecorationSpec, kind uint8, x, top, w, thick float64, col Color, phase float64, freeR bool) {
	l := q.l
	part := partDeco + int(kind)
	n := 0
	fill := func(r Rect) {
		l0, r0 := r.X, r.X+r.W
		r = q.snapRect(r.X, r.Y, r.W, r.H)
		// Both ends snap from their own positions, so pieces that meet at
		// one point join without a gap.
		x0, x1 := q.snap(layoutUnit(l0, q.dpr)), q.snap(layoutUnit(r0, q.dpr))
		if r0 > l0 && x1 <= x0 {
			x1 = x0 + 1/q.dpr
		}
		r.X, r.W = x0, x1-x0
		if freeR && r0 >= x+w-1e-9 && r0 <= x+w+1e-9 {
			r.W = layoutUnit(r0, q.dpr) - r.X
		}
		if r.W > 0 && r.H > 0 {
			l.FillRect(q.uid(owner, part, n), r, SolidPaint(col))
			n++
		}
	}
	switch {
	case s.Wavy:
		var pb PathBuilder
		step := math.Max(thick*2, 2)
		amp := thick * 1.75 // observed in browsers: a wavy line is about 4.5 thicknesses tall
		// Start on the crest or trough the box's wave has reached at x, and
		// clip to the piece so neighbouring pieces join without a seam.
		x0 := x - math.Mod(math.Max(phase, 0), 2*step)
		pb.MoveTo(x0, top+amp)
		up := true
		cnt := 0
		for px := x0; px < x+w && cnt < 4096; px += step {
			y := top
			if !up {
				y = top + 2*amp
			}
			pb.QuadTo(px+step/2, y, math.Min(px+step, x+w), top+amp)
			up = !up
			cnt++
		}
		// stroke the wave as a thin closed band
		b := pb.P
		var band PathBuilder
		band.MoveTo(b.Coords[0], b.Coords[1])
		for i := 0; i < len(b.Verbs)-1; i++ {
			c := b.Coords[2+4*i : 6+4*i]
			band.QuadTo(c[0], c[1], c[2], c[3])
		}
		if nc := len(b.Coords); nc >= 6 {
			// The band is as thick at its end as along it.
			band.LineTo(b.Coords[nc-2], b.Coords[nc-1]+thick)
		}
		for i := len(b.Verbs) - 2; i >= 0; i-- {
			c := b.Coords[2+4*i : 6+4*i]
			var sx, sy float64
			if i == 0 {
				sx, sy = b.Coords[0], b.Coords[1]
			} else {
				sx, sy = b.Coords[2+4*(i-1)+2], b.Coords[2+4*(i-1)+3]
			}
			band.QuadTo(c[0], c[1]+thick, sx, sy+thick)
		}
		band.Close()
		if x0 == x {
			l.FillPath(q.uid(owner, part, n), band.P, FillNonZero, SolidPaint(col))
			break
		}
		if l.PushClipRect(q.uid(owner, part, n+1), Rect{x, top - 1, w, 2*amp + thick + 2}) == nil {
			l.FillPath(q.uid(owner, part, n), band.P, FillNonZero, SolidPaint(col))
			l.PopClip()
		}
	case s.Style == BorderDouble:
		fill(Rect{x, top, w, thick})
		fill(Rect{x, top + 2*thick, w, thick})
	case s.Style == BorderDotted || s.Style == BorderDashed:
		on, off := thick, thick
		if s.Style == BorderDashed {
			on, off = 3*thick, thick
		}
		cnt := 0
		if s.Style == BorderDotted {
			// Dots are spread so the first starts at the line's start and the
			// last ends at its end (observed in browsers).
			n := math.Floor((w + off) / (on + off))
			if n >= 2 && n < 4096 {
				gap := (w - n*on) / (n - 1)
				for k := 0.0; k < n; k++ {
					fill(Rect{x + k*(on+gap), top, on, thick})
				}
				break
			}
		}
		for px := x; px < x+w && cnt < 4096; px += on + off {
			fill(Rect{px, top, math.Min(on, x+w-px), thick})
			cnt++
		}
	default:
		fill(Rect{x, top, w, thick})
	}
}

// lineAbove finds the line fragment holding f and how far below the line's
// top f's own top lies.
func lineAbove(f *Fragment) (*Fragment, float64) {
	off := 0.0
	for g := f; g != nil; g = g.parent {
		if g.Kind == FragLine {
			return g, off
		}
		off += g.Y
	}
	return nil, 0
}

// findOverSelection returns the stretches of a line whose glyphs take a
// highlight colour, left to right and apart from each other. A find highlight
// lies over the selection (CSS Pseudo-Elements 4 section 3.6 leaves the order
// to the user agent), so a selected stretch keeps its colour only where no
// match covers it.
func findOverSelection(sel, found []selSpan) []selSpan {
	slices.SortFunc(found, func(a, b selSpan) int { return cmp.Compare(a.r.X, b.r.X) })
	if len(sel) == 0 {
		return found
	}
	out := found[:len(found):len(found)]
	for _, s := range sel {
		x, end := s.r.X, s.r.X+s.r.W
		keep := func(to float64) {
			if to-x > 1e-6 {
				part := s
				part.r.X, part.r.W = x, to-x
				out = append(out, part)
			}
		}
		for _, f := range found {
			if f.r.X+f.r.W <= x || f.r.X >= end {
				continue
			}
			keep(f.r.X)
			x = f.r.X + f.r.W
		}
		keep(end)
	}
	slices.SortFunc(out, func(a, b selSpan) int { return cmp.Compare(a.r.X, b.r.X) })
	return out
}

// selSpan is one run of selected glyphs on a line: the highlight rectangle and
// the colour the glyphs take over it.
type selSpan struct {
	r  Rect
	fg Color
}

// paintSelection fills the part of a text fragment the document selection
// covers, under the glyphs (the highlight Chrome draws, observed in browsers:
// the line box, with the text in the highlight text colour). It returns the
// spans, so the text can be drawn again over them in that colour.
func (q *painter) paintSelection(op *paintOp, node NodeID) []selSpan {
	if q.p.tree.nodes[node].synth {
		return q.paintFieldSelection(op, node)
	}
	if !q.svDone {
		q.svDone = true
		q.sv = q.p.selView()
	}
	if q.sv == nil {
		return nil
	}
	spans := q.sv.spans(q.p, op.f, node)
	if len(spans) == 0 {
		return nil
	}
	if q.sv.continuesPast(q.p, op.f, node) && lastOnLine(op.f) && spans[len(spans)-1][1] >= op.f.W-1e-6 {
		// The selection goes on past the end of the line: Chrome shows the
		// line break as the width of a space after the last glyph.
		spans = append(spans[:len(spans):len(spans)], [2]float64{op.f.W, op.f.W + q.p.measureString(op.f.Box.Style, " ")})
		if n := len(spans); n > 1 && spans[n-2][1] >= op.f.W-1e-6 {
			spans[n-2][1] = spans[n-1][1]
			spans = spans[:n-1]
		}
	}
	return q.fillSelection(op, node, spans)
}

// fillSelection fills the highlight over spans of a text fragment, measured
// from its left edge, and returns them with the colour their glyphs take.
func (q *painter) fillSelection(op *paintOp, node NodeID, spans [][2]float64) []selSpan {
	// Chrome fills the whole line box height, not only the text's own.
	top, h := op.y, op.f.H
	if ln, off := lineAbove(op.f); ln != nil && ln.H > h {
		top, h = op.y-off, ln.H
	}
	bg, fg := q.p.selectionColors(node)
	if fg == (Color{}) {
		fg = op.f.Box.Style.Color
	}
	out := make([]selSpan, 0, len(spans))
	for i, sp := range spans {
		r := q.snapRect(op.x+sp[0], top, sp[1]-sp[0], h)
		q.l.FillRect(q.uid(node, partSelection, i), r, SolidPaint(bg))
		out = append(out, selSpan{r, fg})
	}
	return out
}

// lastOnLine reports whether nothing follows a fragment on its line.
func lastOnLine(f *Fragment) bool {
	for g := f; g.parent != nil; g = g.parent {
		if g.parent.Kind == FragLine {
			return len(g.parent.Children) > 0 && g.parent.Children[len(g.parent.Children)-1] == g
		}
		if k := g.parent.Children; len(k) == 0 || k[len(k)-1] != g {
			return false
		}
	}
	return false
}

// selectionColors returns the highlight fill and the text colour of selected
// text under a text node: what a ::selection rule on its element (or one it
// inherits from) sets, else Chrome's defaults, a blue fill with white text.
// A zero fg keeps the text's own colour.
func (p *Page) selectionColors(node NodeID) (bg, fg Color) {
	bg, fg = selectionFill, Color{1, 1, 1, 1}
	if p.forcedColors() {
		if st := p.tree.nodes[p.tree.Parent(node)].style; st != nil && p.forcedOn(st) {
			dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
			bg, fg = p.systemColor("highlight", dark), p.systemColor("highlighttext", dark)
		}
	}
	if p.styles == nil {
		return
	}
	el := p.tree.Parent(node)
	n := p.DOMNode(el)
	if !n.Valid() || n.Kind() != onehtml.ElementNode {
		return
	}
	cs := p.styles.PseudoStyle(n, "selection")
	if cs == nil {
		return
	}
	st := ComputedFrom(cs, p.opts.DevicePixelRatio)
	declared := func(name string) bool {
		src, ok := cs.Source(name)
		return ok && src.Kind != 0
	}
	// A rule that sets either colour replaces both defaults (CSS Pseudo
	// Elements 4 section 3.5): what it leaves out is no fill, or the text's
	// own colour.
	back, text := declared("background-color"), declared("color")
	if back || text {
		bg, fg = Color{}, Color{}
	}
	if back {
		bg = st.BackgroundColor
	}
	if text {
		fg = st.Color
	}
	return
}

// selectionFill is the highlight of selected text.
var selectionFill = rgb8(0x33, 0x67, 0xd1)

// runSource returns the part of the fragment's text a shaped run stands for,
// and its byte offset in the text. A fragment that mixes fonts or directions
// has several runs over one text; each run's source text must be its own
// part, or a consumer that reads the text back (text extraction from a PDF)
// would get the whole text once per run. The part runs from the run's first
// cluster to the next cluster start of any run. A single run, or a fragment
// with so many runs that the search is not worth its cost, keeps the whole text.
func (f *Fragment) runSource(r *GlyphRun) (string, int) {
	const maxRuns = 64
	if len(f.Runs) < 2 || len(f.Runs) > maxRuns || len(r.Clusters) == 0 {
		return f.Text, 0
	}
	lo, mx := len(f.Text), 0
	for _, c := range r.Clusters {
		lo, mx = min(lo, c), max(mx, c)
	}
	hi := len(f.Text)
	for _, o := range f.Runs {
		for _, c := range o.Clusters {
			if c > mx && c < hi {
				hi = c
			}
		}
	}
	if lo < 0 || lo >= hi || hi > len(f.Text) {
		return f.Text, 0
	}
	return f.Text[lo:hi], lo
}

// paintLineBG paints the background of ::first-line behind the content of a
// first line: the span from the first to the last piece of text or inline box
// on it, at the height of their content areas (CSS Pseudo-Elements 4 section
// 3.1: the pseudo-element acts as an inline box wrapped around the line).
func (q *painter) paintLineBG(op *paintOp) {
	var u Rect
	found := false
	for _, k := range op.f.Children {
		if k.Kind != FragText && k.Kind != FragInline {
			continue
		}
		r := Rect{X: op.x + k.X, Y: op.y + op.f.cd().firstTop, W: k.W, H: op.f.cd().firstH}
		if k.Kind == FragInline && k.Box != nil && k.Box.firstWrap {
			// The wrapper moved by vertical-align takes its background
			// along, at its own content area.
			r = Rect{X: op.x + k.X, Y: op.y + k.Y, W: k.W, H: k.H}
		}
		if !found {
			u, found = r, true
			continue
		}
		x0, y0 := math.Min(u.X, r.X), math.Min(u.Y, r.Y)
		x1, y1 := math.Max(u.X+u.W, r.X+r.W), math.Max(u.Y+u.H, r.Y+r.H)
		u = Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	if !found {
		return
	}
	// An anonymous block made around inline content before a block-in-inline
	// has no element: the background belongs to the nearest one above it.
	node := NoNode
	for b := op.f.Box; b != nil; b = b.Parent {
		if b.Node != NoNode {
			node = b.Node
			break
		}
	}
	if node == NoNode {
		return
	}
	q.fillBox(node, partBackground, 1, q.snapRect(u.X, u.Y, u.W, u.H), Radii{}, SolidPaint(op.f.cd().firstBG))
}

// decoInset returns the extent along the line, in the painter's space, of the
// decoration d on the text fragment of op, whose own extent is x0 to x0+w:
// text-decoration-inset trims or extends the start of the decorating box's
// first fragment and the end of its last (every fragment's with
// box-decoration-break: clone). The box's fragment is its stretch of an inline
// box, or the line of a block container.
func (q *painter) decoInset(op *paintOp, d decoRef, x0, w, thick float64) (lo, hi float64) {
	lo, hi = x0, x0+w
	s := d.spec
	inset := s.InsetAuto || s.InsetStart != 0 || s.InsetEnd != 0 || s.InsetStartPct != 0 || s.InsetEndPct != 0
	if d.box == nil || !inset {
		return
	}
	if op.f.Box != nil && op.f.Box.Style.WritingMode.Vertical() {
		return
	}
	// A vertical decorating box that holds a horizontal block passes its line
	// on to it; the ends of the lines there are inset by the same amount
	// (CSS Text Decoration 4 section 2.9.1), in that block's direction.
	dir := d.box.Style.Direction
	if op.f.Box != nil && d.box.Style.WritingMode.Vertical() {
		dir = op.f.Box.Style.Direction
	}
	// Find the fragment of the decorating box that holds the text, and its
	// extent along the line.
	var sx, sw float64
	first, last := true, true
	found := false
	acc := 0.0
	for cur, p, depth := op.f, op.f.parent, 0; p != nil && depth < 4096; cur, p, depth = p, p.parent, depth+1 {
		acc += cur.X
		if p.Kind == FragInline && p.Box == d.box {
			sx, sw = op.x-acc, p.W
			// The inset is measured from the box's content, not from its own
			// padding, border and margin (observed in browsers).
			if cmin, cmax := lineContentExtent(p); cmin <= cmax {
				sx, sw = sx+cmin, cmax-cmin
			}
			first, last = !p.Resumed && !earlierPiece(p, d.box), !p.Continued
			if p.edgeOwn&edgeOwnSet != 0 {
				first, last = p.edgeOwn&edgeOwnStart != 0, p.edgeOwn&edgeOwnEnd != 0
			}
			found = true
			break
		}
		if p.Kind == FragLine {
			// Reaching the line without passing the decorating box means the
			// decoration came down through a block: the line is then the
			// stretch the inset is measured on. The line's text: from its first piece to the end of its last.
			min, max := lineContentExtent(p)
			if min > max {
				return
			}
			sx, sw = op.x-acc+min, max-min
			if h := p.parent; h != nil {
				for _, sib := range h.Children {
					if sib.Kind == FragLine && sib != p {
						if sib.Y < p.Y {
							first = false
						} else {
							last = false
						}
					}
				}
			}
			found = true
			break
		}
	}
	if !found {
		return
	}
	start, end := s.InsetStart+s.InsetStartPct*sw/100, s.InsetEnd+s.InsetEndPct*sw/100
	if s.InsetAuto {
		start, end = thick, thick
	}
	// The start is the left end in left-to-right text.
	left, right, hasLeft, hasRight := start, end, first, last
	if dir == DirectionRTL {
		left, right, hasLeft, hasRight = end, start, last, first
	}
	if d.box.Style.BoxDecorationClone {
		hasLeft, hasRight = true, true
	}
	const eps = 1e-3
	if hasLeft {
		if x0 <= sx+eps {
			lo = sx + left
		} else if sx+left > lo {
			lo = sx + left
		}
	}
	if hasRight {
		if x0+w >= sx+sw-eps {
			hi = sx + sw - right
		} else if sx+sw-right < hi {
			hi = sx + sw - right
		}
	}
	return
}

// lineContentExtent returns where the content of a line, or of an inline box,
// starts and ends
// along it: the leaves under its inline boxes (text and atomic boxes), not the
// padding, border and margin of those boxes. The decoration of a block runs
// over the content only; the edges of an inline box inside it are not part of
// the block's line (observed in browsers, with text-decoration-inset).
func lineContentExtent(line *Fragment) (min, max float64) {
	min, max = math.Inf(1), math.Inf(-1)
	type item struct {
		f  *Fragment
		ox float64
	}
	stack := []item{{line, 0}}
	for n := 0; len(stack) > 0 && n < 100000; n++ {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range it.f.Children {
			if c.Kind == FragInline {
				stack = append(stack, item{c, it.ox + c.X})
				continue
			}
			min, max = math.Min(min, it.ox+c.X), math.Max(max, it.ox+c.X+c.W)
		}
	}
	return min, max
}

// earlierPiece reports whether an earlier line of the block holds a piece of
// box b, so that the stretch p is not the box's first.
func earlierPiece(p *Fragment, b *Box) bool {
	ln := p
	for ln != nil && ln.Kind != FragLine {
		ln = ln.parent
	}
	if ln == nil || ln.parent == nil {
		return false
	}
	var stack []*Fragment
	for _, sib := range ln.parent.Children {
		if sib == ln {
			break
		}
		if sib.Kind == FragLine {
			stack = append(stack, sib)
		}
	}
	for n := 0; len(stack) > 0 && n < 100000; n++ {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragInline && f.Box == b {
			return true
		}
		if f.Kind == FragLine || f.Kind == FragInline {
			stack = append(stack, f.Children...)
		}
	}
	return false
}

// fromFontThickness is the underline thickness the font of the decorating box
// recommends, at the variation instance the box selects (the MVAR table moves
// it), or the text's own when the box has no variable font.
func (q *painter) fromFontThickness(d decoRef, met fontMetrics) float64 {
	if !d.spec.FromFont {
		return 0
	}
	if d.box != nil {
		st := d.box.Style
		if pf := q.p.fonts.resolve(st).primary; pf != nil && pf.Face != nil && len(pf.varAxes) > 0 {
			if in, _ := pf.instance(st); in != nil {
				return float64(in.Metrics().UnderlineThickness) * pf.scale(st.FontSize)
			}
		}
	}
	return met.underlineThick
}

// decoUnderSide returns the side of vertical text an underline is aligned to:
// 1 for left, 2 for right, 0 when the text is not vertical or no side applies
// and the underline keeps its usual place beside the baseline.
func decoUnderSide(d decoRef) int {
	// Only vertical typographic mode has a left and a right: the sideways
	// writing modes and sideways orientation use the alphabetic baseline and
	// treat both values as auto.
	if d.box == nil {
		return 0
	}
	if wm := d.box.Style.WritingMode; wm != WritingModeVerticalRl && wm != WritingModeVerticalLr || d.box.Style.TextOrientation == TextOrientationSideways {
		return 0
	}
	if d.spec.UnderSide != 0 {
		return int(d.spec.UnderSide)
	}
	if side := decoLangSide(d); side != 0 {
		return side
	}
	// Vertical text whose language sets no side has its underline on the left
	// (observed in browsers): beside the em box, not through the glyphs.
	return 1
}

// decoLangSide is the side the language of the decorating box puts the
// underline on in vertical text: right for Japanese, Korean and Mongolian,
// left for Chinese, 0 for the rest.
func decoLangSide(d decoRef) int {
	lang := d.box.Style.Lang
	if len(lang) >= 2 && (len(lang) == 2 || lang[2] == '-') {
		switch asciiLower(lang[:2]) {
		case "ja", "ko", "mn":
			return 2
		case "zh":
			return 1
		}
	}
	return 0
}

// fragmentHasRTL reports whether the fragment holds right-to-left text: a run
// shaped right to left, or a character of a right-to-left script.
func fragmentHasRTL(f *Fragment) bool {
	for _, r := range f.Runs {
		if r.RTL {
			return true
		}
	}
	for _, c := range f.Text {
		if c >= 0x590 && c <= 0x8FF || c >= 0xFB1D && c <= 0xFDFF || c >= 0xFE70 && c <= 0xFEFF {
			return true
		}
	}
	return false
}

// fragmentHasUpright reports whether a run of the fragment stands upright in a
// vertical line.
func fragmentHasUpright(f *Fragment) bool {
	for _, r := range f.Runs {
		if r.upright {
			return true
		}
	}
	return false
}

// turnedFrame reports whether text of st runs along a vertical or rotated
// frame, where the baseline is not a horizontal line.
func turnedFrame(st *Style) bool { return st.WritingMode.Vertical() }

// onlyPrimaryFace reports whether every glyph run of f is set in the primary
// face of its font chain, the face its line metrics come from.
func onlyPrimaryFace(f *Fragment, c *fontChain) bool {
	for _, r := range f.Runs {
		if r.Face != c.primary {
			return false
		}
	}
	return true
}

// uprightFaceShift is how far, along the line's cross axis, an upright glyph
// of run r is moved so that the centre of its own face's em box lies on the
// line's central baseline. Glyphs of the primary face need none.
func (q *painter) uprightFaceShift(r *GlyphRun, st *Style, met fontMetrics) float64 {
	if r.Face == nil || r.Face == q.p.fonts.resolve(st).primary {
		return 0
	}
	fm := r.Face.metricsAt(r.Size)
	return (fm.ascent-fm.descent)/2 - (met.ascent-met.descent)/2
}
