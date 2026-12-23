package onerender

import (
	"fmt"
	"math"
	"slices"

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
	// restore is the element that had focus when the entry was shown: a modal
	// dialog gives focus back to it when it closes (HTML Standard section
	// 4.11.4, the close steps), and a popover does so when it hides with
	// focus inside.
	restore NodeID
	// invoker is the element that showed a popover through popovertarget.
	invoker NodeID
	// seq orders the entry among everything that takes close requests, see
	// closewatch.go.
	seq uint64
}

// layerState is what a page keeps for dialogs, popovers, form submission and
// find in page. It is made on first use.
type layerState struct {
	attrEdit    func(AttributeEdit)
	submit      func(FormSubmission)
	returnValue map[NodeID]string
	// restore is the element that had focus when a non-modal dialog was shown.
	restore map[NodeID]NodeID
	// popDown is the popover the last primary press began in (HTML Standard
	// section 6.12.3, light dismiss): the release dismisses only when it ends
	// in the same one.
	popDown    NodeID
	popDownSet bool
	// pressNode and pressX, pressY are where the last primary press landed,
	// for the light dismissal of closedby=any dialogs.
	pressNode      NodeID
	pressX, pressY float64
	// plain are the open non-modal dialogs that were shown by ShowDialog, in
	// the close-watcher order, and seq counts that order.
	plain []watchEntry
	seq   uint64
	// groups maps the number of a close watcher to the group it closes with.
	groups     map[uint64]uint64
	find       *findState
	findGen    uint64
	targetFrag string
	resizing   resizeDrag
	sizes      map[NodeID]resizeSize
	autofilled map[NodeID]bool
}

func (p *Page) lay() *layerState {
	if p.layer == nil {
		p.layer = &layerState{returnValue: map[NodeID]string{}, restore: map[NodeID]NodeID{}, popDown: NoNode}
	}
	return p.layer
}

// AttributeEdit is an attribute change the page asks the host to make to its
// document, because the page's own default actions make it: a dialog closing
// by Escape removes its open attribute, a click on a summary sets or removes it
// on its details element, finding text inside a closed details
// element sets its open attribute, and revealing hidden=until-found content
// removes hidden.
type AttributeEdit struct {
	// Node is the element to edit.
	Node NodeID
	// Name is the attribute.
	Name string
	// Value is the new value; it is empty when Remove is set.
	Value string
	// Remove deletes the attribute.
	Remove bool
}

// AttributeEditor applies an attribute edit the page asks the host to make; see
// [Page.SetAttributeEditor]. It is called on the goroutine that drives the page.
type AttributeEditor func(AttributeEdit)

// SetAttributeEditor sets the function that applies the attribute changes of
// the page's default actions (see [AttributeEdit]) to the host's document. With
// an editor set, the page edits no document itself for them: the host edits its
// own and passes the change to [Page.Update]. The function runs before the
// action's events fire and before it returns, so the page already sees the edit
// through a later Update. A details element that must close because another of
// its name is open is closed at the next [Page.Frame].
//
// Without an editor (the default, and after passing nil) the page makes the
// change itself: in its own snapshot of the document, which [Page.Document]
// then returns, or in the tree of a page built without a document. Name groups
// of details elements are then settled whenever the page is laid out, so a
// one-shot render shows what a browser shows. A host that has passed a change
// set to [Page.Update] keeps its own copy of the document: the page then leaves
// the document alone, and the host sets an editor to see these changes. A host
// that means to do so later starts its editor from [Page.Document], or sets the
// attribute editor before the first layout.
func (p *Page) SetAttributeEditor(fn AttributeEditor) { p.lay().attrEdit = fn }

// attrEditor returns the host's editor, or nil.
func (p *Page) attrEditor() AttributeEditor {
	if p.layer == nil {
		return nil
	}
	return p.layer.attrEdit
}

// editAttr makes an attribute change: through the host's editor when there is
// one, else in the page's own document, else directly on its tree.
func (p *Page) editAttr(id NodeID, name, value string, remove bool) {
	if fn := p.attrEditor(); fn != nil {
		fn(AttributeEdit{Node: id, Name: name, Value: value, Remove: remove})
		return
	}
	if p.doc != nil {
		if !p.owned && !p.hostDoc {
			p.editDocAttr(id, name, value, remove)
		}
		return
	}
	if remove {
		p.tree.RemoveAttr(id, name)
	} else {
		p.tree.SetAttr(id, name, value)
	}
}

