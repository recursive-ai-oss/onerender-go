package onerender

import "slices"

// Retained op records.
//
// A paint notes, for every op it emits (the unit that paints one box, one
// text fragment, one inline box piece and so on), which items the op made.
// A change that moves or recolours part of a page then repaints those ops
// and writes their items over the old ones where they stand, instead of
// painting the page again. The records are kept only for lists painted in the
// plain way: one document, no tags, no scroll patching.

// opRec is one op of a paint with the stretch of the list it made.
type opRec struct {
	op         paintOp
	start, end int32
	// parent is the innermost push open around the op, -1 for none.
	parent int32
}

// opState is what a list keeps of the paint that made it, for patching.
type opState struct {
	recs []opRec
	// ok says recs describe the whole list: every item belongs to a record,
	// to the canvas or to the tail, or is a scope push or pop between them.
	ok bool
	// canvas is the stretch the page's canvas background made; bodyEnd is where
	// the items of the popups and the caret begin.
	canvas  [2]int32
	bodyEnd int32
	// canvasFrom is the element whose background paints on the canvas.
	canvasFrom NodeID
	// cull says the paint may leave out what lies outside the viewport.
	cull bool
	// ctls is what each control painted from when the list was made.
	ctls map[NodeID]uint64
	// culled says the paint left something out, so a patch that moves boxes
	// could bring them into view.
	culled bool
	// scratch is working space for edits.
	scratch []Item
	saved   []scope
}

// reset forgets the records.
func (o *opState) reset() {
	clear(o.recs)
	o.recs = o.recs[:0]
	o.ok, o.culled = false, false
	o.canvas, o.bodyEnd, o.canvasFrom = [2]int32{}, 0, NoNode
}

// parentIndex returns the index of the innermost open push, or -1.
func (l *DisplayList) parentIndex() int32 {
	if t := l.top(); t != nil {
		return t.idx
	}
	return -1
}

// openChain makes the stack the one in force just inside the push at index
// parent, derived from the pushes around it. The list's own stack must be
// empty.
func (l *DisplayList) openChain(parent int32) {
	var chain [ListMaxScopeDepth + 1]int32
	n := 0
	for p := parent; p >= 0 && n < len(chain); p = l.items[p].Parent {
		chain[n] = p
		n++
	}
	st := scope{idx: -1, m: identityAffine, proj: -1, layerM: identityAffine}
	for k := n - 1; k >= 0; k-- {
		st = l.scopeFor(st, chain[k], &l.items[chain[k]])
		l.stack = append(l.stack, st)
	}
}

// beginEdit prepares the list for items to be painted that will replace the
// stretch [start, end): the ids of the old items are freed, the stack is made
// the one around them, and the index the new items begin at is returned. The
// new items are painted at the end of the list, which stays as it was.
func (l *DisplayList) beginEdit(start, end, parent int32) int32 {
	o := &l.os
	o.saved = append(o.saved[:0], l.stack...)
	l.stack = l.stack[:0]
	l.openChain(parent)
	for i := start; i < end; i++ {
		if id := l.items[i].ID; id != 0 {
			delete(l.ids, id)
		}
	}
	return int32(len(l.items))
}

// endEdit puts the items painted since beginEdit(…) returned oldLen over
// [start, end) and shifts what follows. It reports false, leaving the list
// unfit to keep, when the new items did not leave the stack as they found it
// or an error stopped them.
func (l *DisplayList) endEdit(oldLen, start, end, parent int32) (delta int32, ok bool) {
	o := &l.os
	chainDepth := 0
	for p := parent; p >= 0; p = l.items[p].Parent {
		chainDepth++
	}
	ok = len(l.stack) == chainDepth && l.err == nil
	l.stack = append(l.stack[:0], o.saved...)
	if !ok {
		return 0, false
	}
	n := int32(len(l.items)) - oldLen
	rebase := start - oldLen
	for k := oldLen; k < int32(len(l.items)); k++ {
		it := &l.items[k]
		if it.Parent >= oldLen {
			it.Parent += rebase
		}
		if it.Match >= oldLen {
			it.Match += rebase
		}
	}
	if n == end-start {
		copy(l.items[start:end], l.items[oldLen:])
		l.items = l.items[:oldLen]
	} else {
		o.scratch = append(o.scratch[:0], l.items[oldLen:]...)
		l.items = l.items[:oldLen]
		l.items = slices.Replace(l.items, int(start), int(end), o.scratch...)
	}
	for k := start; k < start+n; k++ {
		if id := l.items[k].ID; id != 0 {
			l.ids[id] = k
		}
	}
	delta = n - (end - start)
	if delta != 0 {
		for i := int(start + n); i < len(l.items); i++ {
			it := &l.items[i]
			if it.Parent >= end {
				it.Parent += delta
			}
			if it.Match >= end {
				it.Match += delta
			}
			if id := it.ID; id != 0 {
				l.ids[id] = int32(i)
			}
		}
		for p := parent; p >= 0; p = l.items[p].Parent {
			l.items[p].Match += delta
		}
	}
	l.stamp++
	return delta, true
}

// shiftRecords moves the records and marks that lie after an edit that changed
// the size of the stretch [start, end) by delta items. Records from index from
// on are the ones after the edit.
func (l *DisplayList) shiftRecords(from int, start, end, delta int32) {
	if delta == 0 {
		return
	}
	o := &l.os
	for i := from; i < len(o.recs); i++ {
		r := &o.recs[i]
		r.start += delta
		r.end += delta
		if r.parent >= end {
			r.parent += delta
		}
	}
	if o.bodyEnd >= end {
		o.bodyEnd += delta
	}
	if o.canvas[0] >= end {
		o.canvas[0] += delta
		o.canvas[1] += delta
	}
	for b, r := range l.lineRuns {
		switch {
		case r.start >= end:
			r.start += delta
			r.end += delta
		case r.start <= start && r.end >= end:
			r.end += delta
		default:
			continue
		}
		if r.hasTop && r.top.idx >= end {
			r.top.idx += delta
		}
		l.lineRuns[b] = r
	}
}
