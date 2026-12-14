package onerender

import (
	"fmt"
	"math"
	"testing"
)

// phonePage lays out and paints body under a form theme at a device pixel
// ratio, in the light or the dark scheme, with a 13.3333 px body font unless
// the body says otherwise.
func phonePage(t *testing.T, theme FormTheme, dark bool, dpr float64, body string) (*Page, *DisplayList) {
	t.Helper()
	p := NewPage(Options{Width: 500, Height: 400, FormTheme: theme, DarkScheme: dark, DevicePixelRatio: dpr, Fonts: loadTestFonts(t)})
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

func colorIs(c Color, hex uint32) bool {
	return int(c.R*255+.5) == int(hex>>16&255) && int(c.G*255+.5) == int(hex>>8&255) && int(c.B*255+.5) == int(hex&255)
}

// itemsUnder lists the items of a kind painted for id or any node inside it,
// such as the text nodes whose glyph runs a control's face draws.
func itemsUnder(p *Page, l *DisplayList, id string, kind ItemKind) []int {
	root := byIDNoFail(p, id)
	var out []int
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind != kind {
			continue
		}
		for n := it.Node; n != NoNode && int(n) < len(p.tree.nodes); n = p.tree.nodes[n].parent {
			if n == root {
				out = append(out, i)
				break
			}
		}
	}
	return out
}

// borderColors lists the colours of the first side of each border item of id.
func borderColors(p *Page, l *DisplayList, id string) []Color {
	var out []Color
	for _, i := range itemsOf(p, l, id, ItemBorder) {
		out = append(out, l.BorderOf(i).Sides[0].Color)
	}
	return out
}

func anyColor(cs []Color, hex uint32) bool {
	for _, c := range cs {
		if colorIs(c, hex) {
			return true
		}
	}
	return false
}

func fillColors(p *Page, l *DisplayList, id string) []Color {
	var out []Color
	for _, i := range itemsUnder(p, l, id, ItemFillRoundedRect) {
		out = append(out, l.Item(i).Paint.Color)
	}
	return out
}

// phoneFirstRun returns the text colour and left edge of the first glyph run of id.
func phoneFirstRun(p *Page, l *DisplayList, id string) (Color, float64, bool) {
	runs := itemsUnder(p, l, id, ItemGlyphRun)
	if len(runs) == 0 {
		return Color{}, 0, false
	}
	return l.RunOf(runs[0]).Color, l.Item(runs[0]).Rect.X, true
}

// Chrome for Android sizes a date or time input by its font: content 10 em
// wide (15 em for datetime-local), one line and 2 px high, inside padding of
// 1 px 2 px and a 1 px border (a whole number of device pixels, so at a ratio
// of 2.625 it is 2 of them); the value is text 4 px in from the padding edge.
// At 13.333 px text and that ratio the box is 138.86 px wide (205.52 for
// datetime-local).
func TestFormThemeAndroidDateSize(t *testing.T) {
	p, l := phonePage(t, FormThemeAndroid, false, 1, `<div style="font-size:13.3333px"><input id=d type=date value=2026-12-12><br><input id=e type=datetime-local><br><input id=t type=time value=13:45></div>`)
	for id, want := range map[string]float64{"d": 10 * 13.3333, "t": 10 * 13.3333, "e": 15 * 13.3333} {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		if got := r.W - 6; math.Abs(got-want) > 0.02 {
			t.Errorf("#%s content is %.3f wide, want %.2f", id, got, want)
		}
	}
	hp, _ := phonePage(t, FormThemeAndroid, false, 2.625, `<div style="font-size:13.3333px"><input id=d type=date><br><input id=e type=datetime-local></div>`)
	for id, want := range map[string]float64{"d": 138.86, "e": 205.52} {
		r, _ := hp.BoundingClientRect(byID(t, hp, id))
		if math.Abs(r.W-want) > 0.02 {
			t.Errorf("at ratio 2.625 #%s is %.3f wide, want %.2f", id, r.W, want)
		}
	}
	n := byID(t, p, "d")
	line, _, _ := p.lineBox(p.tree.nodes[n].style)
	if r, _ := p.BoundingClientRect(n); math.Abs(r.H-(line+2+4)) > 0.001 {
		t.Errorf("height %.3f, want a line (%.3f) plus 2 px plus padding and border", r.H, line)
	}
	if _, x, ok := phoneFirstRun(p, l, "d"); !ok || math.Abs(x-5) > 0.01 {
		t.Errorf("value starts at %.3f, want 5 (1 px border + 4 px)", x)
	}
	if cols := borderColors(p, l, "d"); !anyColor(cols, 0x767676) {
		t.Errorf("border colours %v lack #767676", cols)
	}
	if got := fillColors(p, l, "d"); !anyColor(got, 0xffffff) {
		t.Error("the field face is not white")
	}
	// The desktop keeps its fields and button.
	p, _ = phonePage(t, FormThemeDesktop, false, 1, `<div style="font-size:13.3333px"><input id=d type=date value=2026-12-12></div>`)
	if r, _ := p.BoundingClientRect(byID(t, p, "d")); math.Abs(r.W-10*13.3333-6) < 5 {
		t.Errorf("desktop date input is %.2f wide", r.W)
	}
}

