package onerender

import (
	"fmt"

	"recursiveai.org/go/onehtml"
)

// The top layer (HTML Standard section 6.12 and CSS Position 4 section 3.1):
// popovers in the showing state and modal dialogs. The page keeps the order
// they entered in; the style cascade learns of them through its context, so
// :popover-open and :modal match and the user-agent rules show and place
// them.

type topEntry struct {
	id    NodeID
	modal bool
}

// TopLayer returns the elements in the top layer, the earliest to enter
// first. Painting puts them above the page in that order.
func (p *Page) TopLayer() []NodeID {
	out := make([]NodeID, 0, len(p.top))
	for _, e := range p.top {
		out = append(out, e.id)
	}
	return out
}

// InTopLayer reports whether the element is in the top layer.
func (p *Page) InTopLayer(id NodeID) bool { return p.topIndex(id) >= 0 }

func (p *Page) topIndex(id NodeID) int {
	for i, e := range p.top {
		if e.id == id {
			return i
		}
	}
	return -1
}

func (p *Page) elementWithAttr(id NodeID, attr, what string) (onehtml.Node, error) {
	n := p.DOMNode(id)
	if !n.Valid() || n.Kind() != onehtml.ElementNode {
		return n, fmt.Errorf("%w: not an element of the document", ErrInvalidArgument)
	}
	if _, ok := n.Get(attr); !ok && what != "" {
		return n, fmt.Errorf("%w: %s", ErrInvalidArgument, what)
	}
	return n, nil
}

// ShowPopover puts a popover in the showing state, as showPopover() does: it
// matches :popover-open and enters the top layer. The element must have a
// popover attribute and not be showing already.
func (p *Page) ShowPopover(id NodeID) error {
	if _, err := p.elementWithAttr(id, "popover", "the element has no popover attribute"); err != nil {
		return err
	}
	if p.topIndex(id) >= 0 {
		return fmt.Errorf("%w: the popover is showing", ErrInvalidArgument)
	}
	p.top = append(p.top, topEntry{id: id})
	p.restyleInteraction()
	return nil
}

// HidePopover takes a popover out of the showing state, as hidePopover()
// does. A popover that is not showing is left alone.
func (p *Page) HidePopover(id NodeID) error {
	if _, err := p.elementWithAttr(id, "popover", "the element has no popover attribute"); err != nil {
		return err
	}
	if i := p.topIndex(id); i >= 0 && !p.top[i].modal {
		p.top = append(p.top[:i], p.top[i+1:]...)
		p.restyleInteraction()
	}
	return nil
}

// TogglePopover shows a hidden popover and hides a showing one, and reports
// whether it is showing afterwards.
func (p *Page) TogglePopover(id NodeID) (bool, error) {
	if p.InTopLayer(id) {
		return false, p.HidePopover(id)
	}
	err := p.ShowPopover(id)
	return err == nil, err
}

// ShowModal makes a dialog modal, as showModal() does: it matches :modal,
// gets a ::backdrop and enters the top layer. A dialog is shown by its open
// attribute, which the host sets in the same change, because the page edits
// no document of its own.
func (p *Page) ShowModal(id NodeID) error {
	n, err := p.elementWithAttr(id, "", "")
	if err != nil {
		return err
	}
	if n.Name() != "dialog" {
		return fmt.Errorf("%w: the element is not a dialog", ErrInvalidArgument)
	}
	if p.topIndex(id) >= 0 {
		return fmt.Errorf("%w: the dialog is modal already", ErrInvalidArgument)
	}
	p.top = append(p.top, topEntry{id: id, modal: true})
	p.restyleInteraction()
	return nil
}

// CloseModal takes a dialog out of the top layer, as close() does for a modal
// dialog; the host removes its open attribute in the same change.
func (p *Page) CloseModal(id NodeID) {
	if i := p.topIndex(id); i >= 0 && p.top[i].modal {
		p.top = append(p.top[:i], p.top[i+1:]...)
		p.restyleInteraction()
	}
}

// topContext tells the style context which elements are in the top layer.
func (p *Page) topContext(ctx *onehtml.StyleContext) {
	for _, e := range p.top {
		n := p.DOMNode(e.id)
		if !n.Valid() {
			continue
		}
		if e.modal {
			ctx.Modal = append(ctx.Modal, n)
		} else {
			ctx.PopoverOpen = append(ctx.PopoverOpen, n)
		}
	}
}
