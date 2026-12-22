package onerender

import "testing"

func labelClick(p *Page, id NodeID) {
	r, _ := p.BoundingClientRect(id)
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 2, Y: r.Y + 2})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 2, Y: r.Y + 2})
}

// Only interactive content between the target and a label keeps the label
// from acting: a fieldset around it, or a meter in it, does not.
func TestLabelInFieldsetActivates(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans">
<fieldset><label id=l for=n>Code</label><input id=n></fieldset>
<fieldset><legend><label id=lc><input id=c type=checkbox> <span id=s>Agree</span></label></legend>
<div><label id=lr for=r><b id=b>One</b></label><input id=r type=radio></div>
<label for=c><meter id=m value=.5></meter></label>
<details open><summary>x</summary><label for=n2><span id=in>in details</span></label></details><input id=n2>
<label for=n2><button id=bt type=button>own</button> <a id=a href=#x>link</a></label></fieldset>
<fieldset disabled><label id=ld for=c><span id=ds>off</span></label><div id=dv>text</div></fieldset>`, 500, 400)
	id := func(s string) NodeID { return byID(t, p, s) }
	for _, c := range []struct{ click, focus string }{{"l", "n"}, {"b", "r"}, {"in", "n2"}} {
		p.Blur()
		labelClick(p, id(c.click))
		if p.Focused() != id(c.focus) {
			t.Errorf("click #%s: focus on %d, want #%s", c.click, p.Focused(), c.focus)
		}
	}
	if st, _ := p.State(id("r")); !st.Checked {
		t.Error("the radio button was not checked through its label")
	}
	want := false
	for _, s := range []string{"s", "m", "ds"} {
		labelClick(p, id(s))
		want = !want
		if st, _ := p.State(id("c")); st.Checked != want {
			t.Errorf("click #%s: checkbox %v, want %v", s, st.Checked, want)
		}
	}
	for _, s := range []string{"bt", "a"} {
		p.Blur()
		labelClick(p, id(s))
		if p.Focused() == id("n2") {
			t.Errorf("click #%s was forwarded by the label around it", s)
		}
	}
	// what a disabled fieldset holds beside its controls still gets clicks
	n := 0
	p.AddEventListener(id("dv"), "click", func(*Event) { n++ }, ListenerOptions{})
	labelClick(p, id("dv"))
	p.Activate(id("dv"))
	if n != 2 {
		t.Errorf("a div in a disabled fieldset got %d clicks, want 2", n)
	}
}
