package onerender

// Invoker commands (HTML Standard section 4.10.6): a button with commandfor
// and command runs a command on the element commandfor names when it is
// activated and nothing cancels the click. Before the command acts, a
// cancelable "command" event is fired at that element, carrying the command
// and the button.

// Event types and command names of invoker commands.
const (
	// EventCommand is the type of the event fired at a command's target.
	EventCommand = "command"
)

type invokerCommand uint8

const (
	cmdUnknown invokerCommand = iota
	cmdCustom
	cmdShowModal
	cmdClose
	cmdRequestClose
	cmdShowPopover
	cmdHidePopover
	cmdTogglePopover
)

// parseInvokerCommand maps a command attribute to a command. Names compare
// ASCII case-insensitively; one starting with two hyphens is custom and acts
// only through its event; any other name does nothing.
func parseInvokerCommand(v string) invokerCommand {
	switch asciiLower(v) {
	case "show-modal":
		return cmdShowModal
	case "close":
		return cmdClose
	case "request-close":
		return cmdRequestClose
	case "show-popover":
		return cmdShowPopover
	case "hide-popover":
		return cmdHidePopover
	case "toggle-popover":
		return cmdTogglePopover
	}
	if len(v) > 2 && v[0] == '-' && v[1] == '-' {
		return cmdCustom
	}
	return cmdUnknown
}

// elementByID returns the first element in tree order of the document with
// the given id, or NoNode.
func (p *Page) elementByID(name string) NodeID {
	t := p.tree
	if name == "" {
		return NoNode
	}
	for i := 1; i < len(t.nodes); i++ {
		n := NodeID(i)
		if t.nodes[n].removed || t.nodes[n].kind != NodeElement || t.nodes[n].synth {
			continue
		}
		if v, _ := t.Attr(n, "id"); v == name && isAncestorOrSelf(t, t.root, n) {
			return n
		}
	}
	return NoNode
}

// isCommandButton reports whether a node is a button element with a
// commandfor attribute: the only element that invokes commands. An input
// button and a link do not.
func (p *Page) isCommandButton(id NodeID) bool {
	if _, ok := p.tree.Attr(id, "commandfor"); !ok {
		return false
	}
	c := p.control(id)
	return c != nil && c.kind == ckButton
}

// commandTarget returns the element a command button names, or NoNode.
func (p *Page) commandTarget(id NodeID) NodeID {
	name, _ := p.tree.Attr(id, "commandfor")
	return p.elementByID(name)
}

// commandInvoke runs the activation behaviour of a command button that does
// not submit or reset a form.
func (p *Page) commandInvoke(id NodeID) {
	if p.opts.HostRunsInvokers {
		return
	}
	if p.Disabled(id) {
		return
	}
	target := p.commandTarget(id)
	if target == NoNode {
		return
	}
	attr, _ := p.tree.Attr(id, "command")
	cmd := parseInvokerCommand(attr)
	if cmd == cmdUnknown {
		return
	}
	t := p.tree
	dialogOnly := cmd == cmdShowModal || cmd == cmdClose || cmd == cmdRequestClose
	if dialogOnly && t.Tag(target) != "dialog" {
		return
	}
	if !p.dispatchTrusted(target, EventCommand, false, true, func(e *Event) {
		e.Composed = false
		// A built-in command reads back in lower case, a custom one as written
		// (observed in browsers).
		e.Command, e.Source = attr, id
		if cmd != cmdCustom {
			e.Command = asciiLower(attr)
		}
	}) {
		return
	}
	if !t.valid(target) || !t.valid(id) {
		return
	}
	value, hasValue := t.Attr(id, "value")
	switch cmd {
	case cmdShowModal:
		if p.hasAttr(target, "open") || p.topIndex(target) >= 0 {
			return
		}
		_ = p.showModal(target, true)
	case cmdClose:
		_ = p.closeDialogChecked(target, value, hasValue)
	case cmdRequestClose:
		p.requestCloseDialog(target, value, hasValue)
	case cmdShowPopover:
		if p.popoverKind(target) != popoverNone && p.topIndex(target) < 0 {
			_ = p.showPopover(target, id)
		}
	case cmdHidePopover:
		if p.popoverKind(target) != popoverNone {
			_ = p.HidePopover(target)
		}
	case cmdTogglePopover:
		if p.popoverKind(target) == popoverNone {
			return
		}
		if p.topIndex(target) >= 0 {
			_ = p.HidePopover(target)
		} else {
			_ = p.showPopover(target, id)
		}
	}
}

// commandPopover returns the showing popover a command button toggles, for
// light dismissal: pressing the button that would hide a popover is not a
// press outside it.
func (p *Page) commandPopover(id NodeID) NodeID {
	if !p.isCommandButton(id) {
		return NoNode
	}
	target := p.commandTarget(id)
	if target == NoNode || p.topIndex(target) < 0 || p.popoverKind(target) == popoverNone {
		return NoNode
	}
	attr, _ := p.tree.Attr(id, "command")
	switch parseInvokerCommand(attr) {
	case cmdHidePopover, cmdTogglePopover, cmdShowPopover:
		return target
	}
	return NoNode
}

// RequestCloseDialog asks a dialog to close, as requestClose() does (HTML
// Standard section 4.11.4): an open dialog gets a cancelable cancel event, and
// when no listener cancels it the dialog closes as [Page.CloseDialog] closes
// it. The closedby attribute does not matter to a script or a command. A
// dialog that is not open is left alone and is not an error; a node that is
// not a dialog is [ErrNotDialog].
func (p *Page) RequestCloseDialog(id NodeID) error {
	return p.requestCloseChecked(id, "", false)
}

// RequestCloseDialogWith is RequestCloseDialog with requestClose(returnValue):
// the return value is set when the dialog closes.
func (p *Page) RequestCloseDialogWith(id NodeID, returnValue string) error {
	return p.requestCloseChecked(id, returnValue, true)
}

func (p *Page) requestCloseChecked(id NodeID, returnValue string, set bool) error {
	if err := p.dialogOf(id); err != nil {
		return err
	}
	p.requestCloseDialog(id, returnValue, set)
	return nil
}

func (p *Page) requestCloseDialog(id NodeID, returnValue string, setReturnValue bool) {
	if i := p.topIndex(id); !(i >= 0 && p.top[i].modal) && !p.hasAttr(id, "open") {
		return
	}
	if !p.dispatchTrusted(id, EventCancel, false, true, nil) {
		return
	}
	p.closeDialog(id, returnValue, setReturnValue, closeScript)
}
