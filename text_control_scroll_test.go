package onerender

import (
	"strings"
	"testing"
)

const scrollFieldsPage = `<body style="margin:0;font:16px Liberation Sans"><textarea id=t style="width:100px;height:60px;margin:0;padding:0;border:0">` +
	"line0\nline1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10\nline11\nline12\nline13\nline14" +
	`</textarea><input id=i style="width:80px;margin:0;padding:0;border:0;position:absolute;left:0;top:100px" value="abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz">`

func caretInside(t *testing.T, p *Page, box Rect, what string) Rect {
	t.Helper()
	r, ok := p.CaretRect()
	if !ok {
		t.Fatalf("%s: no caret", what)
	}
	if r.X < box.X-0.5 || r.X > box.X+box.W+0.5 || r.Y < box.Y-0.5 || r.Y+r.H > box.Y+box.H+0.5 {
		t.Fatalf("%s: caret %v outside the box %v", what, r, box)
	}
	return r
}

// A textarea scrolls vertically as its caret moves, like any scroll
// container, and the caret, state and hit testing follow the offset.
func TestTextareaScrollsToCaret(t *testing.T) {
	p := newTestPage(t, scrollFieldsPage, 400, 300)
	ta := byID(t, p, "t")
	box, _ := p.BoundingClientRect(ta)
	p.Focus(ta, FocusOptions{})
	p.KeyDown(KeyInput{Key: "End", Modifiers: ModControl})
	m, _ := p.ScrollMetrics(ta)
	if m.ScrollTop <= 0 || m.ScrollTop != m.MaxScrollTop {
		t.Fatalf("scrollTop %v after Ctrl+End, want the maximum %v", m.ScrollTop, m.MaxScrollTop)
	}
	if st, _ := p.State(ta); st.ScrollTop != m.ScrollTop {
		t.Fatalf("State.ScrollTop %v, want %v", st.ScrollTop, m.ScrollTop)
	}
	caretInside(t, p, box, "end")
	// Arrow up keeps scrolling only when the caret would leave the box.
	before := m.ScrollTop
	p.KeyDown(KeyInput{Key: "ArrowUp"})
	if y := func() float64 { _, y := p.ScrollOffset(ta); return y }(); y != before {
		t.Fatalf("one line up moved the scroll from %v to %v", before, y)
	}
	// Typing never drifts the offset away from the caret.
	p.InsertText("x")
	caretInside(t, p, box, "after typing")
	p.KeyDown(KeyInput{Key: "Home", Modifiers: ModControl})
	if _, y := p.ScrollOffset(ta); y != 0 {
		t.Fatalf("scrollTop %v after Ctrl+Home, want 0", y)
	}
	caretInside(t, p, box, "start")
}

// A click in a scrolled textarea lands on the line under the pointer, not on
// the line the unscrolled layout has there.
func TestTextareaClickInScrolledField(t *testing.T) {
	p := newTestPage(t, scrollFieldsPage, 400, 300)
	ta := byID(t, p, "t")
	p.Focus(ta, FocusOptions{})
	p.KeyDown(KeyInput{Key: "End", Modifiers: ModControl})
	cr, _ := p.CaretRect()
	p.Pointer(PointerInput{Action: PointerDown, X: 2, Y: 5})
	p.Pointer(PointerInput{Action: PointerUp, X: 2, Y: 5})
	st, _ := p.State(ta)
	value := st.Value
	line := strings.Count(value[:st.SelectionStart], "\n")
	_, y := p.ScrollOffset(ta)
	want := int((y + 5) / cr.H) // the line under the pointer, counted from the unscrolled top
	if line != want {
		t.Fatalf("click at the top of the scrolled field landed on line %d, want about %d (scrollTop %v)", line, want, y)
	}
}

// A single-line field scrolls horizontally to keep the caret in view.
func TestInputScrollsToCaret(t *testing.T) {
	p := newTestPage(t, scrollFieldsPage, 400, 300)
	in := byID(t, p, "i")
	box, _ := p.BoundingClientRect(in)
	p.Focus(in, FocusOptions{})
	p.KeyDown(KeyInput{Key: "End"})
	st, _ := p.State(in)
	if st.ScrollLeft <= 0 {
		t.Fatalf("scrollLeft %v after End, want > 0", st.ScrollLeft)
	}
	caretInside(t, p, box, "end")
	// The painted text is shifted left by the offset.
	p.KeyDown(KeyInput{Key: "Home"})
	l1 := NewDisplayList()
	if err := p.Paint(l1, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	p.KeyDown(KeyInput{Key: "End"})
	l2 := NewDisplayList()
	if err := p.Paint(l2, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	x1, x2 := inputRunX(l1), inputRunX(l2)
	if d := x1 - x2; d < st.ScrollLeft-1 || d > st.ScrollLeft+1 {
		t.Fatalf("text moved by %v, want the scroll offset %v", d, st.ScrollLeft)
	}
	p2, in2 := p, in
	// A click at the left edge lands on the characters shown there.
	p2.Pointer(PointerInput{Action: PointerDown, X: 1, Y: 108})
	p2.Pointer(PointerInput{Action: PointerUp, X: 1, Y: 108})
	st2, _ := p2.State(in2)
	if st2.SelectionStart < 20 || st2.SelectionStart > 40 {
		t.Fatalf("click at the left edge put the caret at %d, want one of the last characters", st2.SelectionStart)
	}
	p.KeyDown(KeyInput{Key: "Home"})
	if st, _ := p.State(in); st.ScrollLeft != 0 {
		t.Fatalf("scrollLeft %v after Home, want 0", st.ScrollLeft)
	}
}

func inputRunX(l *DisplayList) float64 {
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemGlyphRun && it.Node != NoNode && strings.HasPrefix(l.RunOf(i).Text, "abc") {
			return it.Local.X
		}
	}
	return -1
}
