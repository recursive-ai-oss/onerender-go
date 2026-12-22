package onerender

// Commands for the focused editing host: what a menu, a toolbar or a
// shortcut layer calls. Each does what its keyboard shortcut does, with the
// same events (beforeinput, then input) and the same history, and each
// returns whether the document changed. With no editing host focused, a page
// built by a [Builder] or an edit that a beforeinput listener cancels, they do
// nothing and return false.

// FocusedHost returns the editing host that holds the focus (the element
// whose contenteditable attribute makes the focused content editable), or
// NoNode when none does.
func (p *Page) FocusedHost() NodeID { return p.focusedHost() }

// DeleteBackward deletes the selection of the focused editing host, or the
// character before the caret (Backspace). At the start of a block it joins the
// block to the one before. It is execCommand("delete").
func (p *Page) DeleteBackward() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostDelete(h, false, false)
}

// DeleteWordBackward deletes the selection of the focused editing host, or the
// word before the caret (Ctrl+Backspace).
func (p *Page) DeleteWordBackward() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostDelete(h, false, true)
}

// DeleteForward deletes the selection of the focused editing host, or the
// character after the caret (Delete). It is execCommand("forwardDelete").
func (p *Page) DeleteForward() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostDelete(h, true, false)
}

// DeleteWordForward deletes the selection of the focused editing host, or the
// word after the caret (Ctrl+Delete).
func (p *Page) DeleteWordForward() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostDelete(h, true, true)
}

// InsertParagraph replaces the selection of the focused editing host with a
// paragraph break (Enter; execCommand("insertParagraph")): the block holding
// the caret is split in two, and
// text outside any block is wrapped in a div, as Chrome does. A host whose
// contenteditable is plaintext-only gets a line break instead.
func (p *Page) InsertParagraph() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostBreak(h, true)
}

// InsertLineBreak replaces the selection of the focused editing host with a
// line break (Shift+Enter; execCommand("insertLineBreak")): a br element inside
// the current block.
func (p *Page) InsertLineBreak() bool {
	h := p.focusedHost()
	return h != NoNode && p.hostBreak(h, false)
}

// ToggleFormat toggles an inline format on the selection of the focused
// editing host (Ctrl+B, Ctrl+I, Ctrl+U). When every selected character has the
// format it is taken off, otherwise it is put on all of them. At a collapsed
// caret it decides how the next typed text looks, and nothing is edited, so the
// result is true. A plaintext-only host takes no formatting and returns false.
// It is execCommand("bold"), "italic", "underline", "strikeThrough",
// "superscript" or "subscript" run by [Page.ExecCommand], with the same code.
func (p *Page) ToggleFormat(f Format) bool {
	h := p.focusedHost()
	if h == NoNode || p.hostPlain(h) {
		return false
	}
	return p.hostFormat(h, f)
}

// MoveCaret moves the caret of the focused editing host to a point of the page
// in viewport px, as a press does. It returns false when no editing host has
// the focus or the host has no place to put the caret.
func (p *Page) MoveCaret(x, y float64) bool { return p.moveCaret(x, y, false) }

// ExtendCaret extends the selection of the focused editing host to a point of
// the page in viewport px, as a Shift+press does, with the results of
// [Page.MoveCaret].
func (p *Page) ExtendCaret(x, y float64) bool { return p.moveCaret(x, y, true) }

func (p *Page) moveCaret(x, y float64, extend bool) bool {
	h := p.focusedHost()
	if h == NoNode {
		return false
	}
	pos, ok := p.hostPointAt(h, x, y)
	if !ok {
		return false
	}
	p.hostEdit().goalOK, p.hostEdit().upOK = false, false
	p.setHostSel(h, pos, extend)
	return true
}