// The value of an Android date or time input is plain text.
func TestFormThemeAndroidDateText(t *testing.T) {
	p, _ := phonePage(t, FormThemeAndroid, false, 1, `<input id=d type=date value=2026-12-12><input id=t type=time value=13:45><input id=m type=month value=2026-12><input id=w type=week value=2026-W50><input id=e type=datetime-local value=2026-12-12T13:45><input id=z type=date>`)
	for id, want := range map[string]string{"d": "12/12/2026", "t": "1:45 PM", "m": "December 2026", "w": "Week 50, 2026", "e": "12/12/2026, 1:45 PM", "z": ""} {
		n := byID(t, p, id)
		c := p.control(n)
		if got := c.dt.text(); got != want {
			t.Errorf("#%s shows %q, want %q", id, got, want)
		}
		if len(c.parts) != 1 || p.tree.nodes[c.parts[0]].text != want {
			t.Errorf("#%s is not one text node of %q", id, want)
		}
	}
}

// A disabled field's text is #808080; the dark scheme takes the lighter edge.
func TestFormThemeAndroidDateColours(t *testing.T) {
	p, l := phonePage(t, FormThemeAndroid, false, 1, `<input id=d type=date value=2026-12-12 disabled>`)
	if c, _, ok := phoneFirstRun(p, l, "d"); !ok || !colorIs(c, 0x808080) {
		t.Errorf("disabled text is %v, want #808080", c)
	}
	p, l = phonePage(t, FormThemeAndroid, true, 1, `<input id=d type=date value=2026-12-12>`)
	if cols := borderColors(p, l, "d"); !anyColor(cols, 0x858585) {
		t.Errorf("dark border colours %v lack #858585", cols)
	}
}

// The chevron of an Android date field and drop-down is stroked two device
// pixels thick whatever the ratio; on a desktop it is two CSS px.
func TestFormThemeAndroidChevron(t *testing.T) {
	size := func(theme FormTheme, dpr float64, id string) (w, h float64) {
		p, l := phonePage(t, theme, false, dpr, `<input id=d type=date value=2026-12-12><select id=s><option>a</select>`)
		for _, i := range itemsOf(p, l, id, ItemFillPath) {
			r := l.Item(i).Rect
			return r.W, r.H
		}
		t.Fatalf("theme %d: no chevron on #%s", theme, id)
		return
	}
	// The bounding box of a polyline grows linearly with its stroke from the
	// 7.68 x 4.8 px box of its centre line.
	const w0, h0 = 7.68, 4.8
	dw, dh := size(FormThemeDesktop, 2.625, "s")
	for _, id := range []string{"s", "d"} {
		aw, ah := size(FormThemeAndroid, 2.625, id)
		if r := (aw - w0) / (dw - w0); math.Abs(r-1/2.625) > 0.01 {
			t.Errorf("#%s width grows by %.3f of the desktop's, want %.3f", id, r, 1/2.625)
		}
		if r := (ah - h0) / (dh - h0); math.Abs(r-1/2.625) > 0.01 {
			t.Errorf("#%s height grows by %.3f of the desktop's, want %.3f", id, r, 1/2.625)
		}
	}
}

