package onerender

import (
	"strings"
	"testing"
)

const dialogFormPage = `<style>body{margin:0}button{display:block;width:60px;height:24px;margin:0}dialog{width:200px;height:80px;top:60px}</style>
<button id=open>open</button><dialog id=d open><form method=dialog><button id=yes value=yes>yes</button><button id=no value=no>no</button></form></dialog>`

// Showing a modal dialog moves focus with the usual order (blur, focusout,
// focus, focusin); when a method=dialog submission closes it, browsers send
// focusout and focusin after blur and focus (UI Events section 5.2.4 leaves
// the order of the pair open; observed in Chrome).
func TestDialogCloseFocusEventOrder(t *testing.T) {
	p := newTestPage(t, dialogFormPage, 300, 200)
	open, d, yes := byID(t, p, "open"), byID(t, p, "d"), byID(t, p, "yes")
	var log []string
	for _, typ := range []string{"blur", "focus", "focusout", "focusin"} {
		for _, n := range []NodeID{open, yes} {
			id := n
			p.AddEventListener(id, typ, func(e *Event) { log = append(log, e.Type+"@"+nameOf(p, id)) }, ListenerOptions{})
		}
	}
	p.Focus(open, FocusOptions{})
	log = nil
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(log, " "), "blur@open focusout@open focus@yes focusin@yes"; got != want {
		t.Fatalf("show: %s, want %s", got, want)
	}
	log = nil
	p.SetAttributeEditor(func(e AttributeEdit) {
		if e.Remove {
			p.Tree().RemoveAttr(e.Node, e.Name)
		}
	})
	p.Activate(yes)
	if got, want := strings.Join(log, " "), "blur@yes focus@open focusout@yes focusin@open"; got != want {
		t.Fatalf("close: %s, want %s", got, want)
	}
	if p.Focused() != open {
		t.Fatalf("focus = %v, want the opener", p.Focused())
	}
}

// close() and Escape return focus with the plain order.
func TestDialogScriptCloseFocusOrder(t *testing.T) {
	p := newTestPage(t, dialogFormPage, 300, 200)
	open, d, yes := byID(t, p, "open"), byID(t, p, "d"), byID(t, p, "yes")
	var log []string
	for _, typ := range []string{"blur", "focus", "focusout", "focusin"} {
		for _, n := range []NodeID{open, yes} {
			id := n
			p.AddEventListener(id, typ, func(e *Event) { log = append(log, e.Type+"@"+nameOf(p, id)) }, ListenerOptions{})
		}
	}
	p.Focus(open, FocusOptions{})
	_ = p.ShowModal(d)
	log = nil
	p.CloseDialog(d, "", false)
	if got, want := strings.Join(log, " "), "blur@yes focusout@yes focus@open focusin@open"; got != want {
		t.Fatalf("close: %s, want %s", got, want)
	}
}

// A modal dialog with nothing focusable inside takes the focus itself, and
// gives it back to the previous element when it closes (HTML Standard section
// 4.11.4, the dialog focusing steps).
func TestShowModalWithoutFocusableTakesFocus(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}button{display:block;width:60px;height:24px;margin:0}dialog{width:200px;height:80px}</style><button id=open>open</button><dialog id=d open><p>text only</p></dialog>`, 300, 200)
	open, d := byID(t, p, "open"), byID(t, p, "d")
	p.Focus(open, FocusOptions{})
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	if p.Focused() != d {
		t.Fatalf("focus = %v, want the dialog %v", p.Focused(), d)
	}
	p.CloseDialog(d, "", false)
	if p.Focused() != open {
		t.Fatalf("after close focus = %v, want the opener %v", p.Focused(), open)
	}
}

// The page behind a modal takes no hover as the pointer passes over it.
func TestPageBehindModalTakesNoHover(t *testing.T) {
	p := newTestPage(t, modalPage+`<style>#other:hover{background:red}</style>`, 300, 200)
	other, d := byID(t, p, "other"), byID(t, p, "d")
	if err := p.ShowModal(d); err != nil {
		t.Fatal(err)
	}
	p.Pointer(PointerInput{Action: PointerMove, X: 10, Y: 30})
	p.Frame()
	if p.Hovered(other) {
		t.Fatal("a button behind the modal is hovered")
	}
	p.CloseDialog(d, "", false)
	p.Frame()
	if !p.Hovered(other) {
		t.Fatal("hover did not move to the button once the modal closed")
	}
}

// A formdata entry keeps the LF line breaks of a textarea's value, whatever
// the markup or a script wrote; CRLF belongs to the encoding the host picks
// (HTML Standard section 4.10.21.7).
func TestFormDataEntriesKeepLF(t *testing.T) {
	p := newTestPage(t, `<form id=f><textarea id=ta name=a></textarea><input name=t><button id=go>go</button></form>`, 300, 200)
	p.SetValue(byID(t, p, "ta"), "one\r\ntwo\rthree\nfour")
	var got FormSubmission
	p.SetSubmitHandler(func(s FormSubmission) { got = s })
	p.Activate(byID(t, p, "go"))
	if g, want := entryText(got.Entries), `a="one\ntwo\nthree\nfour";t="";`; g != want {
		t.Fatalf("entries %s, want %s", g, want)
	}
}

func nameOf(p *Page, id NodeID) string {
	v, _ := p.Tree().Attr(id, "id")
	return v
}
