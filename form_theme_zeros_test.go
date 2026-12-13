package onerender

import (
	"fmt"
	"math"
	"testing"
)

// In the iOS theme a text field is as wide as its size in zeros of its font
// plus 2px, and a textarea as wide as its columns in zeros rounded up, with
// no room for a scroll bar (observed in Safari on iOS, whose bars overlay the
// text). The desktop keeps the average-width rule and the bar's 15px.
func TestFormThemeIOSFieldsAreSizedFromZeros(t *testing.T) {
	for _, fs := range []float64{11, 16, 24, 48} {
		body := fmt.Sprintf(`<html><body style="margin:0"><input id=t size=20 style="font-size:%[1]vpx"><input id=u size=7 style="font-size:%[1]vpx"><textarea id=a cols=20 style="font-size:%[1]vpx;overflow:auto"></textarea><textarea id=b cols=33 style="font-size:%[1]vpx"></textarea>`, fs)
		ios := NewPage(Options{Width: 900, Height: 400, FormTheme: FormThemeIOS, Fonts: loadTestFonts(t)})
		if err := ios.LoadDocument(parseHTML(t, body)); err != nil {
			t.Fatal(err)
		}
		ios.Layout()
		zero := func(id string) float64 {
			st := ios.tree.nodes[byID(t, ios, id)].style
			return ios.measureString(st, "0")
		}
		auto := func(id string) float64 { return ios.control(byID(t, ios, id)).autoW }
		if got, want := auto("t"), 20*zero("t")+2; math.Abs(got-want) > 1e-9 {
			t.Errorf("%vpx: size=20 field content is %v wide, want %v", fs, got, want)
		}
		if got, want := auto("u"), 7*zero("u")+2; math.Abs(got-want) > 1e-9 {
			t.Errorf("%vpx: size=7 field content is %v wide, want %v", fs, got, want)
		}
		for id, cols := range map[string]float64{"a": 20, "b": 33} {
			if got, want := auto(id), math.Ceil(cols*zero(id)); got != want {
				t.Errorf("%vpx: textarea cols=%v is %v wide, want %v (no bar room)", fs, cols, got, want)
			}
		}
	}
	// the desktop rule is unchanged
	d := NewPage(Options{Width: 900, Height: 400, Fonts: loadTestFonts(t)})
	if err := d.LoadDocument(parseHTML(t, `<html><body style="margin:0;font:16px/1 Liberation Sans"><textarea id=a cols=20 style="overflow:auto"></textarea><textarea id=b cols=20 style="overflow:hidden"></textarea>`)); err != nil {
		t.Fatal(err)
	}
	d.Layout()
	if a, b := d.control(byID(t, d, "a")).autoW, d.control(byID(t, d, "b")).autoW; a != b+15 {
		t.Errorf("desktop textarea widths %v and %v: the scrolling one should hold 15px more", a, b)
	}
}
