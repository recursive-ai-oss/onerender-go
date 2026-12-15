package onerender

// The document-level editing interface: document.execCommand and the
// queryCommand* family (the HTML Standard's editing APIs, with the command
// list of the UI Events and editing drafts as browsers implement it),
// document.designMode, and Selection.containsNode (Selection API).

// commandHost is the editing host a command acts in: the focused host, else
// the host of the selection's focus.
func (p *Page) commandHost() NodeID {
	if h := p.focusedHost(); h != NoNode {
		return h
	}
	if _, f, ok := p.Selection(); ok {
		return p.EditingHost(f.Node)
	}
	return NoNode
}

// commandFormat maps a format command name to its Format.
func commandFormat(name string) (Format, bool) {
	switch name {
	case "bold":
		return FormatBold, true
	case "italic":
		return FormatItalic, true
	case "underline":
		return FormatUnderline, true
	case "strikethrough":
		return FormatStrikeThrough, true
	case "superscript":
		return FormatSuperscript, true
	case "subscript":
		return FormatSubscript, true
	}
	return 0, false
}

// ExecCommand runs an editing command on the selection, as
// document.execCommand does, and reports whether it ran. Command names are
// compared without regard to ASCII case. The commands are bold, italic,
// underline, strikeThrough, superscript and subscript (each toggles, see
// [Format]), undo and redo, insertText (value is the text), insertParagraph,
// insertLineBreak, delete, forwardDelete, selectAll, and copy, cut and paste
// through the page's clipboard. An unknown command, one with nothing to act
// on (no editing host, nothing to undo) and one a beforeinput listener cancels
// report false. insertText, insertParagraph, insertLineBreak, delete and
// forwardDelete that follow each other without the selection changing between
// them undo as one step, as typing does.
func (p *Page) ExecCommand(command, value string) bool {
	name := asciiLower(command)
	if f, ok := commandFormat(name); ok {
		h := p.commandHost()
		if h == NoNode || p.hostPlain(h) {
			return false
		}
		return p.hostFormat(h, f)
	}
	switch name {
	case "undo", "redo":
		h := p.commandHost()
		if h == NoNode {
			return p.history(name == "redo")
		}
		return p.historyStep(h, name == "redo")
	case "selectall":
		p.SelectAll()
		return true
	case "copy":
		return p.Copy()
	case "cut":
		return p.Cut()
	case "paste":
		return p.Paste()
	}
	h := p.focusedHost()
	if h == NoNode {
		return false
	}
	es := p.hostEdit()
	es.forceGroup = "typing"
	defer func() { es.forceGroup = "" }()
	switch name {
	case "inserttext":
		return p.hostInsert(h, value, "insertText", "typing")
	case "insertparagraph":
		return p.hostBreak(h, true)
	case "insertlinebreak":
		return p.hostBreak(h, false)
	case "delete":
		return p.hostDelete(h, false, false)
	case "forwarddelete":
		return p.hostDelete(h, true, false)
	}
	return false
}

// QueryCommandEnabled reports whether ExecCommand(command) could act now, as
// document.queryCommandEnabled does: the formats need an editing host holding
// the selection, undo and redo need something to undo or redo, and the typing
// commands need a focused editing host. selectAll, copy and cut are always
// enabled; paste needs an editing host.
func (p *Page) QueryCommandEnabled(command string) bool {
	name := asciiLower(command)
	if _, ok := commandFormat(name); ok {
		h := p.commandHost()
		return h != NoNode && !p.hostPlain(h)
	}
	switch name {
	case "undo":
		return p.CanUndo()
	case "redo":
		return p.CanRedo()
	case "selectall", "copy", "cut":
		return true
	case "inserttext", "insertparagraph", "insertlinebreak", "delete", "forwarddelete", "paste":
		return p.focusedHost() != NoNode
	}
	return false
}

// CanUndo reports whether Undo of the document's editing history has an edit
// to take back; CanRedo whether an undone edit can be redone. They are
// QueryCommandEnabled("undo") and ("redo"). A focused text control answers
// for its own history.
func (p *Page) CanUndo() bool { return p.canStep(false) }

// CanRedo is the redo half of [Page.CanUndo].
func (p *Page) CanRedo() bool { return p.canStep(true) }

func (p *Page) canStep(redo bool) bool {
	if id, c := p.focusedText(); c != nil {
		if !p.editable(c, id) {
			return false
		}
		if redo {
			return len(c.redo) > 0
		}
		return len(c.undo) > 0
	}
	if p.edit == nil || p.owned || p.doc == nil || p.edit.doc != p.doc {
		return false
	}
	if redo {
		return len(p.edit.redo) > 0
	}
	return len(p.edit.undo) > 0
}

// QueryCommandState reports whether the selection shows a format, as
// document.queryCommandState does: every selected character has it, or, at a
// caret, the text typed next would. It is false for a command that is not a
// format and when there is no selection in an editing host.
func (p *Page) QueryCommandState(command string) bool {
	f, ok := commandFormat(asciiLower(command))
	if !ok {
		return false
	}
	h := p.commandHost()
	if h == NoNode {
		return false
	}
	es := p.hostEdit()
	ra, rb := p.hostRange(h)
	c, ok := p.newEC(h, es)
	if !ok {
		return false
	}
	defer c.ed.Discard()
	da, ok1 := p.domPoint(ra)
	db, ok2 := p.domPoint(rb)
	if !ok1 || !ok2 {
		return false
	}
	if ra == rb {
		if f <= FormatUnderline {
			if pend := es.typingFor(f, es.typeAt == ra); pend != 0 {
				return pend > 0
			}
		}
		return c.insideFormat(c.norm(da).n, f) >= 0
	}
	if c.cmp(da, db) > 0 {
		da, db = db, da
	}
	return c.allFormatted(c.textNodesBetween(da, db), f)
}

// SetDesignMode turns document.designMode on or off. With it on the whole
// document is one editing host, the root element, and every node of it
// reports itself editable, contenteditable=false islands included (observed
// in browsers); turning it off restores the hosts the contenteditable
// attributes make.
func (p *Page) SetDesignMode(on bool) {
	if p.design == on {
		return
	}
	p.design = on
	p.restyleInteraction()
}

// DesignMode reports whether designMode is on.
func (p *Page) DesignMode() bool { return p.design }

// SelectionContainsNode reports whether the document's selection contains the
// node, as Selection.containsNode does. With partial false the whole node
// must lie inside the selection's range; with partial true it is enough that
// part of it does. A text node counts as contained when any of its text is
// selected, whatever partial says (observed in browsers). It returns false
// when the document has no selection or the node is not in the document.
func (p *Page) SelectionContainsNode(id NodeID, partial bool) bool {
	start, end, ok := p.SelectionRange()
	if !ok || p.tree == nil || !p.tree.valid(id) || p.tree.nodes[id].removed || p.tree.nodes[id].synth {
		return false
	}
	first := TextPosition{id, 0}
	last := TextPosition{id, p.pointLength(id)}
	if partial || p.tree.nodes[id].kind == NodeText {
		return p.cmpPoints(start, last) <= 0 && p.cmpPoints(end, first) >= 0
	}
	return p.cmpPoints(start, first) <= 0 && p.cmpPoints(end, last) >= 0
}