// At a fractional ratio a border is used as whole device pixels rounded down,
// in every theme, and controls the theme leaves alone paint as on a desktop.
func TestFormThemeFractionalRatio(t *testing.T) {
	for _, theme := range []FormTheme{FormThemeDesktop, FormThemeAndroid, FormThemeIOS} {
		p, _ := phonePage(t, theme, false, 2.625, `<div id=a style="border:1px solid;width:100px"></div><div id=b style="border:2px solid;width:100px"></div><div id=c style="border:0.3px solid;width:100px"></div>`)
		for id, dev := range map[string]float64{"a": 2, "b": 5, "c": 1} {
			r, _ := p.BoundingClientRect(byID(t, p, id))
			if want := 100 + 2*dev/2.625; math.Abs(r.W-want) > 0.001 {
				t.Errorf("theme %d #%s is %.4f wide, want %.4f", theme, id, r.W, want)
			}
		}
	}
	const body = `<input id=a><br><button id=c>go</button><br><textarea id=d></textarea><br><input id=e type=range><br><progress id=f value=.5></progress><meter id=g value=.5></meter><input id=h type=color><input id=i type=file>`
	dp, dl := phonePage(t, FormThemeDesktop, false, 2.625, body)
	ap, al := phonePage(t, FormThemeAndroid, false, 2.625, body)
	if dl.Len() != al.Len() {
		t.Fatalf("android paints %d items, desktop %d", al.Len(), dl.Len())
	}
	for i := 0; i < dl.Len(); i++ {
		a, b := dl.Item(i), al.Item(i)
		if a.Kind != b.Kind || a.Rect != b.Rect || a.Paint.Color != b.Paint.Color || a.Radii != b.Radii {
			t.Fatalf("item %d differs: desktop %v %v, android %v %v", i, a.Kind, a.Rect, b.Kind, b.Rect)
		}
	}
	for _, id := range []string{"a", "c", "d", "e", "f", "g", "h", "i"} {
		r1, _ := dp.BoundingClientRect(byID(t, dp, id))
		r2, _ := ap.BoundingClientRect(byID(t, ap, id))
		if r1 != r2 {
			t.Errorf("#%s is %v on android, %v on a desktop", id, r2, r1)
		}
	}
}

// A tap on an Android date field goes to the host's picker; keys type nothing.
func TestFormThemeAndroidDatePicker(t *testing.T) {
	p, _ := phonePage(t, FormThemeAndroid, false, 1, `<input id=d type=date value=2026-12-12 min=2026-01-01 max=2027-12-31 step=1>`)
	n := byID(t, p, "d")
	var got []DateTimeRequest
	next := "2027-01-02"
	p.SetDateTimePicker(func(r DateTimeRequest) (string, bool) {
		got = append(got, r)
		return next, true
	})
	var events []string
	for _, ty := range []string{"input", "change"} {
		p.AddEventListener(n, ty, func(e *Event) { events = append(events, e.Type) }, ListenerOptions{})
	}
	r, _ := p.BoundingClientRect(n)
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 20, Y: r.Y + r.H/2})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 20, Y: r.Y + r.H/2})
	if len(got) != 1 || got[0].Input != n || got[0].Type != "date" || got[0].Value != "2026-12-12" || got[0].Min != "2026-01-01" || got[0].Max != "2027-12-31" || got[0].Step != "1" || got[0].Rect != r {
		t.Fatalf("request %+v", got)
	}
	if v := p.control(n).value; v != "2027-01-02" {
		t.Errorf("value %q, want the pick", v)
	}
	if fmt.Sprint(events) != "[input change]" {
		t.Errorf("events %v", events)
	}
	if p.in().open == n {
		t.Error("the page opened its own popup too")
	}
	if got := p.control(n).dt.text(); got != "01/02/2027" {
		t.Errorf("shows %q", got)
	}
	// Typing changes nothing; Enter asks the picker again.
	p.KeyDown(KeyInput{Key: "5"})
	p.KeyDown(KeyInput{Key: "ArrowUp"})
	if v := p.control(n).value; v != "2027-01-02" || len(got) != 1 {
		t.Errorf("keys changed the value to %q or asked the picker (%d)", v, len(got))
	}
	next = ""
	p.KeyDown(KeyInput{Key: "Enter"})
	if len(got) != 2 || p.control(n).value != "" {
		t.Errorf("Enter: %d requests, value %q", len(got), p.control(n).value)
	}
	// A host that declines leaves the page's own popup to open.
	p.SetDateTimePicker(func(DateTimeRequest) (string, bool) { return "", false })
	p.KeyDown(KeyInput{Key: " "})
	if p.in().open != n {
		t.Error("declined request did not open the page's popup")
	}
	// A later pick is sanitized: a value that is not a date clears the field.
	if !p.ChooseDateTime(n, "2026-02-03") || p.control(n).value != "2026-02-03" {
		t.Errorf("ChooseDateTime: value %q", p.control(n).value)
	}
	if !p.ChooseDateTime(n, "not a date") || p.control(n).value != "" {
		t.Errorf("ChooseDateTime of a non-date: value %q", p.control(n).value)
	}
}

