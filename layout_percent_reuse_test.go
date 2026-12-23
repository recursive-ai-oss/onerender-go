package onerender

import "testing"

// A grid with a percentage height inside a flex item that has an aspect ratio
// is measured several ways before it is placed. A layout made again from a
// cached one must put the children where a fresh layout puts them.
func TestPercentHeightGridReusedLayout(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body><div style="display:grid"><div style="display:flex;height:100%;aspect-ratio:2/1"><div>`+
		`<div style="display:grid;grid-template-rows:auto 1fr;height:100%"><div>x</div><div>x</div><div id=last>x</div></div></div></div></div>`, 500, 400)
	// The box is 242 high: an auto row, the 1fr row and an implicit row.
	if r := rectOf(t, p, "last"); r.Y != 232 {
		t.Errorf("last grid item is at y %g, want 232", r.Y)
	}
}

// The fragments inside a cached box are shared by the layouts kept of the
// boxes around it, each of which places them for its own width.
func TestReusedLayoutPlacesItsFragments(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>x</style><body><div style="display:grid"><div style="writing-mode:vertical-rl"><div style="display:flex;flex-wrap:wrap">`+
		`<button id=b style="display:flex;flex-wrap:wrap">x</button><div style="font-size:23px">x</div></div></div></div>x`, 500, 400)
	id := byID(t, p, "b")
	for stack := []*Fragment{p.root}; len(stack) > 0; {
		f := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], f.Children...)
		if f.Kind == FragBox && f.Node == id {
			if x := f.Children[0].X; x != 5.5 {
				t.Errorf("the button's label is at x %g, want 5.5", x)
			}
			return
		}
	}
	t.Fatal("no fragment for the button")
}

// A scroll bar that appears during layout widens the boxes around its box, so
// their layouts made before it must not be used again.
func TestScrollBarAfterKeptLayout(t *testing.T) {
	p := NewPage(Options{Width: 500, Height: 400, Scrollbars: ScrollbarsClassic, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><body><div style="display:flex">x<div id=grid style="display:grid"><div>`+
		`<div style="overflow:auto;height:50%">x</div></div></div></div>`)); err != nil {
		t.Fatal(err)
	}
	if r := rectOf(t, p, "grid"); r.W != 23 {
		t.Errorf("grid is %g wide, want 23: its letter and the scroll bar", r.W)
	}
}
