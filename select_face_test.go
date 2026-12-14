package onerender

import "testing"

// A drop-down select without its native face has the button face colour, like
// a button, unless the page sets a background.
func TestSelectWithoutNativeFaceHasButtonFaceBackground(t *testing.T) {
	p := newTestPage(t, `<style>select,button{appearance:none}#c{background:#123456}</style>
<button id=b></button><select id=s></select><select id=m multiple></select><select id=c></select>`, 400, 200)
	bg := func(id string) Color { return p.Tree().Style(byID(t, p, id)).BackgroundColor }
	if bg("s") != bg("b") {
		t.Errorf("select background %v, button %v; want equal", bg("s"), bg("b"))
	}
	if bg("c") == bg("b") {
		t.Errorf("author background lost: %v", bg("c"))
	}
}
