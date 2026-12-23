package onerender

import (
	"iter"
	"strconv"
)

// Form submission (HTML Standard section 4.10.21): a submit nobody canceled
// builds the entry list, fires formdata so listeners can add entries, and
// hands the final list to the host.

// FormEntry is one entry of a form's entry list: a name with a string value,
// or with a file.
type FormEntry struct {
	// Name is the entry's name.
	Name string
	// Value is the string value of an entry that is not a file, with the
	// line breaks of the control's value.
	Value string
	// File is the file of a file input's entry, nil for string entries. An
	// input with no file gives one entry with an empty file name.
	File *File
}

// FormData is the entry list a formdata event carries. Listeners append
// entries before the event ends.
type FormData struct{ entries []FormEntry }

// Append adds a string entry. Line breaks stay as given: normalizing them to
// CRLF is the job of the encoding a host picks (HTML Standard section
// 4.10.21.7), and browsers' formdata events show them unchanged.
func (f *FormData) Append(name, value string) {
	f.entries = append(f.entries, FormEntry{Name: name, Value: value})
}

// AppendFile adds a file entry.
func (f *FormData) AppendFile(name string, file File) {
	f.entries = append(f.entries, FormEntry{Name: name, File: &file})
}

// Has reports whether an entry has the name, string or file.
func (f *FormData) Has(name string) bool {
	for _, e := range f.entries {
		if e.Name == name {
			return true
		}
	}
	return false
}

// Set replaces the first entry with the name by a string entry with the value
// and removes the other entries with that name; with none it appends one, as
// FormData.set does.
func (f *FormData) Set(name, value string) { f.set(FormEntry{Name: name, Value: value}) }

// SetFile is Set with a file entry.
func (f *FormData) SetFile(name string, file File) { f.set(FormEntry{Name: name, File: &file}) }

func (f *FormData) set(ne FormEntry) {
	out := f.entries[:0]
	done := false
	for _, e := range f.entries {
		if e.Name != ne.Name {
			out = append(out, e)
		} else if !done {
			out = append(out, ne)
			done = true
		}
	}
	clear(f.entries[len(out):])
	f.entries = out
	if !done {
		f.entries = append(f.entries, ne)
	}
}

// Delete removes every entry with the name.
func (f *FormData) Delete(name string) {
	out := f.entries[:0]
	for _, e := range f.entries {
		if e.Name != name {
			out = append(out, e)
		}
	}
	clear(f.entries[len(out):])
	f.entries = out
}

// FormValue is the value of a form entry: the string for an entry that is not
// a file, or the file (File non-nil, Value empty).
type FormValue struct {
	Value string
	File  *File
}

// All returns the entries in order as name and value pairs, without copying
// the list. The list must not change while the loop runs.
func (f *FormData) All() iter.Seq2[string, FormValue] {
	return func(yield func(string, FormValue) bool) {
		for _, e := range f.entries {
			if !yield(e.Name, FormValue{Value: e.Value, File: e.File}) {
				return
			}
		}
	}
}

// Entries returns a copy of the entries in order.
func (f *FormData) Entries() []FormEntry { return append([]FormEntry(nil), f.entries...) }

// Len returns the number of entries.
func (f *FormData) Len() int { return len(f.entries) }

// Get returns the value of the first string entry with the name.
func (f *FormData) Get(name string) (string, bool) {
	for _, e := range f.entries {
		if e.Name == name && e.File == nil {
			return e.Value, true
		}
	}
	return "", false
}

// GetAll returns the values of the string entries with the name.
func (f *FormData) GetAll(name string) []string {
	var out []string
	for _, e := range f.entries {
		if e.Name == name && e.File == nil {
			out = append(out, e.Value)
		}
	}
	return out
}

// FormSubmission is a submission the host is to carry out: the form's
// destination as its attributes give it, and the entries after the formdata
// listeners ran.
type FormSubmission struct {
	// Form is the form element, Submitter the button that submitted it (NoNode
	// for an implicit submission without one).
	Form, Submitter NodeID
	// Action is the action attribute (the submitter's formaction wins), as
	// written; Method is get or post; Enctype and Target as written, with the
	// form-prefixed attributes of the submitter taking precedence.
	Action, Method, Enctype, Target string
	// Entries is the entry list.
	Entries []FormEntry
}

// SubmitHandler receives a form submission for the host to carry out; see
// [Page.SetSubmitHandler]. It is called on the goroutine that drives the page.
type SubmitHandler func(FormSubmission)

// SetSubmitHandler sets the function that receives a submission no submit
// listener canceled and no method=dialog form took. The page navigates
// nowhere: carrying the submission out is the host's. nil removes it.
func (p *Page) SetSubmitHandler(fn SubmitHandler) { p.lay().submit = fn }

