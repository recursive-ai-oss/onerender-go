package onerender

// A style change that only recolours a box or changes its opacity leaves
// every size, position and line break as it was: layout never reads a colour
// or an opacity (CSS 2.2 chapters 8 to 10 and CSS Text 3 take their measures
// from lengths, fonts and text; CSS Color 4 section 3.2 makes opacity a
// compositing effect). Such a change swaps the box's style and asks for a
// paint, with no relayout and no reshaping of its text.

// paintOnlyStyleChange reports whether b differs from a only in colours that
// layout does not read: the text colour and fill, the background colour, the
// outline colour, the text decoration colour and the opacity.
func paintOnlyStyleChange(a, b *Style) bool {
	x := *a
	x.Color = b.Color
	x.TextFill, x.HasTextFill = b.TextFill, b.HasTextFill
	x.BackgroundColor = b.BackgroundColor
	x.Paint.Outline.Color = b.Paint.Outline.Color
	x.Paint.Deco.Color = b.Paint.Deco.Color
	x.Opacity = b.Opacity
	return eqStyle(&x, b)
}

// recolourInPlace applies a style change that paintOnlyStyleChange accepted
// to box without laying out again. It returns false, changing nothing, when
// the box or something below it holds state laid out from the old style: a
// ::first-line or ::first-letter style (their text takes the box's colours
// when laid out), a list marker, a form control, paged output, or a text box
// whose style was made from the box's and so has to follow it.
func (p *Page) recolourInPlace(box *Box, old, nw *Style) bool {
	if p.paged != nil || p.forms != nil && len(p.forms.ctls) > 0 {
		return false
	}
	if box.Kind != BoxBlock || !box.built || box.Anonymous || box.marker != nil || old.Display == DisplayListItem {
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
				if c.Style != old && c.Style != nil && c.Style.Color == old.Color && c.Style.TextFill == old.TextFill {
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
	p.paintGen++
	return true
}
