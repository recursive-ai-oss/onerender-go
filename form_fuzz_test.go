package onerender

import (
	"testing"
)

// FuzzFormValues feeds the value parsers and sanitizers arbitrary text: they
// must not panic and must agree with themselves.
func FuzzFormValues(f *testing.F) {
	for _, s := range []string{"", "5", "-1.5e3", "+1", ".5", "1e", "abc", "1e999", "  7 ", "0x10", "-", "1.2.3", "\u0661", "NaN", "Infinity"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if v, ok := parseValidFloat(s); ok && v != v {
			t.Fatalf("parseValidFloat(%q) is NaN", s)
		}
		if v, ok := parseFloatLenient(s); ok && v != v {
			t.Fatalf("parseFloatLenient(%q) is NaN", s)
		}
		out := sanitizeText("text", s)
		if sanitizeText("text", out) != out {
			t.Fatalf("sanitizeText not idempotent on %q", s)
		}
		sanitizeText("number", s)
		sanitizeText("email", s)
		fs := &formsState{}
		fs.patternMatches(s, s)
		p := NewPage(Options{Width: 200, Height: 100})
		tr := p.Tree()
		in := tr.NewElement("input", nil)
		tr.SetAttr(in, "min", s)
		tr.SetAttr(in, "max", s)
		tr.SetAttr(in, "step", s)
		v := sanitizeRange(tr, in, s, true)
		if v2 := sanitizeRange(tr, in, v, true); v2 != v {
			t.Fatalf("sanitizeRange not idempotent: %q -> %q -> %q", s, v, v2)
		}
	})
}

