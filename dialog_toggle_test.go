package onerender

import (
	"strings"
	"testing"
)

const dialogToggleDoc = `<style>body{margin:0}button{display:block;width:60px;height:24px;margin:0}dialog{width:200px;height:80px;top:60px}</style>
<button id=open>open</button>
<button id=cmdshow commandfor=d command=show-modal>show</button>
<button id=cmdclose commandfor=d command=close>close</button>
<button id=cmdreq commandfor=d command=request-close>req</button>
<dialog id=d><form method=dialog><button id=yes value=yes>yes</button></form></dialog>`

// dialogTogglePage makes a page whose attribute editor edits the page's own
// tree, and logs the events of the dialog: beforetoggle and toggle with their
// states and whether it is open, cancel and close.
func dialogTogglePage(t *testing.T) (*Page, NodeID, *[]string) {
	t.Helper()
	p := newTestPage(t, dialogToggleDoc, 300, 200)
	p.SetAttributeEditor(func(e AttributeEdit) {
		if e.Remove {
			p.Tree().RemoveAttr(e.Node, e.Name)
		} else {
			p.Tree().SetAttr(e.Node, e.Name, e.Value)
		}
	})
	d := byID(t, p, "d")
	var log []string
	for _, typ := range []string{EventBeforeToggle, EventToggle, EventCancel, EventClose} {
		p.AddEventListener(d, typ, func(e *Event) {
			s := e.Type
			if e.Type == EventBeforeToggle || e.Type == EventToggle {
				s += " " + e.OldState + ">" + e.NewState
			}
			if e.Type == EventBeforeToggle {
				if e.Cancelable {
					s += " cancelable"
				}
			}
			log = append(log, s)
		}, ListenerOptions{})
	}
	return p, d, &log
}

func takeLog(log *[]string) string {
	s := strings.Join(*log, ", ")
	*log = nil
	return s
}

// A modal dialog opens with a cancelable beforetoggle at once and toggle at
// the next frame; closing sends a beforetoggle that cannot be canceled, then
// toggle, then close (HTML Standard section 4.11.4).
func TestDialogToggleEventsOpenAndClose(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	if got, want := takeLog(log), "beforetoggle closed>open cancelable"; got != want {
		t.Fatalf("show: %q, want %q", got, want)
	}
	p.Frame()
	if got, want := takeLog(log), "toggle closed>open"; got != want {
		t.Fatalf("show frame: %q, want %q", got, want)
	}
	p.CloseDialog(d, "", false)
	if got, want := takeLog(log), "beforetoggle open>closed"; got != want {
		t.Fatalf("close: %q, want %q", got, want)
	}
	p.Frame()
	if got, want := takeLog(log), "toggle open>closed, close"; got != want {
		t.Fatalf("close frame: %q, want %q", got, want)
	}
}

