package onerender

import (
	"strings"
	"testing"
)

func layerClick(p *Page, x, y float64) {
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
	p.Frame()
}

func layerKey(p *Page, key string) {
	p.KeyDown(KeyInput{Key: key})
	p.KeyUp(KeyInput{Key: key})
	p.Frame()
}

const modalPage = `<style>body{margin:0} button{width:60px;height:20px;margin:0;display:block}
dialog{margin:0;padding:0;border:0;width:120px;height:60px;top:100px;left:100px}</style>
<button id=opener>open</button><button id=other>other</button>
<dialog id=d open><button id=in1>one</button><button id=in2>two</button></dialog>`

// While a modal dialog is shown the rest of the page is inert: hit testing
// reaches the backdrop (which answers as the dialog), focus cannot move to
// the page, and Tab stays inside.
func TestModalDialogBlocksThePage(t *testing.T) {
	p := newTestPage(t, modalPage, 300, 200)
	d, other, in1, in2 := byID(t, p, "d"), byID(t, p, "other"), byID(t, p, "in1"), byID(t, p, "in2")
	if got := p.ElementFromPoint(10, 30); got != other {
		t.Fatalf("before: hit %v, want the other button", got)
	}
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	if got := p.ElementFromPoint(10, 30); got != d {
		t.Fatalf("modal: hit %v, want the dialog through its backdrop", got)
	}
	if !p.Inert(other) || p.Inert(in1) || p.Inert(d) {
		t.Fatalf("inert: other %v, in1 %v, dialog %v", p.Inert(other), p.Inert(in1), p.Inert(d))
	}
	if p.Focusable(other) || !p.Focusable(in1) {
		t.Fatal("focus is not confined to the dialog")
	}
	if p.Focused() != in1 {
		t.Fatalf("focus = %v, want the dialog's first focusable %v", p.Focused(), in1)
	}
	if p.Focus(other, FocusOptions{}) {
		t.Fatal("focus moved to inert content")
	}
	for i := 0; i < 3; i++ {
		p.KeyDown(KeyInput{Key: "Tab"})
		p.KeyUp(KeyInput{Key: "Tab"})
		if f := p.Focused(); f != in1 && f != in2 && f != NoNode {
			t.Fatalf("Tab left the dialog: %v", f)
		}
	}
	if p.UsedUserSelect(p.Tree().FirstChild(byID(t, p, "opener"))) != UserSelectNone {
		t.Fatal("text outside the dialog is selectable")
	}
	p.CloseModal(d)
	if got := p.ElementFromPoint(10, 30); got != other || p.Inert(other) {
		t.Fatalf("after close: hit %v inert %v", got, p.Inert(other))
	}
}

