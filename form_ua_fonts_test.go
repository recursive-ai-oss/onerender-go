package onerender

import (
	"os"
	"path/filepath"
	"testing"
)

// Browsers set unstyled controls in Arial, not in the interface font. On a
// host whose system-ui has other metrics than Arial, the controls keep the
// sizes and the caret position that Arial gives them.
func TestUnstyledControlsUseArialNotSystemUI(t *testing.T) {
	f := &Fonts{}
	add := func(dir, file, family string) {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.AddFace(b, FaceOptions{Family: family}); err != nil {
			t.Fatal(err)
		}
	}
	add(filepath.Join("testdata", "fonts"), "LiberationSans-Regular.ttf", "Arial")
	add(filepath.Join("testdata", "fonts"), "LiberationMono-Regular.ttf", "Liberation Mono")
	add("defaultfonts", "Carlito-Regular.ttf", "Carlito")
	f.SetGeneric("system-ui", "Carlito")

	p := NewPage(Options{Width: 400, Height: 100, Fonts: f})
	if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><style>body{margin:0;font:16px Arial}div{font:13.3333px system-ui;width:max-content}</style>`+
		`<input id=i value=ni><button id=b>Ag</button><select id=s><option>Ag</option></select><div id=d>Ag</div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	// The two families must differ, or the test says nothing.
	if h := rectOf(t, p, "d").H; h == 15 {
		t.Fatalf("a line of system-ui is %g high, the same as Arial", h)
	}
	for id, want := range map[string]float64{"i": 21, "b": 21, "s": 19} {
		if h := rectOf(t, p, id).H; h != want {
			t.Errorf("height of #%s = %g, want %g", id, h, want)
		}
	}
	in := byID(t, p, "i")
	if !p.Focus(in, FocusOptions{}) {
		t.Fatal("the input did not take focus")
	}
	p.Layout()
	box := rectOf(t, p, "i")
	if c, ok := p.CaretRect(); !ok || c.Y != box.Y+3 || c.H != 15 {
		t.Errorf("caret = %+v (%v), want 15 high and 3 below the input's top %g", c, ok, box.Y)
	}
}
