package onerender

import (
	"math"
	"strconv"
	"strings"
)

// Constraint validation reporting (HTML Standard section 4.10.20): custom
// validity, the validation message, checking and reporting a control, form or
// fieldset, and the bubble that shows the message under the first control
// that failed.

// ValidityCustomError is the flag a control has while its custom validity
// message is not empty ([Page.SetCustomValidity]).
const ValidityCustomError ValidityFlags = 1 << 9

// SetCustomValidity sets the custom validity message of a control. A
// non-empty message makes the control invalid with the [ValidityCustomError]
// flag and is its validation message; the empty string clears it. The message
// survives a form reset. Other elements ignore it.
func (p *Page) SetCustomValidity(id NodeID, msg string) {
	p.refreshControls()
	if c := p.control(id); c != nil && c.custom != msg {
		c.custom = msg
		p.noteValueState(id, c)
		p.restyleInteraction()
	}
}

// SetUserInteracted marks a control as one the user has interacted with, which
// makes :user-valid or :user-invalid apply to it from now on (HTML Standard
// section 4.10.20, user interaction validity; Selectors 4). The page does it
// itself when the user changes a control and leaves it or tries to submit its
// form; a host calls it for the user's other ways of touching a control.
func (p *Page) SetUserInteracted(id NodeID) {
	p.refreshControls()
	if c := p.control(id); c != nil && !c.userInter {
		c.userInter = true
		p.restyleInteraction()
	}
}

// UserInteracted reports whether the user has interacted with a control, as
// [Page.SetUserInteracted] marks it.
func (p *Page) UserInteracted(id NodeID) bool {
	if c := p.control(id); c != nil {
		return c.userInter
	}
	return false
}

// CustomValidity returns the message set with [Page.SetCustomValidity].
func (p *Page) CustomValidity(id NodeID) string {
	if c := p.control(id); c != nil {
		return c.custom
	}
	return ""
}

// ValidationMessage returns the message a browser shows for an invalid
// control, in the wording of Chrome's English locale; "" for a control that
// is valid or takes no part in validation (HTML Standard section 4.10.18.3).
// A custom message comes first, then the first failing constraint in the order
// value missing, type mismatch, pattern mismatch, too long, too short, range
// underflow, range overflow, step mismatch, bad input.
func (p *Page) ValidationMessage(id NodeID) string {
	if !p.WillValidate(id) {
		return ""
	}
	valid, f := p.Validity(id)
	if valid {
		return ""
	}
	c := p.control(id)
	t := p.tree
	v := c.value
	switch {
	case f.Has(ValidityCustomError):
		return c.custom
	case f.Has(ValidityValueMissing):
		switch c.kind {
		case ckCheckbox:
			return "Please check this box if you want to proceed."
		case ckRadio:
			return "Please select one of these options."
		case ckFile:
			if t.attrBool(id, "multiple") {
				return "Please select one or more files."
			}
			return "Please select a file."
		case ckSelectMenu, ckSelectList:
			return "Please select an item in the list."
		}
		return "Please fill out this field."
	case f.Has(ValidityTypeMismatch):
		if c.typ == "url" {
			return "Please enter a URL."
		}
		return emailMessage(v)
	case f.Has(ValidityPatternMismatch):
		// The title is shown beside the message in a bubble, not in it
		// (observed in browsers).
		return "Please match the requested format."
	case f.Has(ValidityTooLong):
		return "Please shorten this text to " + strconv.Itoa(p.maxLength(id)) + " characters or less (you are currently using " + strconv.Itoa(utf16Len(v)) + " characters)."
	case f.Has(ValidityTooShort):
		mn, _ := hintNonNeg(attrOr(t, id, "minlength"))
		return "Please lengthen this text to " + strconv.Itoa(mn) + " characters or more (you are currently using " + strconv.Itoa(utf16Len(v)) + " characters)."
	case f.Has(ValidityRangeUnderflow):
		if c.dt != nil {
			return "Value must be " + p.boundText(id, c, "min") + " or later."
		}
		return "Value must be greater than or equal to " + p.boundText(id, c, "min") + "."
	case f.Has(ValidityRangeOverflow):
		if c.dt != nil {
			return "Value must be " + p.boundText(id, c, "max") + " or earlier."
		}
		return "Value must be less than or equal to " + p.boundText(id, c, "max") + "."
	case f.Has(ValidityStepMismatch):
		return stepMessage(t, id, v)
	case f.Has(ValidityBadInput):
		if c.typ == "number" {
			return "Please enter a number."
		}
		return "Please enter a valid value."
	}
	return "Please enter a valid value."
}

