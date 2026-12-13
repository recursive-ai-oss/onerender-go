package onerender

import (
	"fmt"
	"math"
	"testing"
)

// In the iOS theme controls are sized from their font, as Safari does at
// every font size: a text field is the line plus a quarter of the font size
// above and below (rounded down) and a 1px border, a drop-down 20/11 of the
// font size rounded down, a date input two pixels more, a button 20/11
// unrounded, progress and meter bars 10 em and 5 em wide and 1 em high, a file
// input 23.5 em wide.
func TestFormThemeIOSSizesFollowFont(t *testing.T) {
	for _, fs := range []float64{9, 11, 13, 14, 16, 17, 20, 24, 32} {
		f := loadTestFonts(t)
		p := NewPage(Options{Width: 800, Height: 400, FormTheme: FormThemeIOS, Fonts: f})
		body := fmt.Sprintf(`<html><body style="margin:0"><div><input id=t style="%[1]s"><select id=s style="%[1]s"><option>a</select><button id=b style="%[1]s">b</button><input id=d type=date style="%[1]s"><progress id=p style="%[1]s"></progress><meter id=m style="%[1]s"></meter><input id=f type=file style="%[1]s"><select id=l multiple style="%[1]s"><option selected>a<option>b</select><select id=r size=3 style="%[1]s"><option>a</select>`, fmt.Sprintf("font-size:%vpx", fs))
		if err := p.LoadDocument(parseHTML(t, body)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		rect := func(id string) Rect {
			r, _ := p.BoundingClientRect(byID(t, p, id))
			return r
		}
		// The line of a text field: ascent, descent and line gap of the
		// stand-in font (0.905, 0.212, 0.033 em) each rounded up.
		line := math.Ceil(.905*fs) + math.Ceil(.212*fs) + math.Ceil(.033*fs)
		pill := 20 / 11.0 * fs
		for _, c := range []struct {
			id        string
			h, w      float64
			checkW    bool
			tolerance float64
		}{
			{"t", line + 2*math.Floor(fs/4) + 2, 0, false, 0.01},
			{"s", math.Floor(pill), 0, false, 0.01},
			{"l", math.Floor(pill), 0, false, 0.01},
			{"r", math.Floor(pill), 0, false, 0.01},
			{"b", pill, 0, false, 0.01},
			{"d", math.Floor(pill) + 2, 0, false, 0.01},
			{"p", fs, 10 * fs, true, 0.01},
			{"m", fs, 5 * fs, true, 0.01},
			{"f", 0, 23.5 * fs, true, 0.01},
		} {
			r := rect(c.id)
			if c.h != 0 && math.Abs(r.H-c.h) > c.tolerance {
				t.Errorf("font %vpx: #%s is %.3f high, want %.3f", fs, c.id, r.H, c.h)
			}
			if c.checkW && math.Abs(r.W-c.w) > c.tolerance {
				t.Errorf("font %vpx: #%s is %.3f wide, want %.3f", fs, c.id, r.W, c.w)
			}
		}
	}
}

// A select with multiple or a size above one is the drop-down pill in the iOS
// theme, with the selected label and three dots, not a list of rows; the
// desktop keeps its list.
func TestFormThemeIOSListBoxIsPill(t *testing.T) {
	p, l := themePage(t, FormThemeIOS, false, `<select id=m multiple size=4><option>one<option selected>two<option>three</select><select id=z size=3><option>x</select>`)
	for _, id := range []string{"m", "z"} {
		if r, _ := p.BoundingClientRect(byID(t, p, id)); r.H > 22 {
			t.Errorf("#%s is %.1f high, want a pill", id, r.H)
		}
	}
	if got := p.control(byID(t, p, "m")).shown; got != "two" {
		t.Errorf("multiple select shows %q, want the selected label", got)
	}
	dots := 0
	for _, i := range itemsOf(p, l, "m", ItemFillRoundedRect) {
		if it := l.Item(i); it.Rect.W == 2 && it.Rect.H == 2 {
			dots++
		}
	}
	if dots != 3 {
		t.Errorf("multiple select has %d dots, want 3", dots)
	}
	p, _ = themePage(t, FormThemeDesktop, false, `<select id=m multiple size=4><option>one<option>two</select>`)
	if r, _ := p.BoundingClientRect(byID(t, p, "m")); r.H < 40 {
		t.Errorf("desktop list box is %.1f high, want its rows", r.H)
	}
}