// iOS text frames: 20 px high, a half-pixel border (one device pixel at ratio 3), 6 px corners, 5 px of padding
// before the text, fading disabled text and a grey placeholder.
func TestFormThemeIOSTextFrame(t *testing.T) {
	type c struct {
		dark         bool
		edge, canvas uint32
	}
	for _, c := range []c{{false, 0xe7e7e8, 0xffffff}, {true, 0x2a2a2c, 0x000000}} {
		p, l := phonePage(t, FormThemeIOS, c.dark, 3, `<input id=a value=x><input id=b type=email><textarea id=t rows=2></textarea><input id=n type=number><input id=u type=url><input id=h type=tel><input id=w type=password>`)
		for _, id := range []string{"a", "b", "n", "u", "h", "w"} {
			if r, _ := p.BoundingClientRect(byID(t, p, id)); r.H != 20 {
				t.Errorf("#%s is %v high, want 20", id, r.H)
			}
		}
		for _, id := range []string{"a", "b", "t", "n", "u", "h", "w"} {
			cols := borderColors(p, l, id)
			if !anyColor(cols, c.edge) {
				t.Errorf("dark=%v #%s border colours %v lack #%06x", c.dark, id, cols, c.edge)
			}
			if !anyColor(fillColors(p, l, id), c.canvas) {
				t.Errorf("dark=%v #%s face is not #%06x", c.dark, id, c.canvas)
			}
			for _, i := range itemsOf(p, l, id, ItemBorder) {
				it := l.Item(i)
				if w := l.BorderOf(i).Sides[0].Width; math.Abs(w-1.0/3) > 0.001 {
					t.Errorf("#%s border is %v wide", id, w)
				}
				for _, rad := range it.Radii {
					if rad != 6 {
						t.Errorf("#%s corner radius %v, want 6", id, rad)
					}
				}
			}
		}
		if _, x, ok := phoneFirstRun(p, l, "a"); !ok || math.Abs(x-(5+1.0/3)) > 0.01 {
			t.Errorf("text starts at %v, want 5 px of padding after a border of one device pixel", x)
		}
	}
	p, l := phonePage(t, FormThemeIOS, false, 1, `<input id=a value=x disabled><input id=b placeholder=ph><textarea id=t disabled>q</textarea><textarea id=u placeholder=ph></textarea>`)
	for _, id := range []string{"a", "t"} {
		col, _, ok := phoneFirstRun(p, l, id)
		if !ok || math.Abs(float64(col.R)-60/255.) > .005 || math.Abs(float64(col.G)-60/255.) > .005 || math.Abs(float64(col.B)-67/255.) > .005 || math.Abs(float64(col.A)-0.3) > .005 {
			t.Errorf("#%s disabled text is %v, want rgba(60,60,67,.3)", id, col)
		}
	}
	for _, id := range []string{"b", "u"} {
		if col, _, ok := phoneFirstRun(p, l, id); !ok || !colorIs(col, 0xa9a9a9) {
			t.Errorf("#%s placeholder is %v, want #a9a9a9", id, col)
		}
	}
}

