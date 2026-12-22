package onerender

import (
	"math"
	"testing"
)

// Sizes of image buttons, as Chrome 156 lays them out. Widths that depend on
// the label's glyphs are compared with the label of a plain span.
func TestImageInputSize(t *testing.T) {
	h := &imageHost{png: testPicture(t, 40, 20), late: map[string]bool{"hold.png": true}}
	p, _ := h.page(t, `<style>body{margin:0}div{line-height:normal}span{font:13.333px sans-serif}</style>`+
		`<span id=send>Send it</span><span id=submit>Submit</span><span id=val>Val</span>`+
		`<div><input id=plain type=image src=ok.png></div>`+
		`<div><input id=w type=image width=80 src=ok.png></div>`+
		`<div><input id=h type=image height=80 src=ok.png></div>`+
		`<div><input id=wh type=image width=10 height=11 src=ok.png></div>`+
		`<div><input id=cssw type=image style="width:100px" src=ok.png></div>`+
		`<div><input id=border type=image style="border:3px solid;padding:2px" src=ok.png></div>`+
		`<div><input id=alt type=image src=no.png alt="Send it"></div>`+
		`<div><input id=altw type=image src=no.png width=100 alt="Send it"></div>`+
		`<div><input id=altwh type=image src=no.png width=100 height=50 alt="Send it"></div>`+
		`<div><input id=noalt type=image src=no.png></div>`+
		`<div><input id=value type=image src=no.png value=Val></div>`+
		`<div><input id=empty type=image src=no.png alt=""></div>`+
		`<div><input id=nosrc type=image></div>`+
		`<div><input id=nosrcwh type=image width=30 height=12></div>`+
		`<div><input id=pend type=image src=hold.png alt="Send it"></div>`)
	size := func(id string) (float64, float64) {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		return r.W, r.H
	}
	p.Frame()
	send, line := size("send")
	submit, _ := size("submit")
	val, _ := size("val")
	for _, c := range []struct {
		id   string
		w, h float64
	}{
		{"plain", 40, 20}, {"w", 80, 40}, {"h", 160, 80}, {"wh", 10, 11}, {"cssw", 100, 50}, {"border", 50, 30},
		{"alt", 16 + send, 16}, {"altw", 100, 16}, {"altwh", 100, 50},
		{"noalt", 16 + submit, 16}, {"value", 16 + val, 16}, {"empty", 0, 0},
		{"nosrc", 16 + submit, 16}, {"nosrcwh", 30, 12}, {"pend", 0, 0},
	} {
		if w, h := size(c.id); math.Abs(w-c.w) > 0.1 || h != c.h {
			t.Errorf("%s: %gx%g, want %gx%g (line %g)", c.id, w, h, c.w, c.h, line)
		}
	}

	// The picture arrives, goes, and the type changes.
	h.release(p, "hold.png")
	if w, h := size("pend"); w != 40 || h != 20 {
		t.Errorf("arrived: %gx%g", w, h)
	}
	alt := byID(t, p, "alt")
	p.Tree().SetAttr(alt, "src", "ok2.png")
	if w, h := size("alt"); w != 40 || h != 20 {
		t.Errorf("mended: %gx%g", w, h)
	}
	p.Tree().SetAttr(alt, "src", "no.png")
	if w, _ := size("alt"); math.Abs(w-16-send) > 0.1 {
		t.Errorf("broken again: width %g", w)
	}
	// The label goes when the button stops being an image button.
	p.Tree().SetAttr(alt, "type", "checkbox")
	size("alt")
	if p.Tree().FirstChild(alt) != NoNode {
		t.Error("the label stayed on a checkbox")
	}
}
