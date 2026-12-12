package accessibility

import (
	"context"
	"errors"
	"fmt"

	"recursiveai.org/go/onehtml"
	onehtmla11y "recursiveai.org/go/onehtml/accessibility"
	"recursiveai.org/go/onerender"
)

// ErrNotShown is returned by [Updater.Update] when the page does not show the
// document the change set leads to: the host updated the page with another
// change set, or not at all.
var ErrNotShown = errors.New("accessibility: the page does not show the edited document")

// An Updater collects the facts of one page again and again as it is edited,
// and keeps the accessibility tree of its document between calls. After an
// edit the tree is patched, so what the edit did not reach is not built again,
// and the change records say what moved in the terms an assistive-technology
// bridge applies them. The facts it returns equal [FromPage] on the same page.
//
// The tree is the one the live region facts read, so a page with live regions
// no longer builds one per call. Make one with [NewUpdater]. An Updater, like
// the page, is for one goroutine at a time.
type Updater struct {
	opt  Options
	doc  *onehtml.Document
	tree *onehtmla11y.AXTree
}

// NewUpdater returns an Updater that collects facts with the options o.
func NewUpdater(o Options) *Updater { return &Updater{opt: o} }

// Tree returns the accessibility tree of the document the last call showed,
// or nil before the first call and for a page with no document (one a
// [onerender.Builder] drives).
func (u *Updater) Tree() *onehtmla11y.AXTree { return u.tree }

// Facts returns the facts of the page as [FromPage] does, building the
// accessibility tree of its document afresh. Use it for the first call and
// after the host loaded another document.
func (u *Updater) Facts(p *onerender.Page) (*Facts, error) {
	u.doc, u.tree = nil, nil
	var t *onehtmla11y.AXTree
	doc := p.Document()
	if doc != nil {
		t, _ = onehtmla11y.Tree(doc)
	}
	f, err := u.withTree(context.Background(), p, t)
	if err == nil && t != nil {
		u.doc, u.tree = doc, t
	}
	return f, err
}

// Update returns the facts of the page after the host edited it: cs is the
// change set the host passed to [onerender.Page.Update], whose New document
// the page now shows, and it must lead from the document of the previous
// call. The accessibility tree is patched from cs and the result carries the
// records of what changed in it ([onehtmla11y.Changes]); an edit the patch
// does not follow is built afresh, with the same records. The facts equal
// [FromPage] on the page.
//
// With no previous tree (the first call, or a page without a document) Update
// builds one and returns nil changes. It returns [ErrNotShown] when the page
// shows another document than cs.New, and [onehtml.ErrStaleChanges] when cs
// does not start at the document of the previous call; the Updater then keeps
// what it had, and [Updater.Facts] starts over.
func (u *Updater) Update(p *onerender.Page, cs *onehtml.ChangeSet) (*Facts, *onehtmla11y.Changes, error) {
	doc := p.Document()
	if cs == nil || cs.New == nil || doc != cs.New {
		return nil, nil, ErrNotShown
	}
	if u.tree == nil {
		f, err := u.Facts(p)
		return f, nil, err
	}
	if cs.Old != u.doc {
		return nil, nil, onehtml.ErrStaleChanges
	}
	nt, ch, err := u.tree.UpdateWithChanges(cs, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("accessibility: update: %w", err)
	}
	f, err := u.withTree(context.Background(), p, nt)
	if err != nil {
		return nil, nil, err
	}
	u.doc, u.tree = doc, nt
	return f, ch, nil
}

func (u *Updater) withTree(ctx context.Context, p *onerender.Page, t *onehtmla11y.AXTree) (*Facts, error) {
	if err := p.LayoutContext(ctx); err != nil {
		return nil, err
	}
	l := onerender.NewDisplayList()
	if err := p.PaintContext(ctx, l, onerender.PaintOptions{}); err != nil {
		return nil, fmt.Errorf("accessibility: paint: %w", err)
	}
	return fromLayout(ctx, p, l, u.opt, t)
}