// emailMessage is Chrome's text for a malformed email address.
func emailMessage(v string) string {
	at := strings.IndexByte(v, '@')
	switch {
	case at < 0:
		return "Please include an '@' in the email address. '" + v + "' is missing an '@'."
	case at == 0:
		return "Please enter a part followed by '@'. '" + v + "' is incomplete."
	case at == len(v)-1:
		return "Please enter a part following '@'. '" + v + "' is incomplete."
	}
	return "Please enter an email address."
}

// boundText writes a min or max attribute as the message shows it: a date as
// mm/dd/yyyy, anything else as written.
func (p *Page) boundText(id NodeID, c *ctl, name string) string {
	v := attrOr(p.tree, id, name)
	if c.dt != nil {
		if s, ok := dateBoundText(c.typ, v); ok {
			return s
		}
		return v
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
		return msgNum(f)
	}
	return v
}

func msgNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// stepMessage names the valid values on both sides of a number that does not
// fit its step.
func stepMessage(t *Tree, id NodeID, v string) string {
	f, ok := parseValidFloat(v)
	if !ok {
		return "Please enter a valid value."
	}
	step := 1.0
	if sv, ok := t.Attr(id, "step"); ok {
		if f2, ok := parseValidFloat(sv); ok && f2 > 0 {
			step = f2
		}
	}
	base, _ := t.numAttr(id, "min")
	lo := base + math.Floor((f-base)/step)*step
	hi := lo + step
	lo, hi = math.Round(lo*1e9)/1e9, math.Round(hi*1e9)/1e9
	if mx, ok := t.numAttr(id, "max"); ok && hi > mx {
		return "Please enter a valid value. The nearest valid value is " + msgNum(lo) + "."
	}
	if mn, ok := t.numAttr(id, "min"); ok && lo < mn {
		return "Please enter a valid value. The nearest valid value is " + msgNum(hi) + "."
	}
	return "Please enter a valid value. The two nearest valid values are " + msgNum(lo) + " and " + msgNum(hi) + "."
}

// candidates lists, in document order, the controls a validity check of an
// element covers: the element itself when it is a control, the controls of a
// form, the controls inside a fieldset.
func (p *Page) candidates(id NodeID) []NodeID {
	t := p.tree
	if !t.valid(id) || t.nodes[id].removed {
		return nil
	}
	if p.control(id) != nil && t.nodes[id].tag != "fieldset" {
		return []NodeID{id}
	}
	var out []NodeID
	switch t.nodes[id].tag {
	case "form":
		for i := 1; i < len(t.nodes); i++ {
			n := NodeID(i)
			if !t.nodes[n].removed && p.control(n) != nil && p.formOwner(n) == id {
				out = append(out, n)
			}
		}
	}
	// A fieldset is not a candidate for constraint validation and covers
	// nothing: its checkValidity and reportValidity answer true without
	// events (HTML Standard section 4.10.18.3; observed in browsers).
	return out
}

// CheckValidity checks a control, a form or a fieldset and reports whether
// everything it covers is valid. It fires a cancelable invalid event, which
// does not bubble, at each control that is not, in document order (HTML
// Standard section 4.10.20.3, checkValidity). Other elements are valid.
func (p *Page) CheckValidity(id NodeID) bool {
	p.refreshControls()
	ok := true
	for _, n := range p.candidates(id) {
		if !p.WillValidate(n) {
			continue
		}
		if v, _ := p.Validity(n); !v {
			ok = false
			p.dispatchTrusted(n, "invalid", false, true, nil)
		}
	}
	return ok
}

