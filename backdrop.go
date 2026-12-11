package onerender

import (
	"recursiveai.org/go/onehtml"
)

// ::backdrop (CSS Positioned Layout 4 section 3.1, HTML Standard section
// 15.3.5): every element in the top layer has a box behind it that fills the
// viewport. The cascade styles it, with the user-agent defaults of a fixed
// box at inset 0; the page lays it out as a fixed sibling placed before its
// element, so it paints just under the element and above everything the top
// layer's earlier entries painted.
//
// An element that is leaving the top layer through an overlay transition
// keeps its backdrop until the transition ends (CSS Positioned Layout 4
// section 4.2), so a backdrop can fade out together with its dialog.

// backdropWanted reports whether element id has a ::backdrop now.
func (p *Page) backdropWanted(id NodeID) bool {
	if v, ok := p.animOverride(id, "overlay"); ok && v == "auto" {
		return true
	}
	st := p.tree.nodes[id].style
	return p.topIndex(id) >= 0 && st != nil && st.Display != DisplayNone
}

// syncBackdrop brings the ::backdrop of element id in line with the cascade
// and the top layer.
func (p *Page) syncBackdrop(id NodeID, n onehtml.Node) {
	t := p.tree
	var bs *Style
	var pcs *onehtml.ComputedStyle
	ost := t.nodes[id].style
	if ost != nil && p.backdropWanted(id) {
		if pcs = p.styles.PseudoStyle(n, "backdrop"); pcs != nil {
			bs = ComputedFrom(pcs, p.opts.DevicePixelRatio)
			bs.Lang = ost.Lang
			fixOriginalDisplay(bs, pcs)
			parseGridStyle(bs, pcs, nil, onehtml.Node{}, unitCtx{fs: bs.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
			applyZoom(bs, float64(zoomOf(pcs.Get("zoom"))*ost.effZoom()), p.opts.DevicePixelRatio)
			backdropDefaults(bs)
		}
	}
	var old *Style
	pid := t.PseudoNode(id, PseudoBackdrop)
	if pid != NoNode {
		old = t.nodes[pid].style
	}
	if bs == nil && pid == NoNode {
		return
	}
	t.SetPseudo(id, PseudoBackdrop, bs)
	if bs == nil {
		return
	}
	if pid = t.PseudoNode(id, PseudoBackdrop); pid != NoNode {
		p.animPseudoStyle(pid, "backdrop", n, pcs, bs, old)
	}
	for _, o := range p.backdropOwners {
		if o == id {
			return
		}
	}
	p.backdropOwners = append(p.backdropOwners, id)
}

// backdropDefaults gives the box the user-agent rules of a top-layer
// backdrop: fixed, filling the viewport. Where the cascade left the position
// static (a dialog's backdrop has no rule for it) the box is fixed at inset 0.
func backdropDefaults(s *Style) {
	if s.Position != PositionStatic {
		return
	}
	s.Position = PositionFixed
	for i := range s.Inset {
		if s.Inset[i].IsAuto() {
			s.Inset[i] = PxLength(0)
		}
	}
	if s.Display == DisplayInline {
		s.Display = DisplayBlock
	}
}

// placeBackdropOwners puts the backdrop of every live owner directly before
// its element and drops owners that lost their backdrop or left the tree.
func (p *Page) placeBackdropOwners() {
	t := p.tree
	live := p.backdropOwners[:0]
	for _, o := range p.backdropOwners {
		if !t.valid(o) || t.nodes[o].kind != NodeElement {
			continue
		}
		b := t.nodes[o].cd().pbd
		if b == NoNode || !t.valid(b) {
			continue
		}
		live = append(live, o)
		parent := t.nodes[o].parent
		if !t.valid(parent) {
			continue
		}
		if t.nodes[b].parent == parent && t.nodes[b].next == o {
			continue
		}
		t.InsertBefore(parent, b, o)
	}
	p.backdropOwners = live
}

// backdropFollow drops the backdrop of an element whose overlay transition
// has ended and that is no longer in the top layer.
func (p *Page) backdropFollow(id NodeID) {
	t := p.tree
	if !t.valid(id) || t.nodes[id].cd().pbd == NoNode || p.backdropWanted(id) {
		return
	}
	t.SetPseudo(id, PseudoBackdrop, nil)
}
