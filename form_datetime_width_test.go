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
