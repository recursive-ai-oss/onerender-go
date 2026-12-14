package onerender

import "testing"

// A popover that script shows over a modal dialog, with no key or button press
// between, joins the dialog's close-watcher group: one close request closes
// both (HTML Standard section 6.12.3, close watcher groups).
func TestCloseRequestClosesAGroup(t *testing.T) {
	p := closeWatchPage(t)
	n, pa := byID(t, p, "n"), byID(t, p, "pa")
	_ = p.ShowModal(n)
	_ = p.ShowPopover(pa)
	if !isOpen(p, n) || !isOpen(p, pa) {
		t.Fatal("setup: both should be open")
	}
	if !p.RequestClose() {
		t.Fatal("close request not taken")
	}
	if isOpen(p, n) || isOpen(p, pa) {
		t.Fatalf("one request left the dialog open %v or the popover open %v", isOpen(p, n), isOpen(p, pa))
	}
	if p.RequestClose() {
		t.Fatal("a second request found something to close")
	}
}

// After a key press the next watcher starts a group of its own.
func TestCloseRequestGroupAfterActivation(t *testing.T) {
	p := closeWatchPage(t)
	n, pa := byID(t, p, "n"), byID(t, p, "pa")
	_ = p.ShowModal(n)
	p.in().groupActivation = true // as a button or key press leaves it
	_ = p.ShowPopover(pa)
	p.RequestClose()
	if isOpen(p, pa) || !isOpen(p, n) {
		t.Fatal("the popover alone should have closed")
	}
	p.RequestClose()
	if isOpen(p, n) {
		t.Fatal("the dialog should have closed with the second request")
	}
}