// Escape queues close before toggle; a listener that cancels cancel stops it.
func TestDialogToggleEventsEscape(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	_ = p.ShowModal(d)
	p.Frame()
	takeLog(log)
	id := p.AddEventListener(d, EventCancel, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.KeyDown(KeyInput{Key: "a"}) // a user activation makes the cancel event cancelable
	layerKey(p, "Escape")
	p.Frame()
	if got, want := takeLog(log), "cancel"; got != want {
		t.Fatalf("canceled Escape: %q, want %q", got, want)
	}
	p.RemoveEventListener(id)
	layerKey(p, "Escape")
	p.Frame()
	if got, want := takeLog(log), "cancel, beforetoggle open>closed, close, toggle open>closed"; got != want {
		t.Fatalf("Escape: %q, want %q", got, want)
	}
}

// A listener that cancels the opening beforetoggle leaves the dialog closed
// and no toggle follows; show() opens without the top layer.
func TestDialogShowAndCanceledOpen(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	id := p.AddEventListener(d, EventBeforeToggle, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	_ = p.ShowModal(d)
	if err := p.ShowDialog(d); err != nil {
		t.Fatal(err)
	}
	p.Frame()
	if p.InTopLayer(d) || p.hasAttr(d, "open") {
		t.Fatal("a canceled beforetoggle opened the dialog")
	}
	if got, want := takeLog(log), "beforetoggle closed>open cancelable, beforetoggle closed>open cancelable"; got != want {
		t.Fatalf("canceled: %q, want %q", got, want)
	}
	p.RemoveEventListener(id)
	if err := p.ShowDialog(d); err != nil {
		t.Fatal(err)
	}
	if !p.hasAttr(d, "open") || p.InTopLayer(d) {
		t.Fatal("show() must open the dialog outside the top layer")
	}
	if err := p.ShowDialog(d); err != nil {
		t.Fatal(err) // open already: nothing
	}
	p.Frame()
	if got, want := takeLog(log), "beforetoggle closed>open cancelable, toggle closed>open"; got != want {
		t.Fatalf("show: %q, want %q", got, want)
	}
	p.CloseDialog(d, "", false)
	p.Frame()
	if got, want := takeLog(log), "beforetoggle open>closed, toggle open>closed, close"; got != want {
		t.Fatalf("close: %q, want %q", got, want)
	}
	if p.hasAttr(d, "open") {
		t.Fatal("close left the open attribute")
	}
}

// Changes before the toggle task runs make one event from the state the
// dialog started in, which stays ahead of a close already waiting (observed
// in Chrome).
func TestDialogToggleTasksCoalesce(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	_ = p.ShowDialog(d)
	p.CloseDialog(d, "", false)
	takeLog(log)
	p.Frame()
	if got, want := takeLog(log), "toggle closed>closed, close"; got != want {
		t.Fatalf("show then close: %q, want %q", got, want)
	}
	_ = p.ShowModal(d)
	p.Frame()
	p.CloseDialog(d, "", false)
	_ = p.ShowModal(d)
	takeLog(log)
	p.Frame()
	if got, want := takeLog(log), "toggle open>open, close"; got != want {
		t.Fatalf("close then showModal: %q, want %q", got, want)
	}
}

// The invoker commands and a method=dialog submission fire the same events.
func TestDialogToggleEventsFromCommandsAndSubmission(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	p.Activate(byID(t, p, "cmdshow"))
	p.Frame()
	if got, want := takeLog(log), "beforetoggle closed>open cancelable, toggle closed>open"; got != want {
		t.Fatalf("show-modal: %q, want %q", got, want)
	}
	if !p.InTopLayer(d) || !p.hasAttr(d, "open") {
		t.Fatal("show-modal did not open the dialog")
	}
	p.Activate(byID(t, p, "yes"))
	p.Frame()
	if got, want := takeLog(log), "beforetoggle open>closed, toggle open>closed, close"; got != want {
		t.Fatalf("method=dialog: %q, want %q", got, want)
	}
	_ = p.ShowModal(d)
	p.Frame()
	takeLog(log)
	p.RequestCloseDialog(d, "", false)
	p.Frame()
	if got, want := takeLog(log), "cancel, beforetoggle open>closed, toggle open>closed, close"; got != want {
		t.Fatalf("request-close: %q, want %q", got, want)
	}
}

// A listener that opens the dialog during the opening beforetoggle ends the
// call: no second open, one toggle.
func TestDialogOpenedByBeforeToggleListener(t *testing.T) {
	p, d, log := dialogTogglePage(t)
	var once bool
	p.AddEventListener(d, EventBeforeToggle, func(e *Event) {
		if !once && e.NewState == "open" {
			once = true
			_ = p.ShowDialog(d)
		}
	}, ListenerOptions{})
	_ = p.ShowModal(d)
	p.Frame()
	if p.InTopLayer(d) {
		t.Fatal("showModal went on after a listener opened the dialog")
	}
	if got := takeLog(log); strings.Count(got, "toggle closed>open,") > 0 || strings.Count(got, ", toggle closed>open") != 1 {
		t.Fatalf("events %q: want exactly one toggle", got)
	}
}

// A dialog closed and shown modally again in one task keeps the focus inside
// it: the focus fixup that follows a close only drops focus from an element
// that can no longer have it.
func TestDialogReopenedInSameTaskKeepsFocus(t *testing.T) {
	p := newTestPage(t, dialogFormPage, 300, 200)
	d := byID(t, p, "d")
	_ = p.ShowModal(d)
	p.Frame()
	in := p.Focused()
	if in == NoNode || !isAncestorOrSelf(p.tree, d, in) {
		t.Fatalf("focus after showModal: %v, want an element of the dialog", in)
	}
	p.CloseDialog(d, "", false)
	_ = p.ShowModal(d)
	p.Frame()
	if got := p.Focused(); got != in {
		t.Fatalf("focus after close and showModal in one task: %v, want %v", got, in)
	}
}