// FuzzEditing drives a text control with an arbitrary command string: each
// byte picks a key, an insertion or a pointer press. The selection must stay
// inside the value and nothing may panic.
func FuzzEditing(f *testing.F) {
	f.Add("abc\x01\x02\x03", false)
	f.Add("\x00\x00\x07\x08\x09\x0a\x0b", true)
	f.Add("héllo wörld \U0001F600\x05\x05\x05\x0c\x0d", true)
	keys := []string{"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "Backspace", "Delete", "Enter", "PageUp", "PageDown"}
	f.Fuzz(func(t *testing.T, cmds string, area bool) {
		src := `<body style="margin:0"><input id=c maxlength=40 value="seed"></body>`
		if area {
			src = `<body style="margin:0"><textarea id=c cols=10 rows=3>seed text</textarea></body>`
		}
		p := newTestPage(t, src, 300, 200)
		c := byID(t, p, "c")
		p.Focus(c, FocusOptions{})
		box, _ := p.BoundingClientRect(c)
		for i, r := range []rune(cmds) {
			if i > 200 {
				break
			}
			switch {
			case r < 0x20:
				var mods Modifiers
				if r&1 != 0 {
					mods |= ModShift
				}
				if r&2 != 0 {
					mods |= ModControl
				}
				p.KeyDown(KeyInput{Key: keys[int(r>>2)%len(keys)], Modifiers: mods})
			case r == 0x7f:
				p.KeyDown(KeyInput{Key: "z", Modifiers: ModControl})
			default:
				p.InsertText(string(r))
			}
			if r == 0x1f {
				p.Pointer(PointerInput{Action: PointerDown, X: box.X + float64(i%50), Y: box.Y + 3})
				p.Pointer(PointerInput{Action: PointerUp, X: box.X + float64(i%50), Y: box.Y + 3})
			}
			st, _ := p.State(c)
			n := utf16Len(st.Value)
			if st.SelectionStart < 0 || st.SelectionEnd > n || st.SelectionStart > st.SelectionEnd {
				t.Fatalf("selection [%d,%d] outside value of %d units", st.SelectionStart, st.SelectionEnd, n)
			}
		}
		p.Layout()
	})
}

// FuzzPickerValues feeds the date and time parsers and the colour and file
// helpers arbitrary text, and drives a date control with arbitrary keys: no
// panic, sanitized values parse back to themselves, the fields never hold
// numbers outside their range.
func FuzzPickerValues(f *testing.F) {
	for _, s := range []string{"", "2024-02-29", "2024-02-30", "0000-01-01", "275760-09-13", "275761-01-01", "12:30", "12:30:59.999", "24:00", "2020-W53", "2021-W53", "2024-05-06T07:08", "2024-05-06 07:08:09.5", "#ABCDEF", "#abc", "-1-01-01", "2024-1-1", "\u0662\u0660"} {
		f.Add(s, "\x01\x02\x03\x04\x05")
	}
	keys := []string{"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Backspace", "Delete", " ", "Enter", "Escape", "Tab", "0", "1", "2", "9", "a", "p", "m", "PageUp", "PageDown"}
	types := []string{"date", "time", "month", "week", "datetime-local", "color"}
	f.Fuzz(func(t *testing.T, s, cmds string) {
		for k := dtDate; k <= dtLocal; k++ {
			out := sanitizeDateTime(k, s)
			if out != "" {
				n, ok := dtParse(k, out)
				if !ok {
					t.Fatalf("kind %d: sanitized %q does not parse", k, out)
				}
				if k != dtTime && k != dtLocal && dtFormat(k, n) != out {
					t.Fatalf("kind %d: %q formats back as %q", k, out, dtFormat(k, n))
				}
				if again := sanitizeDateTime(k, out); again != out {
					t.Fatalf("kind %d: sanitize not idempotent on %q", k, s)
				}
			}
		}
		if c := sanitizeColor(s); !validSimpleColor(c) {
			t.Fatalf("sanitizeColor(%q) = %q", s, c)
		}
		fileAccept(s)
		parseHexEntry(s)
		typ := types[len(cmds)%len(types)]
		p := newTestPage(t, `<body style="margin:0"><input id=c type=`+typ+`><input id=z></body>`, 400, 300)
		c := byID(t, p, "c")
		p.SetValue(c, s)
		p.Focus(c, FocusOptions{FromKeyboard: true})
		for i := 0; i < len(cmds) && i < 64; i++ {
			p.KeyDown(KeyInput{Key: keys[int(cmds[i])%len(keys)]})
		}
		p.Layout()
		if ctl := p.control(c); ctl != nil && ctl.dt != nil {
			for _, fl := range ctl.dt.fieldList() {
				lo, hi := ctl.dt.bounds(fl)
				if v := ctl.dt.v[fl]; v != -1 && (v < 0 || v > hi && fl != fDay && fl != fWeek) {
					t.Fatalf("field %d holds %d outside %d..%d", fl, v, lo, hi)
				}
			}
			if v := ctl.dt.value(); v != "" && sanitizeDateTime(ctl.dt.kind, v) != v {
				t.Fatalf("fields make %q, which is not a valid value", v)
			}
		}
	})
}

// BenchmarkTypeDate types the digits of a date into a date input.
func BenchmarkTypeDate(b *testing.B) {
	p := newTestPage(b, `<body style="margin:0"><input id=d type=date><p>after</p>`, 800, 600)
	d := byID(b, p, "d")
	p.Focus(d, FocusOptions{FromKeyboard: true})
	digits := "12252024"
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		p.KeyDown(KeyInput{Key: digits[i%len(digits) : i%len(digits)+1]})
		p.Layout()
		i++
	}
}

// BenchmarkOpenPicker opens and closes the calendar of a date input and paints
// the page with it open.
func BenchmarkOpenPicker(b *testing.B) {
	p := newTestPage(b, `<body style="margin:0"><input id=d type=date value=2024-02-14><p>after</p>`, 800, 600)
	d := byID(b, p, "d")
	p.Focus(d, FocusOptions{FromKeyboard: true})
	l := NewDisplayList()
	b.ReportAllocs()
	for b.Loop() {
		p.KeyDown(KeyInput{Key: " "})
		if err := p.Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
		p.KeyDown(KeyInput{Key: "Escape"})
	}
}
