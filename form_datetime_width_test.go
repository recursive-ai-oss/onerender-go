package onerender

import (
	"os"
	"testing"
)

// A datetime-local face set in Carlito is wider than the sum of its measured
// parts: widths observed in a browser at four font sizes.
func TestDateTimeLocalWidthCarlito(t *testing.T) {
	f := &Fonts{}
	b, err := os.ReadFile("defaultfonts/Carlito-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Add(b); err != nil {
		t.Fatal(err)
	}
	for size, want := range map[string]float64{"12px": 164, "16px": 212, "20px": 259} {
		p := NewPage(Options{Width: 800, Height: 400, Fonts: f})
		if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><input id=x type=datetime-local style="font:`+size+` Carlito">`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		if got := p.Rects(byID(t, p, "x"))[0].W; got < want-1 || got > want+1 {
			t.Errorf("%s: width %v, want %v", size, got, want)
		}
	}
}

// With the picker button of a date control focused (Tab past the last field),
// the button carries a two px ring and neither the control nor a field shows
// the focus: no ring around the control and no highlighted field.
func TestDatePickerButtonFocusRing(t *testing.T) {
	p := NewPage(Options{Width: 360, Height: 100, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:8px"><input id=x type=date value=2026-06-15 style="font:16px 'Liberation Sans'">`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	x := byID(t, p, "x")
	p.Focus(x, FocusOptions{})
	rings := func() (n, wide int) {
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.Items() {
			if it.Kind == ItemBorder && it.Node == x {
				n++
				if it.Rect.W > 100 {
					wide++
				}
			}
		}
		return
	}
	if _, wide := rings(); wide < 2 {
		t.Fatalf("a focused field: want the control's border and its ring, got %d wide borders", wide)
	}
	for i := 0; i < 3; i++ {
		p.KeyDown(KeyInput{Key: "Tab"})
		p.KeyUp(KeyInput{Key: "Tab"})
	}
	p.Layout()
	n, wide := rings()
	if wide != 1 {
		t.Errorf("picker button focused: want only the control's own border across it, got %d wide of %d borders", wide, n)
	}
}
