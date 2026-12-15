package onerender

import (
	"math"
	"testing"
)

// A date, time, month, week or datetime-local pill is as wide as the widest
// text of its kind whatever the value, and shows the value as Safari writes
// it. Safari's widths at 11px are 86, 61, 102, 94 and 151, and the pills of
// the system font have exactly those widths.
func TestFormThemeIOSDatePills(t *testing.T) {
	p, _ := themePage(t, FormThemeIOS, false, `<input id=d type=date value=2026-12-12><input id=d0 type=date><input id=d1 type=date value=2026-05-01>
<input id=t type=time value=13:45><input id=t0 type=time value=00:00><input id=m type=month value=2026-12><input id=m1 type=month value=2026-05>
<input id=w type=week value=2026-W50><input id=w1 type=week value=2026-W02><input id=dl type=datetime-local value=2026-12-12T13:45><input id=dl1 type=datetime-local>`)
	width := func(id string) float64 {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		return r.W
	}
	for _, c := range []struct {
		ids  []string
		want float64
	}{{[]string{"d", "d0", "d1"}, 86}, {[]string{"t", "t0"}, 61}, {[]string{"m", "m1"}, 102}, {[]string{"w", "w1"}, 94}, {[]string{"dl", "dl1"}, 151}} {
		for _, id := range c.ids {
			if w := width(id); math.Abs(w-c.want) > 0.01 || math.Abs(w-width(c.ids[0])) > 0.01 {
				t.Errorf("#%s is %.2f wide, want %v (and the same for every value)", id, w, c.want)
			}
		}
	}
	for id, want := range map[string]string{"d": "Dec 12, 2026", "d1": "May 1, 2026", "t": "1:45\u202fPM", "m": "December 2026", "w": "Week 50, 2026", "dl": "Dec 12, 2026 at 1:45\u202fPM"} {
		if got := p.control(byID(t, p, id)).dt.text(); got != want {
			t.Errorf("#%s shows %q, want %q", id, got, want)
		}
	}
	// The desktop look is untouched.
	p, _ = themePage(t, FormThemeDesktop, false, `<input id=d type=date value=2026-12-12>`)
	if got := p.control(byID(t, p, "d")).dt.text(); got != "12/12/2026" {
		t.Errorf("desktop date shows %q", got)
	}
}

// A password field shows black circles 7 px apart.
func TestFormThemeIOSPassword(t *testing.T) {
	p, _ := themePage(t, FormThemeIOS, false, `<input id=pw type=password value=abc>`)
	n := byID(t, p, "pw")
	if got := p.control(n).displayText(); got != "\u25cf\u25cf\u25cf" {
		t.Errorf("shows %q, want three circles", got)
	}
	if adv := p.measureString(p.tree.nodes[n].style, "\u25cf"); math.Abs(adv-7) > 1.01 {
		t.Errorf("circles are %.2f apart, want 7", adv)
	}
	p, _ = themePage(t, FormThemeDesktop, false, `<input id=pw type=password value=abc>`)
	if got := p.control(byID(t, p, "pw")).displayText(); got != "\u2022\u2022\u2022" {
		t.Errorf("desktop shows %q", got)
	}
}

// A colour input is a 28 px rainbow ring round a disc of the canvas and an 18 px
// disc of the chosen colour.
func TestFormThemeIOSColorInput(t *testing.T) {
	p, l := themePage(t, FormThemeIOS, false, `<input id=c type=color value="#336699">`)
	if r, _ := p.BoundingClientRect(byID(t, p, "c")); r.W != 28 || r.H != 28 {
		t.Errorf("size %vx%v, want 28x28", r.W, r.H)
	}
	var ring, canvas, disc bool
	for _, i := range itemsOf(p, l, "c", ItemFillRoundedRect) {
		it := l.Item(i)
		switch {
		case it.Paint.Kind == PaintConic && it.Rect.W == 28:
			ring = true
		case it.Paint.Kind == PaintSolid && it.Rect.W == 22 && it.Paint.Color.R == 1:
			canvas = true
		case it.Paint.Kind == PaintSolid && it.Rect.W == 18 && int(it.Paint.Color.B*255+.5) == 0x99:
			disc = true
		}
	}
	if !ring || !canvas || !disc {
		t.Errorf("ring %v, canvas disc %v, colour disc %v", ring, canvas, disc)
	}
}

