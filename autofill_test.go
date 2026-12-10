package onerender

import "testing"

// A control the host marks as filled in matches :autofill, until the user
// edits it.
func TestAutofilledMatchesUntilEdited(t *testing.T) {
	p := newTestPage(t, `<style>input:autofill{--a:1}input:-webkit-autofill{--w:1}</style><input id=a value=x><input id=b value=y><p id=c>z</p>`, 300, 200)
	a, b, c := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c")
	p.SetAutofilled(a, true)
	p.SetAutofilled(c, true) // not a control: ignored
	if !p.Autofilled(a) || p.Autofilled(c) {
		t.Fatalf("autofilled a=%v c=%v", p.Autofilled(a), p.Autofilled(c))
	}
	if prop(p, a, "--a") != "1" || prop(p, a, "--w") != "1" || prop(p, b, "--a") == "1" || bg(p, a) != "rgb(232, 240, 254)" {
		t.Fatal(":autofill matches the marked control only")
	}
	p.Focus(a, FocusOptions{})
	p.KeyDown(KeyInput{Key: "q"})
	p.KeyUp(KeyInput{Key: "q"})
	if p.Autofilled(a) || prop(p, a, "--a") == "1" || bg(p, a) == "rgb(232, 240, 254)" {
		t.Fatal("an edit did not clear the autofill mark")
	}
	p.SetAutofilled(b, true)
	p.SetAutofilled(b, false)
	if prop(p, b, "--a") == "1" {
		t.Fatal("SetAutofilled(false) kept the match")
	}
}

func prop(p *Page, id NodeID, name string) string {
	v, _ := p.ResolvedValue(id, "", name)
	return v
}

func bg(p *Page, id NodeID) string { return prop(p, id, "background-color") }
