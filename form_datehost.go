package onerender

// A host can show its own date and time picker, as a phone does (HTML Standard
// section 4.10.5.1.7 to 4.10.5.1.11 leave the picker to the user agent): the
// page asks it when a date, time, month, week or datetime-local input would
// open its popup, and commits the answer as a user's choice.

// DateTimeRequest is what a date or time input asks the host's picker for.
type DateTimeRequest struct {
	// Input is the input element that asked.
	Input NodeID
	// Type is the input's type: "date", "time", "month", "week" or
	// "datetime-local".
	Type string
	// Value is the input's value in the form HTML defines for its type, ""
	// when empty.
	Value string
	// Min, Max and Step are the input's attributes of those names, "" when
	// absent.
	Min, Max, Step string
	// Rect is the input's border box in viewport px.
	Rect Rect
}

// DateTimePicker shows the host's date or time picker. It is called inside the
// call that pressed or keyed the input, so it may block on the host's UI. It
// returns the value the user chose, in the form of the input's type ("" clears
// it), and true, which the page commits as [Page.ChooseDateTime] does; false
// means the host did not take the request, and the page opens its own popup.
// For a host that answers later, return false and call ChooseDateTime when the
// user has chosen.
type DateTimePicker func(DateTimeRequest) (string, bool)

// SetDateTimePicker sets the host's picker for date and time inputs. A nil
// picker removes it, and the page's own popup serves again.
func (p *Page) SetDateTimePicker(fn DateTimePicker) { p.formsOf().datePicker = fn }

// hostPicksDate asks the host's picker for the input and commits its answer;
// it reports whether the host took the request.
func (p *Page) hostPicksDate(id NodeID, c *ctl) bool {
	fn := p.formsOf().datePicker
	if fn == nil || c.dt == nil {
		return false
	}
	t := p.tree
	req := DateTimeRequest{Input: id, Type: c.typ, Value: c.value}
	req.Min, _ = t.Attr(id, "min")
	req.Max, _ = t.Attr(id, "max")
	req.Step, _ = t.Attr(id, "step")
	if r, ok := p.BoundingClientRect(id); ok {
		req.Rect = r
	}
	v, ok := fn(req)
	if !ok {
		return false
	}
	p.ChooseDateTime(id, v)
	return true
}

// ChooseDateTime commits a host's pick for a date or time input as a user's
// choice: the value becomes v and input then change fire when it differs from
// the old one. An empty v clears the input, and so does a v that is not a
// valid value for its type, as setting the value of such an input does (HTML
// Standard section 4.10.5.1.7, value sanitization algorithm); min, max and
// step do not take part. It returns false, and changes nothing, for an
// element that is not a date or time input or one that is disabled or
// read-only.
func (p *Page) ChooseDateTime(id NodeID, v string) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || c.dt == nil || p.Disabled(id) || p.tree.attrBool(id, "readonly") {
		return false
	}
	nv := ""
	if v != "" {
		nv = sanitizeDateTime(c.dt.kind, v)
	}
	if p.in().open == id {
		p.in().open = NoNode
	}
	old := c.value
	c.dt.load(nv)
	// Fields cannot show every valid value (seconds the step does not ask
	// for): the value is what was chosen.
	if nv != "" {
		if got := c.dt.value(); got != nv {
			c.value = old // let the change below see a difference
		}
	}
	if nv != c.dt.value() && nv != "" {
		c.value, c.dirty = nv, true
		p.touchControl(id, c)
		if nv != old {
			p.dispatchTrusted(id, "input", true, false, nil)
			p.dispatchTrusted(id, "change", true, false, nil)
		}
		return true
	}
	p.fieldsChanged(id, c)
	return true
}
