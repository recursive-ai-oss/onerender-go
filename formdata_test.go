package onerender

import (
	"fmt"
	"strings"
	"testing"
)

const submitPage = `<style>body{margin:0}input,button,select,textarea{display:block;width:80px;height:20px;margin:0;padding:0}</style>
<form id=f action="/go" method=post><input name=t value="a b"><input type=checkbox name=c value=v checked><input type=checkbox name=off>
<input type=radio name=r value=1><input type=radio name=r value=2 checked><select name=s><option value=x>X</option><option selected>Yy</option></select>
<textarea name=ta>l1
l2</textarea><input type=hidden name=h value=hv><input name=dis value=no disabled><input name="" value=noname>
<button id=go name=btn value=pressed>go</button><button type=button name=nb>nb</button></form>`

func entryText(es []FormEntry) string {
	var sb strings.Builder
	for _, e := range es {
		fmt.Fprintf(&sb, "%s=%q;", e.Name, e.Value)
	}
	return sb.String()
}

// A submission nobody canceled builds the entry list, lets formdata
// listeners append, and gives the host the result.
func TestFormDataEventAndSubmission(t *testing.T) {
	p := newTestPage(t, submitPage, 300, 400)
	f := byID(t, p, "f")
	var order []string
	p.AddEventListener(f, EventSubmit, func(e *Event) { order = append(order, "submit") }, ListenerOptions{})
	p.AddEventListener(f, EventFormData, func(e *Event) {
		order = append(order, "formdata")
		if e.Interface() != "FormDataEvent" || e.FormData == nil {
			t.Errorf("formdata event interface %q data %v", e.Interface(), e.FormData)
			return
		}
		if n := e.FormData.Len(); n != 7 {
			t.Errorf("entries when the event fires: %d, want 7", n)
		}
		e.FormData.Append("extra", "1\n2")
	}, ListenerOptions{})
	var got FormSubmission
	p.SetSubmitHandler(func(s FormSubmission) { order = append(order, "host"); got = s })
	p.Activate(byID(t, p, "go"))
	if strings.Join(order, ",") != "submit,formdata,host" {
		t.Fatalf("order = %v", order)
	}
	want := `t="a b";c="v";r="2";s="Yy";ta="l1\nl2";h="hv";btn="pressed";extra="1\n2";`
	if g := entryText(got.Entries); g != want {
		t.Fatalf("entries:\n got %s\nwant %s", g, want)
	}
	if got.Action != "/go" || got.Method != "post" || got.Form != f || got.Submitter != byID(t, p, "go") {
		t.Fatalf("submission = %+v", got)
	}
}

func TestFormDataSkippedWhenSubmitCanceled(t *testing.T) {
	p := newTestPage(t, submitPage, 300, 400)
	f := byID(t, p, "f")
	p.AddEventListener(f, EventSubmit, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	fired, handled := false, false
	p.AddEventListener(f, EventFormData, func(e *Event) { fired = true }, ListenerOptions{})
	p.SetSubmitHandler(func(FormSubmission) { handled = true })
	p.Activate(byID(t, p, "go"))
	if fired || handled {
		t.Fatalf("canceled submit: formdata %v, host %v", fired, handled)
	}
}

// A method=dialog form closes its dialog with the submitter's value instead.
func TestDialogFormClosesWithReturnValue(t *testing.T) {
	p := newTestPage(t, `<dialog id=d open><form method=dialog><button id=ok value=yes>ok</button></form></dialog>`, 300, 200)
	d := byID(t, p, "d")
	p.SetAttributeEditor(func(e AttributeEdit) { p.Tree().RemoveAttr(e.Node, e.Name) })
	closed := false
	p.AddEventListener(d, EventClose, func(e *Event) { closed = true }, ListenerOptions{})
	handled := false
	p.SetSubmitHandler(func(FormSubmission) { handled = true })
	p.Activate(byID(t, p, "ok"))
	p.Frame()
	if !closed || p.DialogReturnValue(d) != "yes" || handled {
		t.Fatalf("closed %v, return value %q, host %v", closed, p.DialogReturnValue(d), handled)
	}
}