// submitForm is the submit algorithm after the user chose to submit (HTML
// Standard section 4.10.21.3): the submit event fires, and unless a listener
// canceled it a dialog form closes its dialog, any other builds its entries.
func (p *Page) submitForm(form, submitter NodeID) {
	if !p.dispatchTrusted(form, EventSubmit, true, true, func(e *Event) { e.Submitter = submitter }) {
		return
	}
	// what the submit listeners changed counts; a form they took out of the
	// document submits nothing
	p.syncAfterListeners()
	t := p.tree
	if !t.attached(form) {
		return
	}
	pick := func(sub, own string) string {
		if submitter != NoNode {
			if v, ok := t.Attr(submitter, sub); ok {
				return v
			}
		}
		v, _ := t.Attr(form, own)
		return v
	}
	method := asciiLower(trimHTMLSpace(pick("formmethod", "method")))
	switch method {
	case "post", "dialog":
	default:
		method = "get"
	}
	if method == "dialog" {
		// The nearest dialog ancestor closes with the submitter's value.
		for a := t.nodes[form].parent; a != NoNode && t.valid(a); a = t.nodes[a].parent {
			if t.nodes[a].tag == "dialog" {
				result, set := "", false
				if submitter != NoNode {
					result, set = p.submitterValue(submitter), true
				}
				p.closeDialog(a, result, set, closeSubmit)
				return
			}
		}
		return
	}
	fd := &FormData{}
	p.entryList(form, submitter, fd)
	p.dispatchTrusted(form, EventFormData, true, false, func(e *Event) { e.FormData = fd })
	if h := p.lay().submit; h != nil {
		h(FormSubmission{
			Form: form, Submitter: submitter,
			Action: pick("formaction", "action"), Method: method,
			Enctype: pick("formenctype", "enctype"), Target: pick("formtarget", "target"),
			Entries: fd.Entries(),
		})
	}
}

// submitterValue is the value of a submit button.
func (p *Page) submitterValue(id NodeID) string {
	v, ok := p.tree.Attr(id, "value")
	if !ok && p.control(id) != nil && p.control(id).kind == ckInputButton {
		return "Submit"
	}
	return v
}

// entryList constructs the entry list of a form (HTML Standard section
// 4.10.21.4): the submittable elements it owns, in tree order, with disabled
// ones, unchecked boxes and every button but the submitter left out.
func (p *Page) entryList(form, submitter NodeID, fd *FormData) {
	t := p.tree
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !t.valid(n) {
			continue
		}
		if t.nodes[n].kind == NodeElement && !t.nodes[n].synth && t.nodes[n].tag != "datalist" {
			if c := p.control(n); c != nil && p.formOwner(n) == form {
				p.controlEntries(n, c, submitter, fd)
			}
		}
		if t.nodes[n].tag == "datalist" {
			continue
		}
		var kids []NodeID
		for ch := t.nodes[n].first; ch != NoNode; ch = t.nodes[ch].next {
			kids = append(kids, ch)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
}

func (p *Page) controlEntries(n NodeID, c *ctl, submitter NodeID, fd *FormData) {
	t := p.tree
	switch c.kind {
	case ckFieldset, ckOption, ckOptgroup, ckProgress, ckMeter:
		return
	}
	if p.Disabled(n) {
		return
	}
	name, _ := t.Attr(n, "name")
	switch c.kind {
	case ckButton, ckInputButton:
		if n != submitter || name == "" {
			return
		}
		if c.kind == ckInputButton && c.typ != "submit" {
			return
		}
		fd.Append(name, p.submitterValue(n))
		return
	case ckImage:
		if n != submitter {
			return
		}
		pre := ""
		if name != "" {
			pre = name + "."
		}
		fd.Append(pre+"x", strconv.Itoa(c.imageX))
		fd.Append(pre+"y", strconv.Itoa(c.imageY))
		return
	}
	if name == "" {
		return
	}
	switch c.kind {
	case ckCheckbox, ckRadio:
		if !c.checked {
			return
		}
		v, ok := t.Attr(n, "value")
		if !ok {
			v = "on"
		}
		fd.Append(name, v)
	case ckFile:
		if len(c.files) == 0 {
			fd.AppendFile(name, File{Type: "application/octet-stream"})
		}
		for _, f := range c.files {
			if f.RelativePath != "" {
				f.Name = f.RelativePath
			}
			fd.AppendFile(name, f)
		}
	case ckSelectMenu, ckSelectList:
		opts := p.selectOptions(n)
		for _, i := range c.selSet {
			if i >= 0 && i < len(opts) && !p.Disabled(opts[i]) {
				fd.Append(name, p.optionValue(opts[i]))
			}
		}
	case ckHidden:
		v, _ := t.Attr(n, "value")
		if name == "_charset_" {
			v = "UTF-8"
		}
		fd.Append(name, v)
	default:
		fd.Append(name, c.reported())
		if d, _ := t.Attr(n, "dirname"); d != "" && (c.kind == ckTextarea || c.kind == ckText && c.dt == nil) {
			dir := "ltr"
			if p.styleDirRTL(n) {
				dir = "rtl"
			}
			fd.Append(d, dir)
		}
	}
}
