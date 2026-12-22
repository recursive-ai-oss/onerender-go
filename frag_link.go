package onerender

// linkFrag makes holder, which has ch among its children, the parent of ch.
// A layout reuses the fragments of unchanged boxes, and a box laid out twice,
// as a flex item is to measure it and then to place it, leaves the reused
// fragments pointing at whichever holder took them last, which may be one that
// was thrown away. Queries walk parents to find the scroll containers and
// sticky boxes above a fragment, so every walk down the tree that leads to
// such a walk up sets the links as it goes, and a layout pays nothing for them.
// The fragments of a paged document are shared between pages and keep the
// parents that fragmentation gave them.
func (p *Page) linkFrag(holder, ch *Fragment) {
	if ch.parent != holder && p.paged == nil {
		ch.parent = holder
	}
}