// The pills of the iOS theme: grey fills in the light and dark schemes, 20 px
// high (22 for dates), fully rounded.
func TestFormThemeIOSPills(t *testing.T) {
	const body = `<input id=s type=search><button id=b>b</button><input id=r type=reset><select id=d><option>a</select><input id=f type=file><input id=t type=date value=2026-12-12><input id=m type=month><input id=sb type=submit><button id=x disabled>b</button><select id=xs disabled><option>a</select><input id=xf type=file disabled><input id=xd type=date disabled>`
	for _, dark := range []bool{false, true} {
		pick := func(l, d uint32) uint32 {
			if dark {
				return d
			}
			return l
		}
		p, l := phonePage(t, FormThemeIOS, dark, 1, body)
		for id, want := range map[string]uint32{
			"s": pick(0xeeeeef, 0x1c1c1e), "b": pick(0xe9e9ea, 0x262629), "r": pick(0xe9e9ea, 0x262629), "d": pick(0xe9e9ea, 0x262629),
			"f": pick(0xe9e9ea, 0x262629), "t": pick(0xe9e9ea, 0x262629), "m": pick(0xe9e9ea, 0x262629),
			"x": pick(0xf6f6f7, 0x0f0f10), "xs": pick(0xf6f6f7, 0x0f0f10), "xf": pick(0xf6f6f7, 0x0f0f10), "xd": pick(0xf6f6f7, 0x0f0f10),
			"sb": pick(0x0088ff, 0x0091ff),
		} {
			if !anyColor(fillColors(p, l, id), want) {
				t.Errorf("dark=%v #%s lacks the fill #%06x (has %v)", dark, id, want, fillColors(p, l, id))
			}
			var h float64
			switch id {
			case "f", "xf":
				// The button of a file input is the pill.
				h = 20
				for _, i := range itemsUnder(p, l, id, ItemFillRoundedRect) {
					if it := l.Item(i); colorIs(it.Paint.Color, want) {
						if math.Abs(it.Rect.H-h) > 0.001 || it.Radii[0] < 9.9 {
							t.Errorf("dark=%v #%s pill is %v with radii %v", dark, id, it.Rect, it.Radii)
						}
					}
				}
				continue
			case "t", "m", "xd":
				h = 22
			default:
				h = 20
			}
			if r, _ := p.BoundingClientRect(byID(t, p, id)); r.H != h {
				t.Errorf("#%s is %v high, want %v", id, r.H, h)
			}
		}
		if col, _, ok := phoneFirstRun(p, l, "sb"); !ok || !colorIs(col, 0xffffff) {
			t.Errorf("submit text is %v, want white", col)
		}
	}
	// A button has 11 px of padding at each end, a drop-down 5 px and 19 px at
	// the chevron end.
	p, _ := phonePage(t, FormThemeIOS, false, 1, `<button id=b>b</button><select id=d><option>a</select>`)
	for id, want := range map[string][2]float64{"b": {11, 11}, "d": {5, 19}} {
		st := p.tree.nodes[byID(t, p, id)].style
		if st.Padding[EdgeLeft].Px != want[0] || st.Padding[EdgeRight].Px != want[1] {
			t.Errorf("#%s padding %v and %v, want %v", id, st.Padding[EdgeLeft].Px, st.Padding[EdgeRight].Px, want)
		}
	}
}

