package onerender

import (
	"strings"

	"recursiveai.org/go/onehtml"
)

// Scroll buttons (CSS Overflow 5 section 3.2): ::scroll-button(direction)
// makes a box when its content is not none. The four directions are the flow
// relative ones, in the order block-start, inline-start, inline-end and
// block-end; the cascade maps up, down, left and right and '*' onto them
// through the element's writing mode.
//
// The specification words the boxes as preceding siblings of their element.
// Browsers lay them out after it (observed behaviour: with a negative margin
// on the first button in a flex row, the buttons overlay the element only if
// they follow it), so the boxes are siblings placed after the element and
// before the element's scroll marker group when that follows it. Like the
// group they sit outside the element, so a display: contents element has them
// after its contents.

// scrollButtonDirs names the directions in box order.
var scrollButtonDirs = [4]string{"block-start", "inline-start", "inline-end", "block-end"}

// syncScrollButtons brings the ::scroll-button() boxes of element id in line
// with the cascade.
func (p *Page) syncScrollButtons(id NodeID, n onehtml.Node) {
	t := p.tree
	any := false
	if !p.scrollButtonRules {
		// Without a rule that mentions ::scroll-button() no element has one
		// (the user-agent sheet makes no box on its own), and asking the
		// cascade four times for every element of a large page costs more than
		// the rest of its style.
		for i := range scrollButtonDirs {
			if t.nodes[id].cd().psb[i] != NoNode {
				t.SetPseudo(id, PseudoScrollButtonBlockStart+Pseudo(i), nil)
			}
		}
		return
	}
	for i, dir := range scrollButtonDirs {
		which := PseudoScrollButtonBlockStart + Pseudo(i)
		var bs *Style
		p.buttonQueries++
		if pcs := p.styles.PseudoStyle(n, "scroll-button("+dir+")"); pcs != nil {
			bs = ComputedFrom(pcs, p.opts.DevicePixelRatio)
			parseGridStyle(bs, pcs, nil, onehtml.Node{}, unitCtx{fs: bs.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
			if c := trimSpace(bs.Content); c == "none" || c == "normal" || c == "" {
				bs = nil
			} else {
				applyButtonDefaults(bs, pcs.DeclaredProperties())
				disabled := p.scrollButtonDisabled(id, i)
				if disabled {
					applyDisabledButtonLook(bs, pcs.DeclaredProperties())
				}
				// A button that cannot scroll draws no ring even if it kept focus.
				if b := t.nodes[id].cd().psb[i]; !disabled && b != NoNode && t.valid(b) && p.FocusVisible(b) {
					applyButtonFocusRing(bs, pcs.DeclaredProperties())
				}
			}
		}
		t.SetPseudo(id, which, bs)
		any = any || bs != nil
	}
	if any {
		for _, o := range p.buttonOwners {
			if o == id {
				return
			}
		}
		p.buttonOwners = append(p.buttonOwners, id)
	}
}

// placeScrollButtonOwners puts the buttons of every live owner next to their
// element and drops owners that lost their buttons or left the tree. The
// elements and their parents exist in either order when the styles are
// synchronised, so placement waits for layout.
func (p *Page) placeScrollButtonOwners() {
	t := p.tree
	live := p.buttonOwners[:0]
	for _, o := range p.buttonOwners {
		if !t.valid(o) || t.nodes[o].kind != NodeElement {
			continue
		}
		has := false
		for _, b := range t.nodes[o].cd().psb {
			has = has || b != NoNode && t.valid(b)
		}
		if !has {
			continue
		}
		live = append(live, o)
		p.placeScrollButtons(o)
	}
	p.buttonOwners = live
}

// placeScrollButtons puts the buttons of element id directly after it in its
// parent, in order.
func (p *Page) placeScrollButtons(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	parent := n.parent
	if !t.valid(parent) {
		return
	}
	cur := n.next
	for _, b := range n.cd().psb {
		if b == NoNode || !t.valid(b) {
			continue
		}
		if cur == b {
			cur = t.nodes[cur].next
			continue
		}
		t.InsertBefore(parent, b, cur)
	}
}

// applyButtonDefaults gives a scroll button the look of a button element
// wherever no rule set the property: an inline-block with a 2px outset
// border, 1px 6px padding, border-box sizing and centred text.
func applyButtonDefaults(s *Style, declared []string) {
	has := func(prefix string) bool {
		for _, d := range declared {
			if len(d) >= len(prefix) && d[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}
	if !has("display") && s.Display == DisplayInline {
		s.Display = DisplayInlineBlock
	}
	if !has("box-sizing") {
		s.BoxSizing = BoxSizingBorder
	}
	if !has("text-align") {
		s.TextAlign = TextAlignCenter
	}
	if !has("color") {
		s.Color = rgb8(0, 0, 0)
	}
	if !has("background") {
		s.BackgroundColor = rgb8(239, 239, 239)
	}
	for i, side := range [4]string{"top", "right", "bottom", "left"} {
		if !has("border-" + side) {
			s.BorderStyle[i] = BorderOutset
			s.BorderWidth[i] = 2
			s.BorderColor[i] = rgb8(118, 118, 118)
		}
		if !has("padding") && !has("padding-"+side) {
			if i%2 == 0 {
				s.Padding[i] = PxLength(1)
			} else {
				s.Padding[i] = PxLength(6)
			}
		}
	}
}

// lastScrollButton returns the last of element id's scroll buttons that makes
// a box, or NoNode.
func (p *Page) lastScrollButton(id NodeID) NodeID {
	t := p.tree
	n := &t.nodes[id]
	for i := len(n.cd().psb) - 1; i >= 0; i-- {
		if b := n.cd().psb[i]; b != NoNode && t.valid(b) && t.nodes[b].style != nil && t.nodes[b].style.Display != DisplayNone && t.nodes[b].parent == n.parent {
			return b
		}
	}
	return NoNode
}

// applyDisabledButtonLook fades a scroll button that cannot scroll as a
// disabled button is faded, wherever no rule set the property.
func applyDisabledButtonLook(s *Style, declared []string) {
	has := func(prefix string) bool {
		for _, d := range declared {
			if len(d) >= len(prefix) && d[:len(prefix)] == prefix {
				return true
			}
		}
		return false
	}
	if !has("color") {
		s.Color = rgba8(16, 16, 16, 0.3)
	}
	if !has("background") {
		s.BackgroundColor = rgba8(239, 239, 239, 0.3)
	}
	for i, side := range [4]string{"top", "right", "bottom", "left"} {
		if !has("border-" + side) {
			s.BorderColor[i] = rgba8(118, 118, 118, 0.3)
		}
	}
}

// applyButtonFocusRing gives a scroll button that has keyboard focus the ring
// a form button gets (outline: auto, 1px, near black), unless a rule set an
// outline. A scroll marker draws no ring, as observed in browsers.
func applyButtonFocusRing(s *Style, declared []string) {
	for _, d := range declared {
		if len(d) >= 7 && d[:7] == "outline" {
			return
		}
	}
	s.Paint.Outline = OutlineSpec{Style: BorderSolid, Width: 1, Color: rgb8(16, 16, 16), Auto: true}
}

// docHasScrollButtonRules reports whether any author rule of doc mentions a
// ::scroll-button() pseudo-element, or the document has shadow trees whose
// sheets this scan does not follow.
func docHasScrollButtonRules(doc *onehtml.Document) bool {
	if doc.HasShadowRoots() {
		return true
	}
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			if strings.Contains(asciiLower(r.Selector()), "scroll-button") {
				return true
			}
		}
	}
	return false
}
