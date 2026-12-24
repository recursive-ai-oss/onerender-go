package onerender

// unitViewport is the size viewport units resolve against: the viewport, less
// the classic scrollbars the root element always shows (CSS Values 4 section
// 6.1.2: with overflow: scroll on the root, the bar is subtracted). Media
// queries keep the whole viewport.
func (p *Page) unitViewport() (w, h float64) {
	if p.unitVP != nil {
		return p.unitVP[0], p.unitVP[1]
	}
	return p.opts.Width - p.unitBars[0], p.opts.Height - p.unitBars[1]
}

// syncUnitBars notices that the root element started or stopped showing a
// scrollbar of its own accord and brings the styles written in viewport units
// up to date.
func (p *Page) syncUnitBars() {
	var bars [2]float64
	if p.opts.Scrollbars == ScrollbarsClassic && p.paged == nil && p.unitVP == nil && p.tree != nil && p.tree.valid(p.tree.root) && p.tree.nodes[p.tree.root].style != nil {
		st := p.tree.nodes[p.tree.root].style
		v, h := barWidths(st, p.opts.Scrollbars)
		if st.OverflowY == OverflowScroll && v < p.opts.Width {
			bars[0] = v
		}
		if st.OverflowX == OverflowScroll && h < p.opts.Height {
			bars[1] = h
		}
	}
	if bars == p.unitBars {
		return
	}
	p.unitBars = bars
	if p.styles == nil || p.doc == nil {
		return
	}
	// The cascade's engine is reused while the media size stays, which would
	// keep lengths made for the old unit size.
	p.freshEngine = true
	if p.vpDep {
		p.applyViewport()
	} else {
		p.vpStale = true
	}
}
