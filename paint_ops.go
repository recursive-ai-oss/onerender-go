package onerender

// Patching a painted list for a change that moves nothing: the ops of the
// boxes whose colours changed are painted again where their items stand.

// maxPatchOps is how many ops one patch may paint again.
const maxPatchOps = 256

// maxRecolour is how many recolourings a page remembers: a list that is
// further behind than that is painted in full.
const maxRecolour = 64

// recolourNote is a box whose style was swapped for a recoloured one.
type recolourNote struct {
	box      *Box
	old, new *Style
}

// noteRecolour records a recolouring for the next paint.
func (p *Page) noteRecolour(b *Box, old, nw *Style) {
	if len(p.recol) >= maxRecolour {
		n := copy(p.recol, p.recol[1:])
		p.recol[n] = recolourNote{}
		p.recol = p.recol[:n]
	}
	p.recol = append(p.recol, recolourNote{b, old, nw})
}

// noteRec files the op just painted, which made the items from start on, when
// the painter keeps records.
func (q *painter) noteRec(op *paintOp, start int32, depth int) {
	if q.recs == nil {
		return
	}
	l := q.l
	if len(l.stack) != depth {
		q.recBad = true
		return
	}
	parent := int32(-1)
	if depth > 0 {
		parent = l.stack[depth-1].idx
	}
	*q.recs = append(*q.recs, opRec{op: *op, start: start, end: int32(len(l.items)), parent: parent})
}

func hasOutline(st *Style) bool {
	o := &st.Paint.Outline
	return o.Style != BorderNone && o.Width > 0 || o.Auto
}

// dirtyFrag reports whether the box a fragment paints for, or one above it,
// is in the set.
func dirtyFrag(f *Fragment, set map[*Box]struct{}) bool {
	for g := f; g != nil; g = g.parent {
		if g.Box != nil {
			for b := g.Box; b != nil; b = b.Parent {
				if _, ok := set[b]; ok {
					return true
				}
			}
			return false
		}
	}
	return false
}

// textOverflowAbove reports whether f lies in a box that cuts its text with an
// ellipsis or a line clamp, whose cuts a patch does not work out.
func textOverflowAbove(f *Fragment) bool {
	for g := f; g != nil; g = g.parent {
		if g.Box != nil && (g.Box.Style.Paint.TextOverflow != "" || g.Box.Style.Clamp || g.cd().clampSet) {
			return true
		}
	}
	return false
}

// patchPainter returns a painter for patching l, set up the way a paint of
// the page's present state is.
func (p *Page) patchPainter(l *DisplayList, opts PaintOptions) *painter {
	if p.ppool == nil {
		return nil
	}
	q := &p.patchQ
	open, rb := q.open[:0], q.recBuf[:0]
	*q = painter{p: p, l: l, dpr: p.opts.DevicePixelRatio, tags: opts.Tags, pool: p.ppool, runsOff: true, open: open, recBuf: rb}
	if q.dpr <= 0 {
		q.dpr = 1
	}
	q.pool.begin(q, p.tree.Len()+1)
	q.vpW, q.vpH = p.opts.Width, p.opts.Height
	q.sx, q.sy = p.scrollX, p.scrollY
	q.canvasFrom = l.os.canvasFrom
	return q
}

// patchOK reports whether a list may be patched at all.
func (p *Page) patchOK(l *DisplayList, opts PaintOptions) bool {
	o := &l.os
	return o.ok && !l.frames && len(l.stack) == 0 && !opts.Tags && !opts.ScrollPatch && p.paged == nil && p.pp.patches < maxPatches && l.sp == nil
}

// repaintRecord paints record i again and writes the items over its old ones,
// moving everything after it. It reports false when the list is no longer fit
// to keep.
func (q *painter) repaintRecord(i int) bool {
	l := q.l
	o := &l.os
	r := &o.recs[i]
	start, end, parent := r.start, r.end, r.parent
	oldLen := l.beginEdit(start, end, parent)
	op := r.op
	q.paintOne(&op)
	delta, ok := l.endEdit(oldLen, start, end, parent)
	if !ok {
		return false
	}
	r = &o.recs[i]
	r.end += delta
	l.shiftRecords(i+1, start, end, delta)
	return true
}

// repaintTail paints the items that follow the body of the page again: the
// menus and popups that open over it and the caret.
func (q *painter) repaintTail() bool {
	l := q.l
	o := &l.os
	for i := o.bodyEnd; i < int32(len(l.items)); i++ {
		if id := l.items[i].ID; id != 0 {
			delete(l.ids, id)
		}
	}
	l.items = l.items[:o.bodyEnd]
	l.stack = l.stack[:0]
	q.paintMediaMenu()
	q.paintPopup()
	q.paintBubble()
	q.paintCaret()
	return l.err == nil && len(l.stack) == 0
}

// patchRecolour brings a list in line with boxes whose style only changed in
// colours that layout does not read: every op of those boxes and of what they
// hold is painted again over the items it made. It reports false when the
// list is not in a shape that allows it, or the change is one that adds or
// removes a scope or an op.
func (p *Page) patchRecolour(l *DisplayList, opts PaintOptions) bool {
	// The list was painted before the last k recolourings.
	k := p.paintGen - l.mark.recol
	if !p.patchOK(l, opts) || k <= 0 || k > len(p.recol) || !p.anim.idle() || p.fdepth != 0 {
		return false
	}
	notes := p.recol[len(p.recol)-k:]
	o := &l.os
	set := p.recolSet
	if set == nil {
		set = map[*Box]struct{}{}
		p.recolSet = set
	}
	clear(set)
	for _, n := range notes {
		a, b := n.old, n.new
		if a.Opacity != b.Opacity || a.Transform != b.Transform || hasOutline(a) != hasOutline(b) ||
			cullReach(a) > cullMaxReach || cullReach(b) > cullMaxReach || n.box.Node == NoNode || n.box.Node == p.tree.root || p.tree.Tag(n.box.Node) == "body" {
			return false
		}
		set[n.box] = struct{}{}
	}
	dirty := p.patchDirty[:0]
	for i := range o.recs {
		if dirtyFrag(o.recs[i].op.f, set) {
			if len(dirty) >= maxPatchOps || textOverflowAbove(o.recs[i].op.f) {
				return false
			}
			dirty = append(dirty, i)
		}
	}
	p.patchDirty = dirty
	q := p.patchPainter(l, opts)
	if q == nil {
		return false
	}
	for _, i := range dirty {
		if !q.repaintRecord(i) {
			return false
		}
	}
	if !q.repaintTail() {
		return false
	}
	p.pp.patches++
	return true
}
