package onerender

// GetAppRegion returns the app-region of the topmost element at a viewport
// point: [AppRegionDrag] where the host drags the window, [AppRegionNoDrag]
// where it must not (a button inside a title bar), [AppRegionNone] elsewhere
// and outside the viewport. An element's region is its border box; where
// regions overlap the one later in tree order wins. The page is laid out
// first when it is dirty. Elements without a box, and hidden ones, make no
// region.
func (p *Page) GetAppRegion(x, y float64) AppRegion {
	p.Layout()
	if x < 0 || y < 0 || x >= p.opts.Width || y >= p.opts.Height {
		return AppRegionNone
	}
	t := p.tree
	res := AppRegionNone
	for id := range t.nodes {
		n := NodeID(id)
		if !t.valid(n) || t.Kind(n) != NodeElement {
			continue
		}
		st := t.nodes[id].style
		if st == nil || st.AppRegion == AppRegionNone || st.Visible != VisibilityVisible {
			continue
		}
		for _, r := range p.pieceRects(n) {
			if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
				res = st.AppRegion
				break
			}
		}
	}
	return res
}
