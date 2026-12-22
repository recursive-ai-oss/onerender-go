package onerender

import (
	"math"
	"testing"
)

const fieldHead = `<!doctype html><body style="margin:0"><style>input,textarea,div{display:block;border:0;padding:0;margin:0;font:16px 'Liberation Sans'}</style>`

func fillsOfPart(t *testing.T, p *Page, part uint32) (out []Item) {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && uint32(it.ID.Part()) == part {
			out = append(out, *it)
		}
	}
	return out
}

// A selection set by the host leaves the field where it is scrolled; a key
// brings the caret back into view.
func TestSetSelectionRangeDoesNotScroll(t *testing.T) {
	p := newTestPage(t, fieldHead+`<input id=i style="width:60px" value="a long value that does not fit">`, 300, 100)
	n := byID(t, p, "i")
	p.Focus(n, FocusOptions{})
	p.SetSelectionRange(n, 30, 30, false)
	if m, _ := p.State(n); m.ScrollLeft != 0 {
		t.Errorf("scrolled to %v by a script's selection", m.ScrollLeft)
	}
	p.KeyDown(KeyInput{Key: "End"})
	if m, _ := p.State(n); m.ScrollLeft == 0 {
		t.Error("a key did not scroll to the caret")
	}
}

// A ::selection rule that sets only the text colour leaves no fill behind it,
// and a focused field clips its line where an unfocused one has an ellipsis.
func TestFieldSelectionColourAndEllipsis(t *testing.T) {
	p := newTestPage(t, fieldHead+`<style>::selection{color:red}</style><input id=i style="width:60px;text-overflow:ellipsis" value="a long value that does not fit">`, 300, 100)
	n := byID(t, p, "i")
	glyphs := func() (count int) {
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Kind == ItemGlyphRun {
				ids, _, _, _ := l.GlyphsOf(i)
				count += len(ids)
			}
		}
		return count
	}
	short := glyphs()
	p.Focus(n, FocusOptions{})
	if all := glyphs(); all <= short {
		t.Errorf("%d glyphs focused, %d unfocused: the focused field still shortens its line", all, short)
	}
	p.SetSelectionRange(n, 0, 3, false)
	for _, it := range fillsOfPart(t, p, partSelection) {
		if it.Paint.Color.A != 0 {
			t.Errorf("a fill %v behind a selection that sets only its colour", it.Paint.Color)
		}
	}
}

// The rectangle a host is told stands where the caret is painted.
func TestCaretRectFollowsPaintedCaret(t *testing.T) {
	for _, c := range []struct {
		name, field string
		at          int
	}{
		{"empty, right aligned", `<input id=i style="text-align:right">`, 0},
		{"right to left", `<input id=i dir=rtl value="אבג דהו">`, 2},
		{"vertical", `<input id=i style="writing-mode:vertical-rl" value="down">`, 2},
	} {
		p := newTestPage(t, fieldHead+c.field, 300, 300)
		n := byID(t, p, "i")
		p.Focus(n, FocusOptions{})
		p.SetSelectionRange(n, c.at, c.at, false)
		r, ok := p.CaretRect()
		items := fillsOfPart(t, p, partCaret)
		if !ok || len(items) != 1 {
			t.Fatalf("%s: no caret", c.name)
		}
		if got := items[0].Rect; math.Abs(got.X-r.X) > 1 || math.Abs(got.Y-r.Y) > 2 {
			t.Errorf("%s: CaretRect %v, painted %v", c.name, r, got)
		}
	}
}

// In a field with vertical lines the arrows along the lines move by characters
// and the ones across them move by lines.
func TestVerticalFieldArrows(t *testing.T) {
	for _, c := range []struct {
		mode string
		want map[string]int
	}{
		{"vertical-rl", map[string]int{"ArrowUp": 4, "ArrowDown": 6, "ArrowLeft": 9, "ArrowRight": 1, "Home": 4, "End": 7}},
		{"vertical-lr", map[string]int{"ArrowUp": 4, "ArrowDown": 6, "ArrowLeft": 1, "ArrowRight": 9, "Home": 4, "End": 7}},
	} {
		for key, want := range c.want {
			p := newTestPage(t, fieldHead+`<textarea id=t rows=4 cols=12 style="font-family:Liberation Mono;writing-mode:`+c.mode+`">`+"one\ntwo\nthree</textarea>", 400, 400)
			n := byID(t, p, "t")
			p.Focus(n, FocusOptions{})
			p.SetSelectionRange(n, 5, 5, false)
			p.KeyDown(KeyInput{Key: key})
			if st, _ := p.State(n); st.SelectionStart != want || st.SelectionEnd != want {
				t.Errorf("%s %s: selection %d,%d, want %d", c.mode, key, st.SelectionStart, st.SelectionEnd, want)
			}
		}
	}
}

// The composition of an editing host is underlined, in a patched list as in a
// fresh one.
func TestHostCompositionUnderline(t *testing.T) {
	p := newTestPage(t, fieldHead+`<div id=h contenteditable>abc </div>`, 300, 100)
	h := byID(t, p, "h")
	p.Focus(h, FocusOptions{FromKeyboard: true})
	p.KeyDown(KeyInput{Key: "End"})
	kept := NewDisplayList()
	if err := p.Paint(kept, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"ni", "nihongo"} {
		p.CompositionUpdate(text, len(text))
		p.Layout()
		patchedPaint(t, p, kept)
		samePaint(t, p, kept, text)
		if got := fillsOfPart(t, p, partPreedit); len(got) != 1 || got[0].Rect.W < 10 || got[0].Rect.H != 1 {
			t.Fatalf("%s: underline %v", text, got)
		}
	}
	p.CompositionCommit("日本")
	if got := fillsOfPart(t, p, partPreedit); len(got) != 0 {
		t.Errorf("underline left after the composition ended: %v", got)
	}
}
