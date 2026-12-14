package onerender

import "sort"

// A host can show its own option picker for a select (HTML Standard section
// 4.10.7 leaves the popup to the user agent): the page asks it where it would
// open its drop-down, and for a multiple select that is pressed without
// Shift or Control, and commits the answer as a user's pick.

// SelectOption is one option of a [SelectRequest].
type SelectOption struct {
	// Label is the text the option shows (its label attribute, else its
	// text with white space collapsed).
	Label string
	// Value is the option's value.
	Value string
	// Disabled is true for a disabled option, or one inside a disabled
	// optgroup.
	Disabled bool
	// Group is the label of the optgroup holding the option, "" outside one.
	Group string
	// Selected is true when the option is selected now.
	Selected bool
}

// SelectRequest is what a select asks the host's picker for.
type SelectRequest struct {
	// Select is the select element that asked.
	Select NodeID
	// Options lists its options in tree order.
	Options []SelectOption
	// Selected is the index of the first selected option, -1 for none.
	Selected int
	// Multiple is true for a select with the multiple attribute.
	Multiple bool
	// Rect is the select's border box in viewport px.
	Rect Rect
}

// SelectPicker shows the host's option picker. It is called inside the call
// that pressed or keyed the select, so it may block on the host's UI. It
// returns the indexes of the options the user picked and true, which the page
// commits as [Page.ChooseSelectOptions] does; false means the host did not
// take the request, and the page opens its own list. For a host that
// answers later, return false and call ChooseSelectOptions when the user
// has chosen.
type SelectPicker func(SelectRequest) ([]int, bool)

// SetSelectPicker sets the host's option picker for select elements. A nil
// picker removes it, and the page's own drop-down and list serve again.
func (p *Page) SetSelectPicker(fn SelectPicker) { p.formsOf().selectPicker = fn }

// selectRequest describes a select for the host.
func (p *Page) selectRequest(id NodeID, c *ctl) SelectRequest {
	t := p.tree
	opts := p.selectOptions(id)
	req := SelectRequest{Select: id, Selected: -1, Multiple: t.attrBool(id, "multiple")}
	req.Options = make([]SelectOption, len(opts))
	sel := map[int]bool{}
	for _, i := range c.selSet {
		sel[i] = true
	}
	for i, o := range opts {
		so := SelectOption{Label: p.optionLabel(o), Value: p.optionValue(o), Disabled: p.Disabled(o), Selected: sel[i]}
		if par := t.Parent(o); par != NoNode && t.Tag(par) == "optgroup" {
			so.Group, _ = t.Attr(par, "label")
		}
		req.Options[i] = so
		if so.Selected && req.Selected < 0 {
			req.Selected = i
		}
	}
	if r, ok := p.BoundingClientRect(id); ok {
		req.Rect = r
	}
	return req
}

// hostPicksSelect asks the host's picker for the select and commits its
// answer; it reports whether the host took the request.
func (p *Page) hostPicksSelect(id NodeID, c *ctl) bool {
	fn := p.formsOf().selectPicker
	if fn == nil || p.Disabled(id) {
		return false
	}
	picks, ok := fn(p.selectRequest(id, c))
	if !ok {
		return false
	}
	p.ChooseSelectOptions(id, picks)
	return true
}

// ChooseSelectOptions commits a host's pick for a select as a user's choice:
// exactly the options at indices become selected (the first enabled one for a
// select without multiple) and input then change fire when the selection
// differs. A disabled option keeps the state it had. It returns false, and
// changes nothing, for an element that is not a select, a disabled select, or
// (for a select without multiple) a pick naming no option that can be
// chosen. A multiple select takes an empty pick as deselecting every option
// that is not disabled.
func (p *Page) ChooseSelectOptions(id NodeID, indices []int) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || (c.kind != ckSelectMenu && c.kind != ckSelectList) || p.Disabled(id) {
		return false
	}
	opts := p.selectOptions(id)
	multi := p.tree.attrBool(id, "multiple")
	var set []int
	seen := map[int]bool{}
	for _, i := range indices {
		if i < 0 || i >= len(opts) || p.Disabled(opts[i]) || seen[i] {
			continue
		}
		seen[i] = true
		set = append(set, i)
		if !multi {
			break
		}
	}
	if len(set) == 0 && !multi {
		return false
	}
	if multi {
		for _, i := range c.selSet {
			if i >= 0 && i < len(opts) && p.Disabled(opts[i]) && !seen[i] {
				set = append(set, i)
			}
		}
	}
	sort.Ints(set)
	if p.in().open == id {
		p.in().open = NoNode
	}
	if equalInts(set, c.selSet) {
		return true
	}
	c.selSet = set
	c.selIndex = -1
	if len(set) > 0 {
		c.selIndex = set[0]
	}
	c.selDirty = true
	p.in().lineAnchor[id] = c.selIndex
	p.afterSelect(id, c, true)
	return true
}
