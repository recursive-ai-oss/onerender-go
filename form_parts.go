package onerender

import "math"

// Parts of the date, colour and suggestion faces for [Page.ControlPart].
const (
	// ControlPartColorSwatchWrapper is the box inside a colour input's
	// padding that holds the swatch; ControlPartColorSwatch is the coloured
	// part inside it.
	ControlPartColorSwatchWrapper = "-webkit-color-swatch-wrapper"
	ControlPartColorSwatch        = "-webkit-color-swatch"
	// ControlPartPickerIndicator is the button that opens a picker or the
	// suggestions, at the end of a date, time or suggestion-bearing input.
	ControlPartPickerIndicator = "-webkit-calendar-picker-indicator"
	// ControlPartDecorationContainer is the row that holds the buttons at the
	// end of a text-like input with suggestions.
	ControlPartDecorationContainer = "-webkit-textfield-decoration-container"
	// ControlPartSpinButton is the stepper of a number input;
	// ControlPartSearchCancel the clear button of a search input.
	ControlPartSpinButton   = "-webkit-inner-spin-button"
	ControlPartSearchCancel = "-webkit-search-cancel-button"
)

// The parts of a date or time face: the editing area, the row of fields in
// it, and each field.
const (
	ControlPartDateEdit          = "-webkit-datetime-edit"
	ControlPartDateFieldsWrapper = "-webkit-datetime-edit-fields-wrapper"
	ControlPartDateMonthField    = "-webkit-datetime-edit-month-field"
	ControlPartDateDayField      = "-webkit-datetime-edit-day-field"
	ControlPartDateYearField     = "-webkit-datetime-edit-year-field"
	ControlPartDateHourField     = "-webkit-datetime-edit-hour-field"
	ControlPartDateMinuteField   = "-webkit-datetime-edit-minute-field"
	ControlPartDateSecondField   = "-webkit-datetime-edit-second-field"
	ControlPartDateMilliField    = "-webkit-datetime-edit-millisecond-field"
	ControlPartDateAMPMField     = "-webkit-datetime-edit-ampm-field"
	ControlPartDateWeekField     = "-webkit-datetime-edit-week-field"
)

var dtFieldParts = [fCount]string{
	fMonth: ControlPartDateMonthField, fDay: ControlPartDateDayField, fYear: ControlPartDateYearField,
	fHour: ControlPartDateHourField, fMinute: ControlPartDateMinuteField, fSecond: ControlPartDateSecondField,
	fMilli: ControlPartDateMilliField, fAMPM: ControlPartDateAMPMField, fWeek: ControlPartDateWeekField,
}

// dateFacePart returns a part of a date or time face.
func (p *Page) dateFacePart(id NodeID, c *ctl, part string) (Rect, bool) {
	s := c.dt
	cr, ok := p.contentRect(id)
	if !ok {
		return Rect{}, false
	}
	gap, ind := s.gap, s.ind
	edit := Rect{cr.X, cr.Y + (cr.H-s.editH)/2, cr.W - gap - ind, s.editH}
	switch part {
	case ControlPartPickerIndicator:
		return Rect{cr.X + cr.W - ind, cr.Y + (cr.H-ind)/2, ind, ind}, true
	case ControlPartDateEdit:
		return edit, true
	case ControlPartDateFieldsWrapper:
		if len(s.fields) == 0 {
			return Rect{}, false
		}
		hi := math.Inf(-1)
		for _, pi := range s.fields {
			if r, ok := p.BoundingClientRect(c.parts[pi]); ok {
				hi = math.Max(hi, r.X+r.W)
			}
		}
		if math.IsInf(hi, -1) {
			return Rect{}, false
		}
		// the row starts at the edge of the editing area, before the first
		// literal (the "Week " of a week)
		first := edit.X
		return Rect{first, edit.Y, hi - first, edit.H}, true
	}
	for fi, pi := range s.fields {
		g := s.segs[pi]
		if dtFieldParts[g.field] != part {
			continue
		}
		_ = fi
		r, ok := p.BoundingClientRect(c.parts[pi])
		if !ok {
			return Rect{}, false
		}
		return Rect{r.X, edit.Y, r.W, edit.H - 1}, true
	}
	return Rect{}, false
}

// hasDecoration reports whether an input's face has the decoration parts:
// it is text-like and offers suggestions.
func (p *Page) hasDecoration(id NodeID, c *ctl) bool {
	return c.kind == ckText && c.dt == nil && len(p.datalistOptions(id, c)) > 0
}

// facePart returns the parts of the colour, date, time and suggestion faces.
func (p *Page) facePart(id NodeID, c *ctl, part string) (Rect, bool) {
	st := p.tree.nodes[id].style
	if st == nil {
		return Rect{}, false
	}
	switch {
	case c.kind == ckColor:
		// The wrapper fills the content box; the swatch is the wrapper less
		// 4px above and below and 2px at the sides.
		r, ok := p.contentRect(id)
		if !ok {
			return Rect{}, false
		}
		look, styled := p.swatchLookOf(id)
		switch part {
		case ControlPartColorSwatchWrapper:
			return r, true
		case ControlPartColorSwatch:
			if styled {
				return look.swatch(r), true
			}
			z := st.effZoom()
			return Rect{r.X + 2*z, r.Y + 4*z, math.Max(0, r.W-4*z), math.Max(0, r.H-8*z)}, true
		}
	case c.dt != nil:
		return p.dateFacePart(id, c, part)
	case p.hasDecoration(id, c):
		cr, ok := p.contentRect(id)
		if !ok {
			return Rect{}, false
		}
		// The buttons are 1.33984em square (less 1/64 px wide), and the row
		// is as tall as they are, centred on the content box.
		h := math.Round(st.FontSize*1.33984375*64) / 64
		w := h - 1.0/64
		y := cr.Y + (cr.H-h)/2
		rtl := st.Direction == DirectionRTL
		spin := 0.0
		if c.typ == "number" {
			spin = 15
		}
		ix := cr.X + cr.W - spin - w
		if rtl {
			ix = cr.X
		}
		switch part {
		case ControlPartDecorationContainer:
			return Rect{cr.X, y, cr.W, h}, true
		case ControlPartPickerIndicator:
			return Rect{ix, y, w, h}, true
		case ControlPartSpinButton:
			if spin > 0 {
				return Rect{cr.X + cr.W - spin, y, spin, h}, true
			}
		case ControlPartSearchCancel:
			if c.typ == "search" {
				x := ix - 3 - 11
				if rtl {
					x = ix + w + 3
				}
				return Rect{x, cr.Y + (cr.H-11)/2, 11, 11}, true
			}
		}
	}
	return Rect{}, false
}
