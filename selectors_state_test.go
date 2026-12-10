package onerender

import "testing"

func resolvedColor(t *testing.T, p *Page, id NodeID) string {
	t.Helper()
	v, ok := p.ResolvedValue(id, "", "color")
	if !ok {
		t.Fatal("no color")
	}
	return v
}

const resolvedRed = "rgb(255, 0, 0)"

// The state the page feeds the cascade: :modal, :popover-open, :open and
// :target.
func TestPageFeedsStatePseudoClasses(t *testing.T) {
	p := newTestPage(t, `<style>:modal{color:red}:popover-open{color:red}select:open{color:red}:target{color:red}
:target-within{background:#eee}</style><dialog id=d open></dialog><div id=po popover></div><select id=s><option>a<option>b</select><p id=tg>x</p><div id=w><span id=in>y</span></div>`, 300, 200)
	d, po, s, tg := byID(t, p, "d"), byID(t, p, "po"), byID(t, p, "s"), byID(t, p, "tg")
	for _, id := range []NodeID{d, po, s, tg} {
		if resolvedColor(t, p, id) == resolvedRed {
			t.Fatalf("%s matches before any state", p.Tag(id))
		}
	}
	_ = p.ShowModal(d)
	_ = p.ShowPopover(po)
	if resolvedColor(t, p, d) != resolvedRed || resolvedColor(t, p, po) != resolvedRed {
		t.Fatal(":modal or :popover-open not matched")
	}
	r := rectOf(t, p, "s")
	p.CloseModal(d)
	layerClick(p, r.X+5, r.Y+5)
	if resolvedColor(t, p, s) != resolvedRed {
		t.Fatal("select:open not matched while its drop-down shows")
	}
	layerKey(p, "Escape")
	if resolvedColor(t, p, s) == resolvedRed {
		t.Fatal("select:open still matched after the drop-down closed")
	}
	if !p.NavigateToFragment("tg") || resolvedColor(t, p, tg) != resolvedRed {
		t.Fatal(":target not matched after navigating to its fragment")
	}
	if p.NavigateToFragment("nothing") || resolvedColor(t, p, tg) == resolvedRed {
		t.Fatal("a fragment that names nothing keeps a target")
	}
}

// :user-invalid and :user-valid apply once the user is done with a control:
// after it changed and lost focus, or after a submit attempt.
func TestUserValidityAfterInteraction(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}input,button{display:block;width:100px;height:20px;margin:0}
:user-invalid{color:red}:user-valid{color:blue}</style><form><input id=a required><input id=b required><button id=go>go</button></form>`, 300, 200)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	p.Focus(a, FocusOptions{})
	for _, k := range []string{"x", "Backspace"} {
		p.KeyDown(KeyInput{Key: k})
		p.KeyUp(KeyInput{Key: k})
	}
	if resolvedColor(t, p, a) == resolvedRed {
		t.Fatal(":user-invalid matched while the user is still in the field")
	}
	p.Focus(b, FocusOptions{})
	if resolvedColor(t, p, a) != resolvedRed {
		t.Fatal(":user-invalid not matched after the field lost focus")
	}
	if resolvedColor(t, p, b) == resolvedRed {
		t.Fatal("an untouched field matches :user-invalid")
	}
	p.Activate(byID(t, p, "go"))
	if resolvedColor(t, p, b) != resolvedRed {
		t.Fatal("a failed submit did not mark the other field")
	}
}

// A programmatic focus shows the ring when the last input was the keyboard,
// not after a pointer press.
func TestFocusVisibleAfterProgrammaticFocus(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}button{display:block;width:60px;height:20px;margin:0}</style><button id=a>a</button><button id=b>b</button><button id=c>c</button>`, 300, 200)
	a, b, c := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c")
	p.KeyDown(KeyInput{Key: "Shift"})
	p.Focus(a, FocusOptions{})
	if !p.FocusVisible(a) {
		t.Fatal("focus() after a key press is not focus-visible")
	}
	layerClick(p, 10, 30)
	if p.Focused() != b || p.FocusVisible(b) {
		t.Fatalf("a pointer press focused %v visible %v", p.Focused(), p.FocusVisible(b))
	}
	p.Focus(c, FocusOptions{})
	if p.FocusVisible(c) {
		t.Fatal("focus() after a pointer press is focus-visible")
	}
}
