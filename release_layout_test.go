package onerender

import "testing"

// A fragment obtained before ReleaseLayout stays readable, with the values it
// had, through the release and through the layout that follows: the page lets
// go of its pool rather than recycling it.
func TestFragmentReadableAfterReleaseLayout(t *testing.T) {
	p := newTestPage(t, `<div id="a" style="width:120px;height:40px"><p id="b">text</p></div>`, 400, 300)
	root := p.Root()
	a := p.boxFragment(byID(t, p, "a"))
	if a == nil {
		t.Fatal("no fragment for #a")
	}
	w, h, kind := a.W, a.H, a.Kind
	rw := root.W

	p.ReleaseLayout()
	if a.W != w || a.H != h || a.Kind != kind || root.W != rw {
		t.Errorf("fragment changed by ReleaseLayout: %v %v %v", a.W, a.H, a.Kind)
	}
	p.Layout()
	if a.W != w || a.H != h || a.Kind != kind {
		t.Errorf("fragment changed by the layout after ReleaseLayout: %v %v %v", a.W, a.H, a.Kind)
	}
	// The new layout is a full one: it gives the same geometry.
	if b := p.boxFragment(byID(t, p, "a")); b == nil || b.W != w || b.H != h {
		t.Errorf("layout after ReleaseLayout differs: %+v", b)
	}
}
