package onerender

import (
	"strconv"
	"strings"
	"testing"
)

const invokerPage = `<style>body{margin:0} button{width:60px;height:20px;margin:0;display:block}
dialog{margin:0;padding:0;border:0;width:120px;height:60px;top:100px;left:100px}
[popover]{margin:0;padding:0;border:0;width:80px;height:40px;position:fixed;left:150px;top:0;background:#ccc}</style>
<button id=b0 commandfor=d command=show-modal>m</button>
<button id=b1 commandfor=d command=close value=ok>c</button>
<button id=b2 commandfor=d command=request-close value=rq>r</button>
<button id=b3 commandfor=pop command=toggle-popover>t</button>
<button id=b4 commandfor=pop command=--custom>x</button>
<button id=b5 commandfor=pop command=nonsense>n</button>
<button id=b6 commandfor=far command=show-modal>f</button>
<dialog id=d><button id=in>in</button></dialog><div id=pop popover>p</div><p id=far>far</p>`

func invokerPage2(t *testing.T) (*Page, *[]string) {
	p := newTestPage(t, invokerPage, 300, 200)
	p.SetAttributeEditor(func(e AttributeEdit) {
		if e.Remove {
			p.Tree().RemoveAttr(e.Node, e.Name)
		} else {
			p.Tree().SetAttr(e.Node, e.Name, e.Value)
		}
	})
	var log []string
	for _, id := range []string{"d", "pop", "far"} {
		n := byID(t, p, id)
		for _, typ := range []string{EventCommand, EventCancel, EventClose, EventBeforeToggle, EventToggle} {
			id, typ := id, typ
			p.AddEventListener(n, typ, func(e *Event) {
				s := id + ":" + typ
				if typ == EventCommand {
					s += "(" + e.Command + " from " + p.Tree().Tag(e.Source) + "#" + invAttr(p, e.Source, "id") + " cancelable=" + strconv.FormatBool(e.Cancelable) + " bubbles=" + strconv.FormatBool(e.Bubbles) + " iface=" + e.Interface() + ")"
				}
				log = append(log, s)
			}, ListenerOptions{})
		}
	}
	return p, &log
}

func invAttr(p *Page, id NodeID, name string) string {
	v, _ := p.Tree().Attr(id, name)
	return v
}

// HTML Standard section 4.10.6: a command button fires a cancelable command
// event at its target, then acts on it.
func TestInvokerDialogCommands(t *testing.T) {
	p, log := invokerPage2(t)
	d := byID(t, p, "d")
	p.Activate(byID(t, p, "b0"))
	if !p.InTopLayer(d) || !p.Tree().attrBool(d, "open") {
		t.Fatalf("show-modal did not open the dialog (top layer %v)", p.InTopLayer(d))
	}
	p.Activate(byID(t, p, "b0")) // already open: the event fires, nothing else
	p.Frame()
	p.Tree().SetAttr(byID(t, p, "b2"), "commandfor", "d")
	p.Layout()
	p.Activate(byID(t, p, "b2"))
	p.Frame()
	if p.InTopLayer(d) {
		t.Fatal("request-close left the dialog open")
	}
	if got := p.DialogReturnValue(d); got != "rq" {
		t.Errorf("return value %q, want rq", got)
	}
	want := "d:command(show-modal from button#b0 cancelable=true bubbles=false iface=CommandEvent),d:beforetoggle," +
		"d:command(show-modal from button#b0 cancelable=true bubbles=false iface=CommandEvent),d:toggle," +
		"d:command(request-close from button#b2 cancelable=true bubbles=false iface=CommandEvent),d:cancel,d:beforetoggle,d:toggle,d:close"
	if got := strings.Join(*log, ","); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
}

func TestInvokerCloseCarriesValueAndCancelStops(t *testing.T) {
	p, log := invokerPage2(t)
	d := byID(t, p, "d")
	p.Activate(byID(t, p, "b0"))
	id := p.AddEventListener(d, EventCommand, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.Activate(byID(t, p, "b1"))
	if !p.InTopLayer(d) {
		t.Fatal("a canceled command still closed the dialog")
	}
	p.RemoveEventListener(id)
	p.Activate(byID(t, p, "b1"))
	p.Frame()
	if p.InTopLayer(d) || p.DialogReturnValue(d) != "ok" {
		t.Fatalf("close: top layer %v, return value %q", p.InTopLayer(d), p.DialogReturnValue(d))
	}
	_ = log
}

func TestInvokerPopoverAndCustomCommands(t *testing.T) {
	p, log := invokerPage2(t)
	pop := byID(t, p, "pop")
	b3 := byID(t, p, "b3")
	p.Activate(b3)
	if !p.InTopLayer(pop) {
		t.Fatal("toggle-popover did not show")
	}
	p.Activate(byID(t, p, "b4")) // custom: event only
	p.Activate(byID(t, p, "b5")) // unknown: nothing, not even an event
	p.Activate(byID(t, p, "b6")) // show-modal on a non-dialog: nothing
	p.Frame()
	if !p.InTopLayer(pop) {
		t.Fatal("a custom command changed the popover")
	}
	p.Activate(b3)
	p.Frame()
	if p.InTopLayer(pop) {
		t.Fatal("second toggle-popover did not hide")
	}
	got := strings.Join(*log, "|")
	for _, w := range []string{"pop:command(toggle-popover", "pop:beforetoggle", "pop:toggle", "pop:command(--custom"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
	if strings.Contains(got, "nonsense") || strings.Contains(got, "far:") {
		t.Errorf("an unknown command or a dialog command on another element fired an event: %s", got)
	}
}

// A button that submits a form runs no command, and an input does not either.
func TestInvokerIgnoredOnSubmitButtonsAndInputs(t *testing.T) {
	p := newTestPage(t, `<form><button id=s commandfor=x command=--c>s</button></form><input type=button id=i commandfor=x command=--c value=i><button id=n commandfor=x command=--c type=button>n</button><div id=x></div>`, 300, 100)
	var n int
	p.AddEventListener(byID(t, p, "x"), EventCommand, func(e *Event) { n++ }, ListenerOptions{})
	p.AddEventListener(byID(t, p, "s"), "click", func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.Activate(byID(t, p, "s"))
	p.Activate(byID(t, p, "i"))
	if n != 0 {
		t.Fatalf("%d commands from a submit button and an input", n)
	}
	p.Activate(byID(t, p, "n"))
	if n != 1 {
		t.Fatalf("%d commands from a plain button, want 1", n)
	}
}