// A drop-down ends in up and down chevrons, a search field starts with a
// magnifying glass; both are painted, and the text keeps clear of them.
func TestFormThemeIOSGlyphs(t *testing.T) {
	p, l := phonePage(t, FormThemeIOS, false, 1, `<select id=d><option>a</select><input id=s type=search value=q><input id=e type=text>`)
	d, _ := p.BoundingClientRect(byID(t, p, "d"))
	var chev []Rect
	for _, i := range itemsOf(p, l, "d", ItemFillPath) {
		chev = append(chev, l.Item(i).Rect)
	}
	if len(chev) != 2 {
		t.Fatalf("%d chevrons, want 2", len(chev))
	}
	for _, r := range chev {
		if r.X < d.X+d.W-19 || r.X+r.W > d.X+d.W-1 {
			t.Errorf("chevron %v is not in the last 19 px of %v", r, d)
		}
	}
	if chev[0].Y >= chev[1].Y {
		t.Errorf("chevrons %v are not one above the other", chev)
	}
	if len(itemsOf(p, l, "s", ItemFillPath)) == 0 || len(itemsOf(p, l, "s", ItemBorder)) < 2 {
		t.Error("no magnifying glass")
	}
	if len(itemsOf(p, l, "e", ItemFillPath)) != 0 {
		t.Error("a text field has a glyph")
	}
	s, _ := p.BoundingClientRect(byID(t, p, "s"))
	if _, x, _ := phoneFirstRun(p, l, "s"); x < s.X+14 {
		t.Errorf("search text starts at %v, inside the magnifying glass", x)
	}
	// A disabled drop-down fades its chevrons.
	p, l = phonePage(t, FormThemeIOS, false, 1, `<select id=d disabled><option>a</select>`)
	for _, i := range itemsOf(p, l, "d", ItemFillPath) {
		if a := l.Item(i).Paint.Color.A; math.Abs(float64(a)-0.3) > 0.01 {
			t.Errorf("disabled chevron alpha %v", a)
		}
	}
}

// Check boxes and radio buttons of the iOS theme: 16 px with a 3 px 3 px 3 px
// 2 px margin, a 1.5 px grey ring off, blue with a white mark on, half strength
// when disabled.
func TestFormThemeIOSChecks(t *testing.T) {
	for _, dark := range []bool{false, true} {
		ring, blue := uint32(0x8a8a8e), uint32(0x0088ff)
		if dark {
			ring, blue = 0x8d8d93, 0x0091ff
		}
		p, _ := phonePage(t, FormThemeIOS, dark, 1, `<input id=a type=checkbox><input id=b type=checkbox><input id=r type=radio><input id=q type=radio checked><input id=k type=checkbox checked><input id=i type=checkbox><input id=dk type=checkbox checked disabled><input id=dr type=radio checked disabled><input id=do type=checkbox disabled>`)
		p.SetIndeterminate(byID(t, p, "i"), true)
		p.Layout()
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		a, _ := p.BoundingClientRect(byID(t, p, "a"))
		b, _ := p.BoundingClientRect(byID(t, p, "b"))
		if a.W != 16 || a.H != 16 || a.X != 2 || b.X-(a.X+a.W) != 5 {
			t.Errorf("check box %v then %v: want 16 px at x=2 and a 3 + 2 px gap", a, b)
		}
		for _, id := range []string{"a", "r"} {
			var found bool
			for _, i := range itemsOf(p, l, id, ItemBorder) {
				sd := l.BorderOf(i).Sides[0]
				if colorIs(sd.Color, ring) && math.Abs(sd.Width-1.5) < 0.001 {
					found = true
				}
			}
			if !found {
				t.Errorf("dark=%v #%s has no 1.5 px ring #%06x", dark, id, ring)
			}
		}
		for _, id := range []string{"q", "k", "i"} {
			if !anyColor(fillColors(p, l, id), blue) || !anyColor(fillColors(p, l, id), 0xffffff) && len(itemsOf(p, l, id, ItemFillPath)) == 0 {
				t.Errorf("dark=%v #%s is not blue with a white mark", dark, id)
			}
		}
		if !anyColor(fillColors(p, l, "q"), 0xffffff) || !anyColor(fillColors(p, l, "i"), 0xffffff) {
			t.Errorf("dark=%v radio dot or bar is not white", dark)
		}
		for _, i := range itemsOf(p, l, "k", ItemFillPath) {
			if !colorIs(l.Item(i).Paint.Color, 0xffffff) {
				t.Error("tick is not white")
			}
		}
		for _, id := range []string{"dk", "dr", "do"} {
			for _, i := range append(itemsOf(p, l, id, ItemFillRoundedRect), itemsOf(p, l, id, ItemFillPath)...) {
				if a := l.Item(i).Paint.Color.A; math.Abs(float64(a)-0.5) > 0.001 {
					t.Errorf("dark=%v #%s paints at alpha %v, want half strength", dark, id, a)
				}
			}
			for _, i := range itemsOf(p, l, id, ItemBorder) {
				if a := l.BorderOf(i).Sides[0].Color.A; math.Abs(float64(a)-0.5) > 0.001 {
					t.Errorf("dark=%v #%s ring alpha %v", dark, id, a)
				}
			}
		}
	}
}

