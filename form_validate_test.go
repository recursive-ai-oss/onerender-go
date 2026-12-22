package onerender

import "testing"

const valHTML = `<body style="margin:0;font:16px Liberation Sans"><form id=f><input id=a required><input id=em type=email value="x"><input id=url type=url value="zz"><input id=n type=number min=2 max=10 step=3 value="7"><input id=lo type=number min=5 value=1><input id=hi type=number max=5 value=9><input id=pat pattern="[a-z]+" title="lowercase letters" value="AB"><input id=ml maxlength=3 value=ok><input id=sl minlength=5 value=abc><input id=cb type=checkbox required><input id=ok value=fine></form><fieldset id=fs><input id=fa required></fieldset>`

func TestValidationMessages(t *testing.T) {
	p := newTestPage(t, valHTML, 600, 300)
	for id, want := range map[string]string{
		"a":   "Please fill out this field.",
		"em":  "Please include an '@' in the email address. 'x' is missing an '@'.",
		"url": "Please enter a URL.",
		"n":   "Please enter a valid value. The two nearest valid values are 5 and 8.",
		"lo":  "Value must be greater than or equal to 5.",
		"hi":  "Value must be less than or equal to 5.",
		"pat": "Please match the requested format.",
		"cb":  "Please check this box if you want to proceed.",
		"ok":  "",
	} {
		if got := p.ValidationMessage(byID(t, p, id)); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

func TestCustomValidity(t *testing.T) {
	p := newTestPage(t, valHTML, 600, 300)
	id := byID(t, p, "ok")
	p.SetCustomValidity(id, "no good")
	if v, f := p.Validity(id); v || !f.Has(ValidityCustomError) || f.String() != "customError" {
		t.Fatalf("validity %v %v", v, f)
	}
	if p.ValidationMessage(id) != "no good" {
		t.Fatal(p.ValidationMessage(id))
	}
	p.SetCustomValidity(id, "")
	if v, _ := p.Validity(id); !v {
		t.Fatal("still invalid")
	}
}

func TestReportValidityFocusesFirstAndShowsBubble(t *testing.T) {
	p := newTestPage(t, valHTML, 600, 300)
	f, a := byID(t, p, "f"), byID(t, p, "a")
	var invalids []string
	for _, id := range []string{"a", "em", "ok"} {
		n := id
		p.AddEventListener(byID(t, p, id), EventInvalid, func(e *Event) {
			invalids = append(invalids, n)
			if e.Bubbles || !e.Cancelable {
				t.Errorf("invalid event bubbles=%v cancelable=%v", e.Bubbles, e.Cancelable)
			}
		}, ListenerOptions{})
	}
	if p.ReportValidity(f) {
		t.Fatal("form reported valid")
	}
	if len(invalids) != 2 || invalids[0] != "a" || invalids[1] != "em" {
		t.Fatalf("invalid events %v", invalids)
	}
	if p.Focused() != a {
		t.Fatalf("focus %v", p.Focused())
	}
	b, ok := p.ValidationBubble()
	if !ok || b.Message != "Please fill out this field." || b.Node != a {
		t.Fatalf("bubble %+v %v", b, ok)
	}
	r, _ := p.BoundingClientRect(a)
	if b.Rect.Y < r.Y+r.H || b.Rect.X != r.X {
		t.Fatalf("bubble %v not under the control %v", b.Rect, r)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range l.Items() {
		if it.ID.Part() == ItemPartValidationBubble {
			found = true
		}
	}
	if !found {
		t.Fatal("bubble not painted")
	}
	// editing the control, or a key, takes the bubble away
	p.InsertText("x")
	if _, ok := p.ValidationBubble(); ok {
		t.Fatal("bubble stayed after an edit")
	}
	// A fieldset is barred from constraint validation: reporting it is true and
	// shows no bubble, though a control inside it is invalid.
	if !p.ReportValidity(byID(t, p, "fs")) {
		t.Fatal("a fieldset reported invalid")
	}
	if b, ok := p.ValidationBubble(); ok {
		t.Fatalf("fieldset report showed a bubble: %+v", b)
	}
	p.ReportValidity(byID(t, p, "fa"))
	if b, ok := p.ValidationBubble(); !ok || b.Node != byID(t, p, "fa") {
		t.Fatalf("control report: %+v", b)
	}
	p.KeyDown(KeyInput{Key: "a"})
	if _, ok := p.ValidationBubble(); ok {
		t.Fatal("bubble stayed after a key")
	}
}

func TestReportValidityCanceledInvalidKeepsFocusAway(t *testing.T) {
	p := newTestPage(t, valHTML, 600, 300)
	p.AddEventListener(byID(t, p, "a"), EventInvalid, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	p.AddEventListener(byID(t, p, "em"), EventInvalid, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	for _, id := range []string{"url", "n", "lo", "hi", "pat", "ml", "sl", "cb"} {
		p.AddEventListener(byID(t, p, id), EventInvalid, func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	}
	p.ReportValidity(byID(t, p, "f"))
	if _, ok := p.ValidationBubble(); ok || p.Focused() != NoNode {
		t.Fatal("canceled invalid events still focused or showed a bubble")
	}
}

func TestFormResetKeepsCustomValidity(t *testing.T) {
	p := newTestPage(t, valHTML, 600, 300)
	id := byID(t, p, "ok")
	p.SetCustomValidity(id, "x")
	p.resetForm(byID(t, p, "f"))
	if p.ValidationMessage(id) != "x" {
		t.Fatal("custom validity lost in reset")
	}
}

func TestSubmitInvalidShowsBubble(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><form><input id=r required><button id=b>go</button></form>`, 300, 100)
	p.Activate(byID(t, p, "b"))
	if b, ok := p.ValidationBubble(); !ok || b.Node != byID(t, p, "r") {
		t.Fatal("submit did not show the bubble")
	}
}

func TestMessagesMatchChromeWording(t *testing.T) {
	if m := emailMessage("@x.com"); m != "Please enter a part followed by '@'. '@x.com' is incomplete." {
		t.Error(m)
	}
	if m := emailMessage("a@"); m != "Please enter a part following '@'. 'a@' is incomplete." {
		t.Error(m)
	}
}

func TestValidityNamesSorted(t *testing.T) {
	f := ValidityValueMissing | ValidityCustomError | ValidityBadInput
	if got := f.String(); got != "badInput,customError,valueMissing" {
		t.Fatal(got)
	}
}
