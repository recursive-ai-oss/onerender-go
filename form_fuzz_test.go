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