// A slider has a 4 px track and a 24 x 16 white pill thumb; progress and meter
// are 160 x 16 and 80 x 16 with bars 8 and 14 px high, 1 px in at each end.
func TestFormThemeIOSRangeBars(t *testing.T) {
	for _, dark := range []bool{false, true} {
		track := uint32(0xe4e4e5)
		if dark {
			track = 0x2b2b2e
		}
		p, l := phonePage(t, FormThemeIOS, dark, 1, `<input id=r type=range value=50><progress id=p value=.5></progress><meter id=m value=.5></meter>`)
		var tr bool
		for _, i := range itemsOf(p, l, "r", ItemFillRoundedRect) {
			if it := l.Item(i); colorIs(it.Paint.Color, track) {
				tr = it.Rect.H == 4
			}
		}
		if !tr {
			t.Errorf("dark=%v slider has no 4 px track #%06x", dark, track)
		}
		if th, ok := p.ControlPart(byID(t, p, "r"), ControlPartSliderThumb); !ok || th.W != 24 || th.H != 16 {
			t.Errorf("thumb %v", th)
		}
		var pill bool
		for _, i := range itemsOf(p, l, "r", ItemFillRoundedRect) {
			if it := l.Item(i); it.Rect.W == 23 && it.Rect.H == 15 && colorIs(it.Paint.Color, 0xffffff) {
				pill = true
			}
		}
		if !pill {
			t.Errorf("dark=%v slider has no white 24 x 16 pill", dark)
		}
		for id, c := range map[string]struct{ w, bar float64 }{"p": {160, 8}, "m": {80, 14}} {
			n := byID(t, p, id)
			r, _ := p.BoundingClientRect(n)
			if r.W != c.w || r.H != 16 {
				t.Errorf("#%s is %vx%v", id, r.W, r.H)
			}
			var ok bool
			for _, i := range itemsOf(p, l, id, ItemFillRoundedRect) {
				if it := l.Item(i); colorIs(it.Paint.Color, track) && it.Rect.H == c.bar && it.Rect.X == r.X+1 && it.Rect.W == c.w-2 {
					ok = it.Radii[0] == c.bar/2
				}
			}
			if !ok {
				t.Errorf("dark=%v #%s has no %v px rounded track 1 px in", dark, id, c.bar)
			}
		}
	}
}

// The controls of the iOS theme are set in 11 px system-ui with letter-spacing
// .03em.
func TestFormThemeIOSFont(t *testing.T) {
	p, _ := phonePage(t, FormThemeIOS, false, 1, `<input id=a><textarea id=b></textarea><select id=c><option>a</select><button id=d>b</button><input id=e type=date><input id=f type=search>`)
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		st := p.tree.nodes[byID(t, p, id)].style
		if st.FontSize != 11 || math.Abs(st.LetterSpacing-0.33) > 0.001 {
			t.Errorf("#%s is %v px with letter-spacing %v, want 11 and .33", id, st.FontSize, st.LetterSpacing)
		}
	}
}

// The dark page canvas of Android is the browser's #121212.
func TestFormThemeAndroidDarkCanvas(t *testing.T) {
	_, l := phonePage(t, FormThemeAndroid, true, 1, `<input>`)
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.W >= 400 && it.Rect.H >= 300 {
			if !colorIs(it.Paint.Color, 0x121212) {
				t.Errorf("canvas is %v, want #121212", it.Paint.Color)
			}
			return
		}
	}
	t.Error("no canvas fill")
}
