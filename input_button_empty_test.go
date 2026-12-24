package onerender

import "testing"

// An input button with an empty label is as tall as one with text and sits on
// the same line; only a missing value gets the default label (HTML Standard
// section 4.10.5.1, the Submit Button and Button states; sizes as in
// browsers).
func TestEmptyInputButton(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0;font:16px/20px 'Liberation Sans'">`+
		`<div><input id="a" type="button"><input id="b" type="submit" value=""><input id="c" type="button" value="x"></div>`+
		`<div><input id="d" type="reset" value="" style="height:50px"><input id="e" type="button" value="x" style="height:50px"></div>`, 600, 400)
	ref := rectOf(t, p, "c")
	for _, id := range []string{"a", "b"} {
		if r := rectOf(t, p, id); r.W != 16 || r.H != ref.H || r.Y != ref.Y {
			t.Errorf("%s: got %v, want 16 wide, %g tall at y %g", id, r, ref.H, ref.Y)
		}
	}
	if d, e := rectOf(t, p, "d"), rectOf(t, p, "e"); d.Y != e.Y {
		t.Errorf("with a height: got y %g, want %g", d.Y, e.Y)
	}
}
