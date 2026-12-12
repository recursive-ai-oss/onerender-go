package onerender

import "testing"

const modalPopoverPage = `<style>body{margin:0}dialog{position:fixed;left:0;top:0;width:200px;height:150px;margin:0;padding:0;border:0}
#in{position:fixed;left:210px;top:0;width:80px;height:40px;margin:0;padding:0;border:0}
#out{position:fixed;left:210px;top:60px;width:80px;height:40px;margin:0;padding:0;border:0}
button{width:70px;height:30px;margin:0}</style>
<button id=page>page</button>
<dialog id=d open><button id=db>in dialog</button><div id=in popover=manual><button id=pb>pop</button></div></dialog>
<div id=out popover=manual><button id=ob>out</button></div>`

func hitID(t *testing.T, p *Page, x, y float64) NodeID {
	t.Helper()
	r, ok := p.HitTest(x, y)
	if !ok {
		t.Fatalf("no hit at %v,%v", x, y)
	}
	return r.Element
}

// A popover shown inside a modal dialog lies above the dialog in the top
// layer and takes hits and focus; one shown after the dialog from outside it
// is blocked like the page, and the dialog's backdrop takes its hits (HTML
// Standard sections 6.6.1 and 6.12.3; observed in browsers).
func TestPopoverAboveModalDialogTakesInput(t *testing.T) {
	p := newTestPage(t, modalPopoverPage, 400, 300)
	d, in, out := byID(t, p, "d"), byID(t, p, "in"), byID(t, p, "out")
	pb, ob, page := byID(t, p, "pb"), byID(t, p, "ob"), byID(t, p, "page")
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	if err := p.ShowPopover(out); err != nil {
		t.Fatal(err)
	}
	if err := p.ShowPopover(in); err != nil {
		t.Fatal(err)
	}
	if !p.Inert(page) || p.Inert(pb) || !p.Inert(ob) {
		t.Fatalf("inert: page %v popover-in-dialog %v popover-after %v", p.Inert(page), p.Inert(pb), p.Inert(ob))
	}
	if got := hitID(t, p, 230, 15); got != pb {
		t.Errorf("hit in the popover inside the dialog = %v %s, want %v", got, p.tree.Tag(got), pb)
	}
	if got := p.ElementFromPoint(230, 75); got != d {
		t.Errorf("hit in the popover shown after the dialog = %v, want the dialog %v", got, d)
	}
	p.Pointer(PointerInput{Action: PointerDown, X: 230, Y: 15})
	p.Pointer(PointerInput{Action: PointerUp, X: 230, Y: 15})
	if p.Focused() != pb {
		t.Errorf("focus after a press on the popover = %v, want %v", p.Focused(), pb)
	}
	if !p.InTopLayer(in) {
		t.Error("a press inside the popover closed it")
	}
}

// A popover shown before the modal dialog lies below it: the dialog blocks
// it.
func TestPopoverBelowModalDialogIsInert(t *testing.T) {
	p := newTestPage(t, modalPopoverPage, 400, 300)
	d, out := byID(t, p, "d"), byID(t, p, "out")
	_ = p.ShowPopover(out)
	_ = p.ShowModal(d)
	if !p.Inert(byID(t, p, "ob")) {
		t.Error("a popover shown before the modal dialog is not inert")
	}
}

// A press on the plain area of an open non-modal dialog focuses the dialog.
func TestPressOnNonModalDialogFocusesIt(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}dialog{position:fixed;left:0;top:0;width:200px;height:150px;margin:0;padding:0;border:0}</style><dialog id=d open><p>text</p></dialog>`, 400, 300)
	p.Pointer(PointerInput{Action: PointerDown, X: 150, Y: 120})
	p.Pointer(PointerInput{Action: PointerUp, X: 150, Y: 120})
	if p.Focused() != byID(t, p, "d") {
		t.Errorf("focus = %v, want the dialog", p.Focused())
	}
}

// Hit testing follows the order the top layer was filled in, not document
// order: the popover shown last is above the others even where the document
// lists it first, and below it the one shown before.
func TestHitFollowsTopLayerOrder(t *testing.T) {
	const page = `<style>body{margin:0}[popover]{position:fixed;left:0;top:0;width:100px;height:100px;margin:0;padding:0;border:0}</style><div id=a popover=manual></div><div id=d popover=manual></div><div id=b popover=manual></div>`
	p := newTestPage(t, page, 200, 200)
	a, d, b := byID(t, p, "a"), byID(t, p, "d"), byID(t, p, "b")
	_ = p.ShowPopover(b)
	_ = p.ShowPopover(d)
	_ = p.ShowPopover(a)
	if got := p.ElementFromPoint(50, 50); got != a {
		t.Errorf("hit = %v, want the popover shown last, %v", got, a)
	}
	_ = p.HidePopover(a)
	if got := p.ElementFromPoint(50, 50); got != d {
		t.Errorf("hit = %v, want %v, shown after the popover below it", got, d)
	}
}

// The :hover chain of a top-layer box ends at that box: the document
// ancestors of a showing popover are not hovered with it (HTML Standard
// section 6.12.3; observed in browsers).
func TestHoverChainStopsAtTopLayerBox(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}#w{width:100px;height:20px}[popover]{position:fixed;left:150px;top:100px;width:50px;height:50px;margin:0;padding:0;border:0}</style><div id=w><div id=pop popover=manual><span id=s>x</span></div></div>`, 300, 300)
	pop, w, s := byID(t, p, "pop"), byID(t, p, "w"), byID(t, p, "s")
	_ = p.ShowPopover(pop)
	p.Pointer(PointerInput{Action: PointerMove, X: 152, Y: 105})
	if !p.Hovered(pop) || !p.Hovered(s) || p.Hovered(w) {
		t.Errorf("hovered: popover %v child %v ancestor %v", p.Hovered(pop), p.Hovered(s), p.Hovered(w))
	}
}
