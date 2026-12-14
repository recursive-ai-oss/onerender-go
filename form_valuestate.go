package onerender

// valueState is what the cascade needs to know about a control whose value
// the user has changed: the markup alone cannot answer :placeholder-shown,
// :valid, :in-range or the user-validity classes once the value differs from
// the attribute.
type valueState struct {
	set   bool // the user changed the control; the fields below apply
	empty bool // the value is empty
	valid bool // the control satisfies its constraints
	// customOnly is set for a control the user has not changed that has a
	// custom validity message: only :invalid and :valid are known.
	customOnly bool
	ranged     bool // the control has a range, so inRange applies
	inRange    bool
}

// noteValueState recomputes a control's valueState after its value or
// checkedness changed and reports whether the state the cascade reads
// differs from before.
func (p *Page) noteValueState(id NodeID, c *ctl) bool {
	old := c.vs
	var v valueState
	switch c.kind {
	case ckText, ckTextarea, ckRange:
		v.set = c.dirty
		if !v.set && c.custom != "" && p.WillValidate(id) {
			// A custom message makes the control invalid whatever the
			// markup says (HTML Standard section 4.10.20.2).
			v.customOnly = true
		}
	case ckCheckbox, ckRadio:
		v.set = c.checkedDirty
	}
	if v.set {
		v.empty = c.value == ""
		valid, flags := p.Validity(id)
		// A control that takes no part in validation matches neither class.
		v.valid = valid || !p.WillValidate(id)
		switch {
		case c.kind == ckRange:
			v.ranged, v.inRange = true, true
		case c.kind == ckText && (c.typ == "number" || c.dt != nil):
			v.ranged = true
			v.inRange = !flags.Has(ValidityRangeUnderflow) && !flags.Has(ValidityRangeOverflow)
		}
	}
	c.vs = v
	return old != v
}
