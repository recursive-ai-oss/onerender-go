package onerender

import "sort"

// SetOptionSelected sets the selectedness of an option as script does
// (HTMLOptionElement.selected): no event fires. Selecting an option of a
// select without multiple deselects the others; deselecting the selected
// option of such a select leaves the first option that is not disabled
// selected, as the select's reset algorithm does (HTML Standard section
// 4.10.7). Elements that are not options inside a select are ignored.
func (p *Page) SetOptionSelected(option NodeID, selected bool) {
	p.refreshControls()
	if !p.tree.valid(option) || p.tree.nodes[option].tag != "option" {
		return
	}
	sel := p.optionSelect(option)
	c := p.control(sel)
	if sel == NoNode || c == nil {
		return
	}
	opts := p.selectOptions(sel)
	idx := -1
	for i, o := range opts {
		if o == option {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	multi := p.tree.attrBool(sel, "multiple")
	set := append([]int(nil), c.selSet...)
	has := false
	for _, i := range set {
		if i == idx {
			has = true
		}
	}
	switch {
	case multi && selected && !has:
		set = append(set, idx)
	case multi && !selected && has:
		out := set[:0]
		for _, i := range set {
			if i != idx {
				out = append(out, i)
			}
		}
		set = out
	case !multi && selected:
		set = []int{idx}
	case !multi && !selected && has:
		set = nil
		for i, o := range opts {
			if !p.Disabled(o) {
				set = []int{i}
				break
			}
		}
	}
	sort.Ints(set)
	c.selSet = set
	c.selIndex = -1
	if len(set) > 0 {
		c.selIndex = set[0]
	}
	c.selDirty = true
	p.afterSelect(sel, c, false)
}

// ShowPicker opens the picker or suggestion list of a control, as
// HTMLInputElement.showPicker does for a date, time, month, week,
// datetime-local or colour input and for a text input with a datalist. A
// picker that is open closes first. It returns false, and opens nothing,
// for a disabled or read-only control and for one that has no picker.
func (p *Page) ShowPicker(id NodeID) bool {
	p.refreshControls()
	c := p.control(id)
	if c == nil || !p.hasPopup(id, c) {
		return false
	}
	p.closePopup()
	p.openPopup(id, c)
	return p.in().open == id
}

// ClosePicker closes the open picker or suggestion list, if any, as the
// Escape key does, without the key's events. It reports whether a picker was
// open.
func (p *Page) ClosePicker() bool {
	open := p.in().open != NoNode
	p.closePopup()
	return open
}