// Focus shows a 3 px ring in the system blue at half strength, except on a
// slider and a colour input.
func TestFormThemeIOSFocusRing(t *testing.T) {
	p, _ := themePage(t, FormThemeIOS, false, `<input id=t><button id=b>x</button><input id=r type=range><input id=c type=color><input id=k type=checkbox>`)
	for _, c := range []struct {
		id   string
		ring bool
	}{{"t", true}, {"b", true}, {"k", true}, {"r", false}, {"c", false}} {
		n := byID(t, p, c.id)
		p.Focus(n, FocusOptions{FromKeyboard: true})
		p.Layout()
		o := p.tree.nodes[n].style.Paint.Outline
		got := o.Style != BorderNone && o.Width > 0
		if got != c.ring {
			t.Errorf("#%s has a ring: %v, want %v (%+v)", c.id, got, c.ring, o)
			continue
		}
		if c.ring && (o.Width != 3 || o.Auto || o.Offset != 0 || o.Color.B != 1 || o.Color.A < 0.49 || o.Color.A > 0.51) {
			t.Errorf("#%s ring %+v, want 3px solid blue at half strength", c.id, o)
		}
	}
}

// The dark scheme is painted on black, not Chrome's #121212, unless the host
// names its own canvas.
func TestFormThemeIOSDarkCanvas(t *testing.T) {
	canvas := func(theme FormTheme, sys map[string]string) (r, g, b int) {
		p := NewPage(Options{Width: 200, Height: 100, FormTheme: theme, DarkScheme: true, Fonts: loadTestFonts(t), Media: &MediaFeatures{DarkScheme: true, SystemColors: sys}})
		if err := p.LoadDocument(parseHTML(t, `<html style="color-scheme:dark"><body>x`)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.W >= 200 && it.Rect.H >= 100 {
				c := it.Paint.Color
				return int(c.R*255 + .5), int(c.G*255 + .5), int(c.B*255 + .5)
			}
		}
		t.Fatal("no canvas fill")
		return
	}
	if r, g, b := canvas(FormThemeIOS, nil); r|g|b != 0 {
		t.Errorf("iOS dark canvas is %d,%d,%d, want black", r, g, b)
	}
	if r, g, b := canvas(FormThemeIOS, map[string]string{"Canvas": "#102030"}); r != 0x10 || g != 0x20 || b != 0x30 {
		t.Errorf("host canvas not used: %d,%d,%d", r, g, b)
	}
	if r, g, b := canvas(FormThemeDesktop, nil); r != 18 || g != 18 || b != 18 {
		t.Errorf("desktop dark canvas is %d,%d,%d, want 18,18,18", r, g, b)
	}
}

// An indeterminate progress bar is a quarter of the track, a quarter of the way
// in; a meter in its worst region is #ff383c.
func TestFormThemeIOSBars(t *testing.T) {
	p, l := themePage(t, FormThemeIOS, false, `<progress id=p></progress><meter id=m min=0 max=100 low=30 high=70 optimum=100 value=10></meter>`)
	r, _ := p.BoundingClientRect(byID(t, p, "p"))
	found := false
	for _, i := range itemsOf(p, l, "p", ItemFillRoundedRect) {
		it := l.Item(i)
		if it.Rect.H == 8 && it.Rect.W < r.W-2 {
			found = true
			if track := r.W - 2; math.Abs(it.Rect.W-track/4) > .01 || math.Abs(it.Rect.X-(r.X+1+track/4)) > .01 {
				t.Errorf("indeterminate bar %+v, want a quarter wide starting a quarter in", it.Rect)
			}
		}
	}
	if !found {
		t.Error("no indeterminate bar")
	}
	if !hasFill(p, l, "m", 255, 56, 60) {
		t.Error("meter is not #ff383c")
	}
}