// ReportValidity is [Page.CheckValidity] followed by what a browser does for
// the user: the first invalid control whose invalid event nobody canceled
// takes focus and the validation bubble shows its message under it
// (HTML Standard section 4.10.21.3.2, interactively validate the constraints).
// A listener that cancels every invalid event keeps both away.
func (p *Page) ReportValidity(id NodeID) bool {
	p.refreshControls()
	first := NoNode
	ok := true
	for _, n := range p.candidates(id) {
		if !p.WillValidate(n) {
			continue
		}
		if v, _ := p.Validity(n); !v {
			ok = false
			if p.dispatchTrusted(n, "invalid", false, true, nil) && first == NoNode {
				first = n
			}
		}
	}
	if first != NoNode {
		p.showValidationBubble(first)
	}
	return ok
}

// ValidationBubble describes the bubble that shows a validation message.
type ValidationBubble struct {
	// Node is the control the bubble points at, and Message the text it shows.
	Node    NodeID
	Message string
	// Rect is the bubble in viewport px: under the control, its left edge
	// level with the control's, kept inside the viewport.
	Rect Rect
	// Lines is the message broken into the lines the bubble shows.
	Lines []string
}

type bubbleState struct {
	node NodeID
	msg  string
}

// Validation bubble metrics in CSS px.
const (
	bubbleGap  = 10.0 // from the control's bottom edge to the bubble (room for its arrow)
	bubblePadX = 12.0
	bubblePadY = 8.0
	bubbleMaxW = 280.0
	bubbleMinW = 80.0
)

// showValidationBubble focuses the control, scrolls it into view and shows
// its message in the bubble; the bubble goes at the next focus change, edit or
// key press.
func (p *Page) showValidationBubble(id NodeID) {
	if p.Focusable(id) {
		p.Focus(id, FocusOptions{})
	}
	p.ScrollIntoView(id)
	msg := p.ValidationMessage(id)
	if msg == "" {
		p.formsOf().bubble = nil
		return
	}
	p.formsOf().bubble = &bubbleState{node: id, msg: msg}
}

// dismissBubble removes the validation bubble.
func (p *Page) dismissBubble() {
	if p.forms != nil {
		p.forms.bubble = nil
	}
}

// ValidationBubble returns the validation bubble now showing, and false when there is
// none. A bubble goes when focus moves, the control's value is edited or a key
// is pressed. The page paints it in the top layer; a host that draws its own
// reads this instead and sets nothing.
func (p *Page) ValidationBubble() (ValidationBubble, bool) {
	b := p.forms
	if b == nil || b.bubble == nil || !p.tree.valid(b.bubble.node) {
		return ValidationBubble{}, false
	}
	r, ok := p.BoundingClientRect(b.bubble.node)
	if !ok {
		return ValidationBubble{}, false
	}
	st := p.tree.nodes[b.bubble.node].style
	if st == nil {
		return ValidationBubble{}, false
	}
	lines := p.bubbleWrap(b.bubble.msg, st, bubbleMaxW-2*bubblePadX)
	w := 0.0
	for _, ln := range lines {
		w = math.Max(w, p.measureString(st, ln))
	}
	w = math.Min(math.Max(w+2*bubblePadX, bubbleMinW), p.opts.Width)
	line, _, _ := p.lineBox(st)
	h := 2*bubblePadY + line*float64(len(lines))
	x := math.Min(math.Max(r.X, 0), math.Max(p.opts.Width-w, 0))
	y := r.Y + r.H + bubbleGap
	if y+h > p.opts.Height && r.Y-bubbleGap-h >= 0 {
		y = r.Y - bubbleGap - h
	}
	return ValidationBubble{Node: b.bubble.node, Message: b.bubble.msg, Rect: Rect{x, y, w, h}, Lines: lines}, true
}

