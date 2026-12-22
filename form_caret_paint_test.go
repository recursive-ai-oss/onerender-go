package onerender

import "testing"

// fieldCaret paints into l and returns the caret item's rectangle and colour;
// ok is false when the list has none.
func fieldCaret(t *testing.T, p *Page, l *DisplayList) (r Rect, c Color, ok bool) {
	t.Helper()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.ID.Part() == partCaret {
			return it.Rect, it.Paint.Color, true
		}
	}
	return Rect{}, Color{}, false
}

const caretFields = `<body style="margin:0"><style>input,textarea{display:block;margin:0 0 10px;border:0;padding:0;font:16px/20px 'Liberation Mono';width:100px;height:20px}textarea{height:60px}</style>` +
	`<input id=a value=abc><input id=e placeholder=name><input id=r style="text-align:right"><input id=h dir=rtl value="אבג"><textarea id=t>ab
</textarea>` +
	`<input id=c value=x style="caret-color:red"><input id=ro value=abc readonly><input id=d value=abc disabled>`

// The focused text control draws a one px caret where its selection is
// collapsed.
func TestFieldCaretPaint(t *testing.T) {
	p := newTestPage(t, caretFields, 400, 300)
	w := p.measureString(p.tree.nodes[byID(t, p, "a")].style, "a")
	l := NewDisplayList()
	if _, _, ok := fieldCaret(t, p, l); ok {
		t.Fatal("a caret with no focus")
	}
	at := func(id string, off int, want Rect, col Color) {
		t.Helper()
		n := byID(t, p, id)
		p.Focus(n, FocusOptions{})
		p.SetSelectionRange(n, off, off, false)
		r, c, ok := fieldCaret(t, p, l)
		if !ok || r.W != 1 || r.X < want.X-1 || r.X > want.X+1 || r.Y < want.Y-1 || r.Y > want.Y+1 || r.H < 16 || r.H > 20 || c != col {
			t.Errorf("%s at %d: caret %v %v %v, want about %v %v", id, off, r, c, ok, want, col)
		}
	}
	black := Color{0, 0, 0, 1}
	at("a", 0, Rect{X: 0, Y: 1}, black)
	at("a", 2, Rect{X: 2 * w, Y: 1}, black)
	at("e", 0, Rect{X: 0, Y: 31}, black)
	at("r", 0, Rect{X: 99, Y: 61}, black)
	at("h", 0, Rect{X: 100, Y: 91}, black)
	at("h", 3, Rect{X: 100 - 3*w, Y: 91}, black)
	at("t", 3, Rect{X: 0, Y: 141}, black) // the line after the last break
	at("c", 1, Rect{X: w, Y: 191}, Color{1, 0, 0, 1})

	n := byID(t, p, "a")
	p.Focus(n, FocusOptions{})
	p.SetSelectionRange(n, 0, 2, false)
	if r, _, ok := fieldCaret(t, p, l); ok {
		t.Errorf("a caret %v beside a selected range", r)
	}
	if p.CaretVisible() {
		t.Error("CaretVisible beside a selected range")
	}
	p.Focus(byID(t, p, "ro"), FocusOptions{})
	if r, _, ok := fieldCaret(t, p, l); ok || p.CaretVisible() {
		t.Errorf("a caret %v in a read-only field", r)
	}
	if p.Focus(byID(t, p, "d"), FocusOptions{}) {
		t.Error("a disabled field took the focus")
	}
}

// A blink and a move of the caret rewrite its item in place, and a blink
// allocates nothing.
func TestFieldCaretPatches(t *testing.T) {
	p := newTestPage(t, caretFields, 400, 300)
	fresh := func(off int, now float64) *DisplayList {
		f := newTestPage(t, caretFields, 400, 300)
		f.SetTime(now)
		n := byID(t, f, "a")
		f.Focus(n, FocusOptions{})
		f.SetSelectionRange(n, off, off, false)
		fl := NewDisplayList()
		if err := f.Paint(fl, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		return fl
	}
	n := byID(t, p, "a")
	p.Focus(n, FocusOptions{})
	l := NewDisplayList()
	fieldCaret(t, p, l)
	full := p.fullPaints
	for i, step := range []struct {
		off     int
		advance float64
		on      bool
	}{{0, 600, false}, {0, 500, true}, {2, 0, true}, {2, 600, false}, {1, 0, true}, {3, 0, true}} {
		if step.advance == 0 {
			p.SetSelectionRange(n, step.off, step.off, false)
		} else {
			p.Advance(step.advance)
		}
		_, c, ok := fieldCaret(t, p, l)
		if !ok || (c.A > 0) != step.on {
			t.Fatalf("step %d: caret %v %v, want on=%v", i, c, ok, step.on)
		}
		now := p.Time()
		if !step.on {
			// the fresh page's caret is set at time 0, so it is off 600 later
			continue
		}
		if want := fresh(step.off, now); !listsEqual(t, l, want) {
			t.Fatalf("step %d: the patched list differs from a fresh page's", i)
		}
	}
	if p.fullPaints != full {
		t.Errorf("%d full paints for blinks and caret moves", p.fullPaints-full)
	}
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(100, func() {
		p.Advance(500)
		_ = p.Paint(l, PaintOptions{})
	}); n != 0 {
		t.Errorf("a blink allocates %v times", n)
	}
	if p.fullPaints != full {
		t.Errorf("%d full paints while blinking", p.fullPaints-full)
	}
}

// The composition text of a field is underlined, its target clause thicker,
// and the caret stands inside it.
func TestFieldPreeditPaint(t *testing.T) {
	p := newTestPage(t, caretFields, 400, 300)
	n := byID(t, p, "a")
	w := p.measureString(p.tree.nodes[n].style, "a")
	p.Focus(n, FocusOptions{})
	p.SetSelectionRange(n, 3, 3, false)
	p.CompositionUpdate("xyz", 1)
	l := NewDisplayList()
	lines := func() (out []Rect) {
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Kind == ItemFillRect && it.ID.Part() == partPreedit {
				out = append(out, it.Rect)
			}
		}
		return out
	}
	if u := lines(); len(u) != 1 || u[0].H != 1 || u[0].W < 3*w-1 || u[0].W > 3*w+1 {
		t.Fatalf("underlines %v", u)
	}
	if r, _, ok := fieldCaret(t, p, l); !ok || r.X < 4*w-1 || r.X > 4*w+1 {
		t.Errorf("caret %v in the composition", r)
	}
	if p.SetCompositionTarget(1, 2) == ChangeNone {
		t.Error("a new target changed nothing")
	}
	if u := lines(); len(u) != 2 || u[1].H != 2 || u[1].X < 4*w-1 || u[1].X > 4*w+1 || u[1].W > w+1 {
		t.Errorf("underlines with a target %v", u)
	}
	p.CompositionCommit("q")
	if u := lines(); len(u) != 0 {
		t.Errorf("underlines after the commit %v", u)
	}
}
