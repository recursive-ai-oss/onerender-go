package onerender

import "testing"

// In the dark colour scheme the native faces of controls take the browser's
// dark colours (CSS Color Adjust 1 section 2.1): a #3b3b3b field, a #6b6b6b
// button and a light accent.
func TestDarkSchemeNativeFaces(t *testing.T) {
	p := NewPage(Options{Width: 300, Height: 100, DarkScheme: true, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<html style="color-scheme:light dark"><body><input id=i><button id=b>b</button><input id=c type=checkbox checked>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	has := func(id string, r, g, b int) bool {
		for _, i := range itemsOf(p, l, id, ItemFillRoundedRect) {
			c := l.Item(i).Paint.Color
			if int(c.R*255+.5) == r && int(c.G*255+.5) == g && int(c.B*255+.5) == b {
				return true
			}
		}
		return false
	}
	if !has("i", 0x3b, 0x3b, 0x3b) {
		t.Error("text field face is not the dark field colour")
	}
	if !has("b", 0x6b, 0x6b, 0x6b) {
		t.Error("button face is not the dark button colour")
	}
	if !has("c", 153, 200, 255) {
		t.Error("checked box does not take the dark accent")
	}
}

// A drop-down's label sits four pixels in from the border box, after the
// border (observed in browsers).
func TestSelectLabelInset(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0;font:14px 'Liberation Sans'"><select id=s><option>one</option></select>`)
	s := byID(t, p, "s")
	box, _ := p.BoundingClientRect(s)
	x := -1.0
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemGlyphRun {
			x = it.Rect.X
			break
		}
	}
	if x < 0 {
		t.Fatal("no glyph run for the label")
	}
	if got := x - box.X; got < 4.99 || got > 5.01 {
		t.Errorf("label starts %v in from the border box, want 5 (1px border + 4px inset)", got)
	}
}
