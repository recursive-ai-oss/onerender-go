package onerender

// A fragment holds its own offset in its parent, and the layouts kept for a
// box and for the boxes around it share the fragments of what did not change.
// So a fragment that another holds is never moved: the layout that places it
// elsewhere takes a copy.

// forkMoved gives boxFrag, a layout of b, its own copy of every child in was
// that the layout moved, and puts the child back for those who hold it. The
// copy takes over as the child's latest layout.
func (c *layoutCtx) forkMoved(b *Box, boxFrag *Fragment, was []childWas, since *pendMarks, pulls int) {
	var forked map[*Fragment]*Fragment
	for _, w := range was {
		k := boxFrag.Children[w.i]
		var relX, relY float64
		if k.cold != nil {
			relX, relY = k.cold.relDX, k.cold.relDY
		}
		if k.X == w.x && k.Y == w.y && relX == w.relX && relY == w.relY {
			continue
		}
		g := c.p.fpool.fork(k)
		k.X, k.Y, k.parent = w.x, w.y, w.holder
		if k.cold != nil {
			k.cdw().relDX, k.cdw().relDY = w.relX, w.relY
		}
		boxFrag.Children[w.i] = g
		if kb := k.Box; kb != nil && kb != b {
			for ca := kb.cache; ca != nil; ca = kb.cacheAfter(ca) {
				if ca.frag != k {
					continue
				}
				ca.frag = g
				if len(ca.pending) > 0 {
					for i := range ca.pending {
						if ca.pending[i].holder == k {
							ca.pending[i].holder = g
						}
					}
					// Link all that lies below, the old steps name k.
					ca.walk, ca.links = true, nil
				}
			}
		}
		if forked == nil {
			forked = make(map[*Fragment]*Fragment)
		}
		forked[k] = g
	}
	if forked == nil {
		return
	}
	// Boxes waiting to be placed find their holder, and the way up from it,
	// in the copies.
	retarget := func(holder **Fragment) {
		if g := forked[*holder]; g != nil {
			*holder = g
		}
	}
	waiting := len(c.fq) > 0
	// The top level holds what this block's own containing block has yet to
	// place, which may have been waiting before the mark was taken.
	if n := len(c.pend); n > 0 {
		for j := range c.pend[n-1] {
			waiting = true
			retarget(&c.pend[n-1][j].holder)
		}
	}
	for i := 0; i < since.count; i++ {
		if l := c.pend[since.level[i]]; len(l) > since.n[i] {
			waiting = true
			for j := since.n[i]; j < len(l); j++ {
				retarget(&l[j].holder)
			}
		}
	}
	for i := range c.fq {
		retarget(&c.fq[i].holder)
	}
	// So do the floats a later box may still pull along.
	for i := pulls; i < len(c.pulls); i++ {
		r := &c.pulls[i]
		retarget(&r.holder)
		for j := range r.kids {
			retarget(&r.kids[j])
		}
	}
	if waiting {
		for _, g := range boxFrag.Children {
			if g.shared {
				for _, ch := range g.Children {
					if ch != nil {
						c.p.linkFrag(g, ch)
					}
				}
			}
		}
	}
}

// fork returns a copy of f that shares its lists, which then stay out of the
// pool.
func (pl *fragPool) fork(f *Fragment) *Fragment {
	f.shared, f.ownKids = true, false
	g := pl.newFrag()
	pooled, mk := g.pooled, g.mk
	*g = *f
	g.pooled, g.mk, g.spareRuns = pooled, mk, nil
	if f.cold != nil {
		g.cdw()
	}
	return g
}
