package onerender

import "testing"

// A float written in an annotation floats in the base it annotates, so the
// annotation itself keeps only its text (CSS Ruby 1 section 2.2, formatting
// contexts of ruby boxes).
func TestRubyAnnotationFloatGoesToBase(t *testing.T) {
	p := newTestPage(t, rubyTestCSS+`<div><ruby><rb id=b>HELLO WORLD</rb><rt id=r>hello<div id=f style="float:right;width:10px;height:10px;margin:2px"></div> world</rt></ruby></div>`, 600, 300)
	b, r, f := rectOf(t, p, "b"), rectOf(t, p, "r"), rectOf(t, p, "f")
	if f.Y < b.Y || f.Y+f.H > b.Y+b.H || f.X+f.W+2 != b.X+b.W {
		t.Errorf("float at %v, want inside the base %v at its right edge", f, b)
	}
	if r.H > 12 {
		t.Errorf("annotation %v made room for the float", r)
	}
}
