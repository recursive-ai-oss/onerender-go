package onerender

import "testing"

const closeWatchDoc = `<style>body{margin:0}dialog{width:100px;height:60px;top:100px;left:100px}div[popover]{width:50px;height:30px;margin:0;top:0;left:0}</style>
<dialog id=m closedby=none>m</dialog>
<dialog id=a closedby=any>a</dialog>
<dialog id=c closedby=closerequest>c</dialog>
<dialog id=n>n</dialog>
<dialog id=g closedby=garbage>g</dialog>
<div id=pa popover>pa</div><div id=ph popover=hint>ph</div><div id=pm popover=manual>pm</div>`

func closeWatchPage(t *testing.T) *Page {
	t.Helper()
	doc := parseHTML(t, closeWatchDoc)
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	// The host edits its own document and hands the change to the page.
	p.SetAttributeEditor(func(e AttributeEdit) {
		ed := doc.Edit()
		el := p.DOMNode(e.Node)
		var err error
		if e.Remove {
			err = ed.RemoveAttribute(el, e.Name)
		} else {
			err = ed.SetAttribute(el, e.Name, e.Value)
		}
		if err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		doc = cs.New
	})
	return p
}

func isOpen(p *Page, id NodeID) bool { return p.hasAttr(id, "open") || p.InTopLayer(id) }

// A close request closes the newest entry that takes one, whatever kind it
// is: closedby decides for dialogs, and a dialog that takes none stays on the
// stack without blocking older ones.
func TestCloseRequestStack(t *testing.T) {
	p := closeWatchPage(t)
	m, a, c, n, g := byID(t, p, "m"), byID(t, p, "a"), byID(t, p, "c"), byID(t, p, "n"), byID(t, p, "g")
	pa, pm := byID(t, p, "pa"), byID(t, p, "pm")
	if p.HasCloseWatcher() || p.RequestClose() {
		t.Fatal("empty page has a close watcher")
	}
	// Non-modal dialogs take a close request only with closerequest or any.
	_ = p.ShowDialog(n)
	_ = p.ShowDialog(g)
	if p.HasCloseWatcher() {
		t.Fatal("auto non-modal dialogs take no close request")
	}
	// Each watcher follows a key or button press, so each is a group of its own
	// (without one they would close together, see the group tests).
	gesture := func() { p.in().groupActivation = true }
	gesture()
	_ = p.ShowDialog(c)
	gesture()
	_ = p.ShowDialog(a)
	_ = p.ShowModal(m) // closedby=none: stays, takes nothing
	_ = p.ShowPopover(pm)
	if !p.HasCloseWatcher() {
		t.Fatal("no close watcher with closerequest and any dialogs open")
	}
	for i, want := range []NodeID{a, c} {
		if !p.RequestClose() {
			t.Fatalf("request %d not taken", i)
		}
		if isOpen(p, want) {
			t.Fatalf("request %d: dialog still open", i)
		}
	}
	if !isOpen(p, m) || !isOpen(p, n) || !isOpen(p, g) || !isOpen(p, pm) {
		t.Fatal("a request closed something that takes none")
	}
	if p.HasCloseWatcher() || p.RequestClose() {
		t.Fatal("watchers left")
	}
	// A modal dialog in the auto state takes one, and an auto popover too, newest first.
	p.CloseDialog(m, "", false)
	gesture()
	_ = p.ShowModal(g)
	gesture()
	_ = p.ShowPopover(pa)
	p.RequestClose()
	if p.InTopLayer(pa) || !p.InTopLayer(g) {
		t.Fatal("popover should close before the older modal dialog")
	}
	p.RequestClose()
	if p.InTopLayer(g) {
		t.Fatal("modal dialog should close")
	}
}

// Opening a dialog hides auto and hint popovers, not manual ones; an auto
// popover hides hints and a hint leaves auto popovers.
func TestDialogHidesPopoversAndHints(t *testing.T) {
	p := closeWatchPage(t)
	pa, ph, pm := byID(t, p, "pa"), byID(t, p, "ph"), byID(t, p, "pm")
	_ = p.ShowPopover(pa)
	_ = p.ShowPopover(ph)
	if !p.InTopLayer(pa) || !p.InTopLayer(ph) {
		t.Fatal("hint hid the auto popover")
	}
	_ = p.ShowPopover(pm)
	_ = p.HidePopover(pa)
	_ = p.ShowPopover(ph)
	_ = p.ShowPopover(pa) // an auto popover hides the hint
	if p.InTopLayer(ph) || !p.InTopLayer(pa) {
		t.Fatal("auto popover left the hint showing")
	}
	_ = p.ShowPopover(ph)
	_ = p.ShowDialog(byID(t, p, "n"))
	if p.InTopLayer(pa) || p.InTopLayer(ph) || !p.InTopLayer(pm) {
		t.Fatalf("dialog should hide auto and hint popovers only: %v", p.TopLayer())
	}
}

// A press and release outside a closedby=any dialog ask it to close; one
// that starts inside does not, and neither does closedby=closerequest. A
// modal dialog's backdrop counts as outside.
func TestLightDismissDialog(t *testing.T) {
	p := closeWatchPage(t)
	a, c := byID(t, p, "a"), byID(t, p, "c")
	click := func(x, y float64) {
		p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
		p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	}
	_ = p.ShowDialog(c)
	click(300, 250)
	if !isOpen(p, c) {
		t.Fatal("closerequest dialog light dismissed")
	}
	p.CloseDialog(c, "", false)
	_ = p.ShowDialog(a)
	click(200, 120) // inside
	if !isOpen(p, a) {
		t.Fatal("click inside closed it")
	}
	p.Pointer(PointerInput{Action: PointerDown, X: 200, Y: 120})
	p.Pointer(PointerInput{Action: PointerUp, X: 300, Y: 250})
	if !isOpen(p, a) {
		t.Fatal("press inside closed it")
	}
	click(300, 250)
	if isOpen(p, a) {
		t.Fatal("click outside left it open")
	}
	_ = p.ShowModal(a)
	click(250, 200)
	if !p.InTopLayer(a) {
		t.Fatal("click inside a modal dialog closed it")
	}
	click(350, 280) // backdrop
	if p.InTopLayer(a) {
		t.Fatal("click on the backdrop left it open")
	}
}

// closedby=none keeps Escape from closing a modal dialog.
func TestEscapeClosedByNone(t *testing.T) {
	p := closeWatchPage(t)
	m := byID(t, p, "m")
	_ = p.ShowModal(m)
	layerKey(p, "Escape")
	if !p.InTopLayer(m) {
		t.Fatal("Escape closed a closedby=none dialog")
	}
}
