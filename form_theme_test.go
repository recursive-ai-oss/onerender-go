package onerender

import "testing"

func themePage(t *testing.T, theme FormTheme, dark bool, body string) (*Page, *DisplayList) {
	t.Helper()
	p := NewPage(Options{Width: 400, Height: 300, FormTheme: theme, DarkScheme: dark, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<html style="color-scheme:light dark"><body style="margin:0">`+body)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	return p, l
}

func hasFill(p *Page, l *DisplayList, id string, r, g, b int) bool {
	for _, i := range itemsOf(p, l, id, ItemFillRoundedRect) {
		c := l.Item(i).Paint.Color
		if int(c.R*255+.5) == r && int(c.G*255+.5) == g && int(c.B*255+.5) == b {
			return true
		}
	}
	return false
}

// Check boxes and radio buttons are 16 px on a phone, 13 px on a desktop.
func TestFormThemeCheckSizes(t *testing.T) {
	for _, c := range []struct {
		theme FormTheme
		size  float64
	}{{FormThemeDesktop, 13}, {FormThemeAndroid, 16}, {FormThemeIOS, 16}} {
		p, _ := themePage(t, c.theme, false, `<input id=c type=checkbox><input id=r type=radio>`)
		for _, id := range []string{"c", "r"} {
			r, _ := p.BoundingClientRect(byID(t, p, id))
			if r.W != c.size || r.H != c.size {
				t.Errorf("theme %d #%s is %vx%v, want %v", c.theme, id, r.W, r.H, c.size)
			}
		}
	}
}

// A mixed check box on Android is an outlined box with a grey bar, not a
// filled one; on iOS it is blue with a white bar.
func TestFormThemeMixedCheckbox(t *testing.T) {
	for _, c := range []struct {
		theme    FormTheme
		filled   bool
		bar      [3]int
		solidBlu bool
	}{{FormThemeAndroid, false, [3]int{118, 118, 118}, false}, {FormThemeIOS, true, [3]int{255, 255, 255}, true}, {FormThemeDesktop, true, [3]int{255, 255, 255}, false}} {
		p, _ := themePage(t, c.theme, false, `<input id=c type=checkbox>`)
		p.SetIndeterminate(byID(t, p, "c"), true)
		p.Layout()
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if got := hasFill(p, l, "c", c.bar[0], c.bar[1], c.bar[2]); !got {
			t.Errorf("theme %d: no bar of %v", c.theme, c.bar)
		}
		if got := hasFill(p, l, "c", 0, 136, 255); got != c.solidBlu {
			t.Errorf("theme %d: blue fill = %v, want %v", c.theme, got, c.solidBlu)
		}
	}
}

// The iOS look: a text field 20 px high, a grey pill button, a blue submit
// button, no resize handle on a text area, blue accents that follow the colour
// scheme.
func TestFormThemeIOSLook(t *testing.T) {
	p, l := themePage(t, FormThemeIOS, false, `<input id=t><button id=b>go</button><input id=s type=submit value=ok><textarea id=a></textarea><input id=k type=checkbox checked><progress id=p value=.5></progress><meter id=m value=.5></meter>`)
	if r, _ := p.BoundingClientRect(byID(t, p, "t")); r.H != 20 {
		t.Errorf("text field height = %v, want 20", r.H)
	}
	if r, _ := p.BoundingClientRect(byID(t, p, "p")); r.W != 160 || r.H != 16 {
		t.Errorf("progress = %vx%v, want 160x16", r.W, r.H)
	}
	if !hasFill(p, l, "b", 0xe9, 0xe9, 0xea) {
		t.Error("button is not a grey pill")
	}
	if !hasFill(p, l, "s", 0, 0x88, 0xff) {
		t.Error("submit button is not blue")
	}
	if !hasFill(p, l, "k", 0, 0x88, 0xff) || !hasFill(p, l, "p", 0, 0x88, 0xff) {
		t.Error("check box or progress bar lacks the blue")
	}
	if !hasFill(p, l, "m", 52, 199, 89) {
		t.Error("meter is not green")
	}
	if p.drawsResizeHandle(p.boxFragment(byID(t, p, "a"))) {
		t.Error("text area has a resize handle")
	}
	p, l = themePage(t, FormThemeIOS, true, `<input id=s type=submit value=ok><input id=k type=checkbox checked>`)
	if !hasFill(p, l, "s", 0, 0x91, 0xff) || !hasFill(p, l, "k", 0, 0x91, 0xff) {
		t.Error("dark scheme does not take the dark blue")
	}
}

// Author styles win over the theme.
func TestFormThemeAuthorWins(t *testing.T) {
	p, _ := themePage(t, FormThemeIOS, false, `<style>#t{height:40px;border-radius:0}</style><input id=t>`)
	if r, _ := p.BoundingClientRect(byID(t, p, "t")); r.H != 40 {
		t.Errorf("height = %v, want the author's 40", r.H)
	}
}
