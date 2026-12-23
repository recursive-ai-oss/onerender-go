package onerender

// maxCaches is how many layouts of one box are kept. A flex or grid item is
// laid out to measure and again to place, and under percentage heights the
// containing block is unknown, unknown with the item's height fixed, or
// known, differently on each pass of the boxes above. Keeping fewer answers
// than a box is asked for makes every level of nesting lay its content out
// again, which doubles the work at each level.
const maxCaches = 8

// keepCache saves the layout in b.cache, which is about to be replaced by one
// made in layout pass pass, with the other kept layouts. b.cache2 heads them,
// the newest first, linked by layoutCache.older.
//
// A box holds more than two layouts only while one pass needs them: an entry
// no pass since its own has asked for is used again before a new one is made,
// so that a box laid out at one size after another, as while a window is
// dragged wider, does not collect them.
func (b *Box) keepCache(pass uint32) {
	var spare **layoutCache
	n := 1
	for at := &b.cache2; *at != nil; at = &(*at).older {
		// the oldest that may go; the last of a full list may
		if ca := *at; !ca.valid || ca.pass != pass || n == maxCaches-1 {
			spare = at
		}
		n++
	}
	var ca *layoutCache
	if spare != nil {
		ca = *spare
		*spare = ca.older
	} else {
		ca = new(layoutCache)
	}
	places := ca.places
	*ca = *b.cache
	ca.older = b.cache2
	b.cache2 = ca
	// the two entries trade their lists, so that none is shared or lost
	b.cache.places = places
}

// cacheAfter returns the kept layout that follows ca, where the first is
// b.cache; nil after the last. b.cache may be nil only when nothing is kept.
func (b *Box) cacheAfter(ca *layoutCache) *layoutCache {
	if ca == b.cache {
		return b.cache2
	}
	return ca.older
}

// dropOtherCaches marks the kept layouts of b stale, except keep, leaving
// b.cache as it is.
func (b *Box) dropOtherCaches(keep *layoutCache) {
	for ca := b.cache2; ca != nil; ca = ca.older {
		if ca != keep {
			ca.valid = false
			// A stale entry holds on to no fragments, except the second
			// newest, which the next layout writes over.
			if ca != b.cache2 {
				*ca = layoutCache{older: ca.older}
			}
		}
	}
}

// childPlace is where a fragment stood in the layout a cache entry keeps.
type childPlace struct {
	f, in            *Fragment
	x, y, relX, relY float64
}

// Kept layouts of a box share the fragments of the boxes inside it: a child
// answers from its own cache with the same fragment, which each layout of the
// box then places for itself. An entry therefore writes down where its
// fragments stood before another layout takes one of them, and puts them back
// when it is used again. The boxes below keep their own places the same way.

// keepPlaces is called before f, a fragment a layout has placed, is placed
// again. It has the layouts kept for the box that holds f note their places,
// unless they already have.
func (c *layoutCtx) keepPlaces(f *Fragment) {
	h := f.parent
	for h != nil && !ownsPlaces(h) {
		h = h.parent
	}
	if h == nil {
		return
	}
	for ca := h.Box.cache; ca != nil; ca = h.Box.cacheAfter(ca) {
		// Nothing of an entry without places has been moved since it was
		// made, so what stands there now is its own.
		if ca.valid && len(ca.places) == 0 && ca.frag != nil {
			c.notePlaces(ca)
		}
	}
}

// ownsPlaces reports whether f is the fragment of a box that keeps layouts,
// which looks after the places of everything in f down to the next such box.
func ownsPlaces(f *Fragment) bool {
	return f.Kind == FragBox && f.Box != nil && f.Box.cache != nil
}

func (c *layoutCtx) notePlaces(ca *layoutCache) {
	stack := append(c.p.fpool.links[:0], ca.frag)
	for len(stack) > 0 {
		in := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, f := range in.Children {
			if f == nil {
				continue
			}
			at := childPlace{f: f, in: in, x: f.X, y: f.Y}
			if f.cold != nil {
				at.relX, at.relY = f.cold.relDX, f.cold.relDY
			}
			ca.places = append(ca.places, at)
			if !ownsPlaces(f) {
				stack = append(stack, f)
			}
		}
	}
	c.p.fpool.links = stack[:0]
}

// restorePlaces puts the fragments of a kept layout back where it had them.
func (c *layoutCtx) restorePlaces(ca *layoutCache) {
	for _, at := range ca.places {
		if at.f.parent != nil && at.f.parent != at.in {
			c.keepPlaces(at.f)
		}
	}
	for _, at := range ca.places {
		at.f.X, at.f.Y = at.x, at.y
		if at.f.cold != nil && (at.f.cold.relDX != at.relX || at.f.cold.relDY != at.relY) {
			cold := at.f.cdw()
			cold.relDX, cold.relDY = at.relX, at.relY
		}
		c.p.linkFrag(at.in, at.f)
	}
}