// editDocAttr is editAttr on the page's own snapshot of the document: it
// commits the change and updates the page with it, as an edit by the user in an
// editing host does.
func (p *Page) editDocAttr(id NodeID, name, value string, remove bool) {
	n := p.DOMNode(id)
	if !n.Valid() || n.Kind() != onehtml.ElementNode {
		return
	}
	old := p.doc
	ed := old.Edit()
	var err error
	if remove {
		err = ed.RemoveAttribute(n, name)
	} else {
		err = ed.SetAttribute(n, name, value)
	}
	if err != nil {
		ed.Discard()
		return
	}
	cs := ed.Commit()
	if cs.Empty() || p.update(cs.New, cs) != nil {
		return
	}
	// The undo history of an editing host stays good across it.
	if p.edit != nil && p.edit.doc == old {
		p.edit.doc = p.doc
	}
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
		if p.doc == nil && p.tree.valid(id) && p.tree.nodes[id].kind == NodeElement {
			if _, ok := p.tree.Attr(id, attr); !ok && what != "" {
				return n, notAttrError(attr, what)
			}
			return n, nil
		}
		return n, fmt.Errorf("%w: not an element of the document", ErrInvalidArgument)
	}
	if _, ok := n.Get(attr); !ok && what != "" {
		return n, notAttrError(attr, what)
	}
	return n, nil
}

// notAttrError is the error for an element that lacks the attribute that makes
// it what a call needs.
func notAttrError(attr, what string) error {
	if attr == "popover" {
		return ErrNotPopover
	}
	return fmt.Errorf("%w: %s", ErrInvalidArgument, what)
}

// topContext tells the style context which elements are in the top layer, and
// the fragment of the address the page navigated to.
func (p *Page) topContext(ctx *onehtml.StyleContext) {
	if p.layer != nil {
		ctx.TargetFragment = p.layer.targetFrag
	}
	if p.layer != nil {
		// map order must not decide the context: ids go in creation order
		ids := make([]NodeID, 0, len(p.layer.autofilled))
		for id := range p.layer.autofilled {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			if n := p.DOMNode(id); n.Valid() {
				l := styleLists(ctx)
				l.Autofill = append(l.Autofill, n)
			}
		}
	}
	for _, e := range p.top {
		n := p.DOMNode(e.id)
		if !n.Valid() {
			continue
		}
		if e.modal {
			l := styleLists(ctx)
			l.Modal = append(l.Modal, n)
		} else {
			l := styleLists(ctx)
			l.PopoverOpen = append(l.PopoverOpen, n)
		}
	}
}

// topModal returns the topmost modal dialog, the one that blocks the rest of
// the page (HTML Standard section 6.6.1, "blocked by a modal dialog").
func (p *Page) topModal() NodeID {
	for i := len(p.top) - 1; i >= 0; i-- {
		if p.top[i].modal {
			return p.top[i].id
		}
	}
	return NoNode
}

// removeTop takes the entry at index i out of the top layer.
func (p *Page) removeTop(i int) {
	p.top = append(p.top[:i], p.top[i+1:]...)
	p.in().hoverStale = true
}

// SetAutofilled marks an input, textarea or select as filled in by the
// browser, which makes it match :autofill and :-webkit-autofill (HTML
// Standard, "Pseudo-classes") and take the user agent's autofill look. The
// host calls it after it fills a control. The mark goes away when the user
// edits the control, as browsers do; SetAutofilled(id, false) removes it
// too. Other elements are ignored.
func (p *Page) SetAutofilled(id NodeID, on bool) {
	if !p.tree.valid(id) {
		return
	}
	switch p.tree.Tag(id) {
	case "input", "textarea", "select":
	default:
		return
	}
	l := p.lay()
	if l.autofilled[id] == on {
		return
	}
	if on {
		if l.autofilled == nil {
			l.autofilled = map[NodeID]bool{}
		}
		l.autofilled[id] = true
	} else {
		delete(l.autofilled, id)
	}
	p.restyleInteraction()
}

// Autofilled reports whether the control is marked as filled in by the
// browser (see [Page.SetAutofilled]).
func (p *Page) Autofilled(id NodeID) bool {
	return p.layer != nil && p.layer.autofilled[id]
}

// topLayerZ returns the z-index tier a stacking context takes when the top
// layer is in use: the top layer paints above every stacking context of the
// page, in the order its elements entered it, and an element's backdrop sits
// just under it, above the entries before it (CSS Position 4 section 3.1).
// Hit testing orders its candidates the same way as painting. Other contexts
// keep z.
func (p *Page) topLayerZ(node NodeID, z int) int {
	if i := p.topIndex(node); i >= 0 {
		return math.MaxInt32/2 + 2*i + 1
	}
	if n := &p.tree.nodes[node]; n.pseudo == PseudoBackdrop {
		if i := p.topIndex(n.owner); i >= 0 {
			return math.MaxInt32/2 + 2*i
		}
		return math.MaxInt32/2 + 2*len(p.top)
	}
	return z
}