// bubbleWrap breaks a message at spaces into lines no wider than max, except
// for a single word wider than that.
func (p *Page) bubbleWrap(msg string, st *Style, max float64) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(msg) {
		try := w
		if cur != "" {
			try = cur + " " + w
		}
		if cur != "" && p.measureString(st, try) > max {
			lines = append(lines, cur)
			cur = w
			continue
		}
		cur = try
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// ItemPartValidationBubble is the item part of the validation bubble's
// shapes and text.
const ItemPartValidationBubble = partBubble

// paintBubble paints the validation bubble in the top layer, above the open
// drop-down: a rounded box with a 1 px border and the message, in the control's
// font. The colours follow the colour scheme of the control.
func (q *painter) paintBubble() {
	p := q.p
	b, ok := p.ValidationBubble()
	if !ok {
		return
	}
	st := p.tree.nodes[b.Node].style
	bg, border, fg := rgb8(255, 255, 255), rgb8(196, 196, 196), rgb8(0, 0, 0)
	dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
	if dark {
		bg, border, fg = rgb8(43, 43, 43), rgb8(94, 94, 94), rgb8(255, 255, 255)
	}
	if p.forcedOn(st) {
		bg, border, fg = p.systemColor("canvas", dark), p.systemColor("buttonborder", dark), p.systemColor("canvastext", dark)
	}
	l := q.l
	l.SetNode(b.Node)
	rad := uniformRadii(4)
	l.FillRoundedRect(q.uid(b.Node, partBubble, 0), b.Rect, rad, SolidPaint(bg))
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: border}
	}
	l.DrawBorder(q.uid(b.Node, partBubble, 1), b.Rect, rad, sides)
	line, _, _ := p.lineBox(st)
	for i, ln := range b.Lines {
		r := Rect{b.Rect.X + bubblePadX, b.Rect.Y + bubblePadY + float64(i)*line, b.Rect.W - 2*bubblePadX, line}
		q.popupText(b.Node, 2+i, ln, r, fg, st, true)
	}
}

// dateBoundText writes the min or max of a date or time input as Chrome's
// English locale does in a validation message: 01/02/2020, January 2020,
// Week 02, 2020, 10:30 AM, 01/02/2020, 10:30 AM.
func dateBoundText(typ, v string) (string, bool) {
	digits := func(s string) bool {
		if s == "" {
			return false
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
		return true
	}
	date := func(d string) (string, bool) {
		if len(d) == 10 && d[4] == '-' && d[7] == '-' && digits(d[:4]) && digits(d[5:7]) && digits(d[8:]) {
			return d[5:7] + "/" + d[8:10] + "/" + d[:4], true
		}
		return "", false
	}
	clock := func(t string) (string, bool) {
		if len(t) < 5 || t[2] != ':' || !digits(t[:2]) || !digits(t[3:5]) {
			return "", false
		}
		h, _ := strconv.Atoi(t[:2])
		suffix := "AM"
		if h >= 12 {
			suffix = "PM"
		}
		if h%12 == 0 {
			h = 12
		} else {
			h %= 12
		}
		rest := t[5:]
		return strconv.Itoa(h) + ":" + t[3:5] + rest + " " + suffix, true
	}
	switch typ {
	case "date":
		return date(v)
	case "month":
		months := [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
		if len(v) == 7 && v[4] == '-' && digits(v[:4]) && digits(v[5:]) {
			if m, _ := strconv.Atoi(v[5:]); m >= 1 && m <= 12 {
				return months[m-1] + " " + v[:4], true
			}
		}
	case "week":
		if len(v) == 8 && v[4:6] == "-W" && digits(v[:4]) && digits(v[6:]) {
			return "Week " + v[6:] + ", " + v[:4], true
		}
	case "time":
		return clock(v)
	case "datetime-local":
		if i := strings.IndexByte(v, 'T'); i > 0 {
			d, ok1 := date(v[:i])
			t, ok2 := clock(v[i+1:])
			if ok1 && ok2 {
				return d + ", " + t, true
			}
		}
	}
	return "", false
}
