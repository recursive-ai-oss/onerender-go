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
	*ca = *b.cache
	ca.older = b.cache2
	b.cache2 = ca
}

// cacheAfter returns the kept layout that follows ca, where the first is
// b.cache; nil after the last. b.cache may be nil only when nothing is kept.
func (b *Box) cacheAfter(ca *layoutCache) *layoutCache {
	if ca == b.cache {
		return b.cache2
	}
	return ca.older
}

// dropOtherCaches forgets the kept layouts of b but keep, leaving b.cache as
// it is: they are of other content than the page shows.
func (b *Box) dropOtherCaches(keep *layoutCache) {
	for ca := b.cache2; ca != nil; ca = ca.older {
		if ca != keep {
			*ca = layoutCache{older: ca.older}
		}
	}
}