func TestInertAttribute(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}button{width:60px;height:20px;display:block;margin:0}</style><div inert><button id=a>a</button></div><button id=b>b</button>`, 300, 200)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	if p.Focusable(a) || !p.Focusable(b) {
		t.Fatal("inert attribute does not block focus")
	}
	if got := p.ElementFromPoint(10, 10); got == a {
		t.Fatal("inert button was hit")
	}
	if got := p.ElementFromPoint(10, 30); got != b {
		t.Fatalf("hit %v, want b", got)
	}
	for _, id := range p.TabOrder() {
		if id == a {
			t.Fatal("inert button is in the tab order")
		}
	}
}

// Escape asks the topmost modal dialog to cancel; unless a listener cancels
// the event it closes: the open attribute goes (through the host), close
// fires, and focus is back on the element that had it.
func TestEscapeClosesModalDialogAndRestoresFocus(t *testing.T) {
	p := newTestPage(t, modalPage, 300, 200)
	d, opener := byID(t, p, "d"), byID(t, p, "opener")
	var log []string
	p.AddEventListener(d, EventCancel, func(e *Event) { log = append(log, "cancel") }, ListenerOptions{})
	p.AddEventListener(d, EventClose, func(e *Event) { log = append(log, "close") }, ListenerOptions{})
	p.SetAttributeEditor(func(e AttributeEdit) {
		log = append(log, "edit "+e.Name)
		if e.Remove {
			p.Tree().RemoveAttr(e.Node, e.Name)
		}
	})
	p.Focus(opener, FocusOptions{})
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	layerKey(p, "Escape")
	if got, want := strings.Join(log, ","), "cancel,edit open,close"; got != want {
		t.Fatalf("events = %s, want %s", got, want)
	}
	if p.InTopLayer(d) {
		t.Fatal("dialog still in the top layer")
	}
	if p.Focused() != opener {
		t.Fatalf("focus = %v, want it back on the opener %v (not lost)", p.Focused(), opener)
	}
	// A canceled cancel keeps it open.
	log = nil
	p.Tree().SetAttr(d, "open", "")
	_ = p.ShowModal(d)
	id := p.AddEventListener(d, EventCancel, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.KeyDown(KeyInput{Key: "a"}) // a user activation makes the cancel event cancelable
	layerKey(p, "Escape")
	if !p.InTopLayer(d) {
		t.Fatal("a canceled cancel event still closed the dialog")
	}
	p.RemoveEventListener(id)
	layerKey(p, "Escape")
	if p.InTopLayer(d) {
		t.Fatal("second Escape did not close")
	}
}

const popoverDocPage = `<style>body{margin:0} button{width:50px;height:20px;display:block;margin:0}
[popover]{margin:0;padding:0;border:0;width:80px;height:40px;position:fixed;left:150px;background:#ccc}
#pa{top:0}#pb{top:60px}#pm{top:120px}</style>
<button id=ta popovertarget=pa>a</button><button id=tb popovertarget=pb>b</button><button id=tm popovertarget=pm>m</button>
<div id=pa popover><button id=ia>x</button></div><div id=pb popover></div><div id=pm popover=manual></div><p id=far style="position:fixed;left:0;top:150px">far</p>`

// popovertarget toggles a popover, with beforetoggle before and toggle after,
// each carrying the states.
func TestPopoverTargetTogglesWithEvents(t *testing.T) {
	p := newTestPage(t, popoverDocPage, 300, 200)
	pa := byID(t, p, "pa")
	var log []string
	for _, typ := range []string{EventBeforeToggle, EventToggle} {
		p.AddEventListener(pa, typ, func(e *Event) {
			log = append(log, e.Type+" "+e.OldState+">"+e.NewState+" showing="+yesNo(p.InTopLayer(pa)))
		}, ListenerOptions{})
	}
	layerClick(p, 10, 10)
	if !p.InTopLayer(pa) {
		t.Fatal("click on the invoker did not show the popover")
	}
	layerClick(p, 10, 10)
	if p.InTopLayer(pa) {
		t.Fatal("second click did not hide it")
	}
	want := "beforetoggle closed>open showing=false,toggle closed>open showing=true,beforetoggle open>closed showing=true,toggle open>closed showing=false"
	if got := strings.Join(log, ","); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
}

func yesNo(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func TestPopoverLightDismissAndEscape(t *testing.T) {
	p := newTestPage(t, popoverDocPage, 300, 200)
	pa, pb, pm := byID(t, p, "pa"), byID(t, p, "pb"), byID(t, p, "pm")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.ShowPopover(pm))
	must(p.ShowPopover(pa))
	layerClick(p, 160, 10) // inside the popover: it stays
	if !p.InTopLayer(pa) {
		t.Fatal("a click inside the popover dismissed it")
	}
	// showing another auto popover closes the first, which is not its ancestor
	must(p.ShowPopover(pb))
	if p.InTopLayer(pa) || !p.InTopLayer(pb) {
		t.Fatalf("showing pb: pa %v pb %v", p.InTopLayer(pa), p.InTopLayer(pb))
	}
	layerClick(p, 10, 170) // outside: auto popovers close, manual stays
	if p.InTopLayer(pb) || !p.InTopLayer(pm) {
		t.Fatalf("outside click: pb %v pm %v", p.InTopLayer(pb), p.InTopLayer(pm))
	}
	must(p.ShowPopover(pb))
	layerKey(p, "Escape")
	if p.InTopLayer(pb) || !p.InTopLayer(pm) {
		t.Fatalf("Escape: pb %v pm %v", p.InTopLayer(pb), p.InTopLayer(pm))
	}
	layerKey(p, "Escape")
	if !p.InTopLayer(pm) {
		t.Fatal("Escape closed a manual popover")
	}
}

// A nested popover keeps its ancestor open when it shows.
func TestPopoverNestedKeepsAncestor(t *testing.T) {
	p := newTestPage(t, `<div id=o popover><div id=i popover></div></div><div id=x popover></div>`, 300, 200)
	o, i, x := byID(t, p, "o"), byID(t, p, "i"), byID(t, p, "x")
	_ = p.ShowPopover(o)
	_ = p.ShowPopover(i)
	if !p.InTopLayer(o) || !p.InTopLayer(i) {
		t.Fatal("showing a nested popover closed its ancestor")
	}
	_ = p.ShowPopover(x)
	if p.InTopLayer(o) || p.InTopLayer(i) {
		t.Fatal("an unrelated popover left the others open")
	}
	_ = p.ShowPopover(o)
	_ = p.ShowPopover(i)
	_ = p.HidePopover(o)
	if p.InTopLayer(i) {
		t.Fatal("hiding a popover left its descendant showing")
	}
}

// A beforetoggle listener that cancels keeps the popover hidden.
func TestPopoverBeforeToggleCancel(t *testing.T) {
	p := newTestPage(t, `<div id=o popover></div>`, 300, 200)
	o := byID(t, p, "o")
	p.AddEventListener(o, EventBeforeToggle, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	_ = p.ShowPopover(o)
	if p.InTopLayer(o) {
		t.Fatal("a canceled beforetoggle still showed the popover")
	}
}

// The toggle event is a task of its own: it fires at the next frame, after
// the listeners of whatever caused it, and a popover shown and hidden within
// one frame fires one event carrying the first old state.
func TestPopoverToggleFiresAtFrame(t *testing.T) {
	p := newTestPage(t, popoverDocPage, 300, 200)
	pb := byID(t, p, "pb")
	var log []string
	for _, typ := range []string{EventBeforeToggle, EventToggle} {
		p.AddEventListener(pb, typ, func(e *Event) { log = append(log, e.Type+" "+e.OldState+">"+e.NewState) }, ListenerOptions{})
	}
	if err := p.ShowPopover(pb); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(log, ","); got != "beforetoggle closed>open" {
		t.Fatalf("before the frame: %s", got)
	}
	p.Frame()
	if err := p.HidePopover(pb); err != nil {
		t.Fatal(err)
	}
	if err := p.ShowPopover(pb); err != nil {
		t.Fatal(err)
	}
	p.Frame()
	if got, want := strings.Join(log, ","), "beforetoggle closed>open,toggle closed>open,beforetoggle open>closed,beforetoggle closed>open,toggle open>open"; got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
}
