package onerender

// A style change that only recolours a box or changes its opacity leaves
// every size, position and line break as it was: layout never reads a colour
// or an opacity (CSS 2.2 chapters 8 to 10 and CSS Text 3 take their measures
// from lengths, fonts and text; CSS Color 4 section 3.2 makes opacity a
// compositing effect). Outlines take no space and never move anything
// (CSS UI 4 section 4.1: they do not affect layout), and a transform moves
// only the painted box (CSS Transforms 1 section 2) once the box already has
// one, because having a transform is what makes it a containing block and a
// stacking context. Such a change swaps the box's style and asks for a
// paint, with no relayout and no reshaping of its text.

// paintOnlyStyleChange reports whether b differs from a only in colours that
// layout does not read: the text colour and fill, the background colour, the
// outline colour, width and offset, the text decoration colour, the opacity,
// and a transform that replaces another one.
func paintOnlyStyleChange(a, b *Style) bool {
	x := *a
	x.Color = b.Color
	x.TextFill, x.HasTextFill = b.TextFill, b.HasTextFill
	x.BackgroundColor = b.BackgroundColor
	x.Paint.Outline = b.Paint.Outline
	x.Paint.Deco.Color = b.Paint.Deco.Color
	x.Opacity = b.Opacity
	if a.Transform != b.Transform {
		if a.Transform == "" || b.Transform == "" || indexOf(a.Transform, motionToken) >= 0 || indexOf(b.Transform, motionToken) >= 0 {
			return false
		}
		x.Transform = b.Transform
	}
	return eqStyle(&x, b)
}

// recolourInPlace applies a style change that paintOnlyStyleChange accepted
// to box without laying out again. It returns false, changing nothing, when
// the box or something below it holds state laid out from the old style: a
// ::first-line or ::first-letter style (their text takes the box's colours
// when laid out), a list marker, a form control, paged output, or a text box
// whose style was made from the box's and so has to follow it.
func (p *Page) recolourInPlace(box *Box, old, nw *Style) bool {
	if p.paged != nil || !p.recolourControlsOK(box) {
		return false
	}
	if box.Kind != BoxBlock || !box.built || box.Anonymous || box.cd().marker != nil || old.Display == DisplayListItem {
		return false
	}
	// The first-line and first-letter styles of an ancestor reach this box's
	// first block; a text colour laid out under them was compared with the
	// box's own.
	for a := box; a != nil; a = a.Parent {
		if a.Style != nil && (a.Style.firstLine != nil || a.Style.firstLetter != nil) {
			return false
		}
	}
	var moved *Fragment
	if old.Transform != nw.Transform {
		if moved = p.transformPatchFragment(box, nw); moved == nil {
			return false
		}
	}
	// Text does not inherit outlines, transforms or opacity, so when the
	// colours its style carries are unchanged it needs nothing here.
	textSame := old.Color == nw.Color && old.TextFill == nw.TextFill && old.HasTextFill == nw.HasTextFill && old.Paint.Deco.Color == nw.Paint.Deco.Color
	// Decide before touching anything: text of the box and the anonymous
	// boxes around it share its style or inherit from it.
	var buf [16]*Box
	stack := append(buf[:0], box)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range b.Children {
			switch {
			case c.Kind == BoxText:
				if !textSame && c.Style != old && c.Style != nil && c.Style.Color == old.Color && c.Style.TextFill == old.TextFill {
					return false // a style made from the box's by some other path
				}
			case c.Anonymous:
				if c.Style == nil || c.Style.Color != old.Color || c.Style.TextFill != old.TextFill || c.Style.HasTextFill != old.HasTextFill {
					return false
				}
				stack = append(stack, c)
			}
		}
	}
	stack = append(stack[:0], box)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range b.Children {
			switch {
			case c.Kind == BoxText:
				if c.Style == old {
					c.Style = nw
				}
			case c.Anonymous:
				c.Style.Color = nw.Color
				c.Style.TextFill, c.Style.HasTextFill = nw.TextFill, nw.HasTextFill
				stack = append(stack, c)
			}
		}
	}
	box.Style = nw
	p.noteRecolour(box, old, nw)
	p.paintGen++
	if moved != nil {
		p.hitGen++ // the box hit-tests at its new place
		// What the ancestors worked out from the old transform is stale: the
		// scrollable overflow they took from it (CSS Overflow 3 section 2.2
		// counts the transformed box) and the node index with its transformed
		// bounds.
		p.dropIndex()
		for a := moved.parent; a != nil; a = a.parent {
			a.ovfOK = false
		}
	}
	return true
}

// recolourControlsOK reports whether a recolouring of box leaves the form
// controls of the page as they are. A control's value text, placeholder and
// parts are separate nodes whose styles the page makes from the control's, so
// a control that has any, or sits inside one that has, is made again; a
// button, checkbox or radio button has none, and draws its face from its own
// style when painted. Controls below the box restyle on their own.
func (p *Page) recolourControlsOK(box *Box) bool {
	if p.forms == nil || len(p.forms.ctls) == 0 {
		return true
	}
	for a := box; a != nil; a = a.Parent {
		if a.Node == NoNode {
			continue
		}
		if c := p.forms.ctls[a.Node]; c != nil {
			switch c.kind {
			case ckButton, ckCheckbox, ckRadio:
			default:
				return false
			}
		}
	}
	return true
}

// transformPatchFragment returns the fragment of box when replacing its
// transform by the one nw holds can be painted without laying out again, and
// nil when it cannot. A transform moves only the painted box, but layout
// reads where it ends up in three places: the scrollable overflow of the
// scroll containers above it (a new scrollbar changes their content width),
// anchor positioning, and a transformed ancestor's own bounds. The change is
// taken only when the box is a single fragment, the page has no anchor
// positioning, no transformed ancestor lies between it and its scroll
// container, and the box stays inside that container's scrollport before and
// after, where it adds nothing to the scrollable overflow.
func (p *Page) transformPatchFragment(box *Box, nw *Style) *Fragment {
	if p.anchorDep || p.root == nil || p.root.scr == nil || !p.laidOut {
		return nil
	}
	var f *Fragment
	stack := append(p.ovfReset[:0], p.root)
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if c.Box == box && c.Kind == FragBox {
			if f != nil {
				p.ovfReset = stack[:0]
				return nil
			}
			f = c
		}
		stack = append(stack, c.Children...)
	}
	p.ovfReset = stack[:0]
	if f == nil || f.Continued || f.Resumed || f.parent == nil {
		return nil
	}
	old := box.Style
	r0 := childOverflow(f)
	box.Style = nw
	r1 := childOverflow(f)
	box.Style = old
	for a := f.parent; a != nil; a = a.parent {
		if a.scr != nil {
			sd := a.scr
			if inScrollport(r0, sd) && inScrollport(r1, sd) {
				return f
			}
			return nil
		}
		if a.Box != nil && a.Kind == FragBox && a.Box.Style.Transform != "" {
			return nil
		}
		r0.X, r0.Y, r1.X, r1.Y = r0.X+a.X, r0.Y+a.Y, r1.X+a.X, r1.Y+a.Y
	}
	return nil
}

// inScrollport reports whether r, in the coordinates of a scroll container's
// fragment, lies within its scrollport.
func inScrollport(r Rect, sd *scrollData) bool {
	return r.X >= sd.cx && r.Y >= sd.cy && r.X+r.W <= sd.cx+sd.cw && r.Y+r.H <= sd.cy+sd.ch
}
