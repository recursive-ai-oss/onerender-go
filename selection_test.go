package onerender

import (
	"strings"
	"testing"
)

// textNodeWith finds the text node whose data contains s.
func textNodeWith(tb testing.TB, p *Page, s string) NodeID {
	tb.Helper()
	t := p.Tree()
	for n := NodeID(1); int(n) < t.Len(); n++ {
		if t.Kind(n) == NodeText && strings.Contains(t.Text(n), s) {
			return n
		}
	}
	tb.Fatalf("no text node with %q", s)
	return NoNode
}

func dragSelect(p *Page, x0, y0, x1, y1 float64) {
	p.Pointer(PointerInput{Action: PointerMove, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerDown, X: x0, Y: y0})
	p.Pointer(PointerInput{Action: PointerMove, X: x1, Y: y1})
	p.Pointer(PointerInput{Action: PointerUp, X: x1, Y: y1})
}

const selDoc = `<body style="margin:0;font:16px Liberation Sans"><p style="margin:0" id=a>Hello brave new world</p><p style="margin:0" id=b>Second paragraph</p><div style="user-select:none">hidden words</div><div>tail <b>bold</b> end</div>`

func TestDragSelectsAcrossParagraphs(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	a, b := textNodeWith(t, p, "Hello"), textNodeWith(t, p, "Second")
	ra, rb := p.TextRects(a)[0], p.TextRects(b)[0]
	dragSelect(p, ra.X+1, ra.Y+ra.H/2, rb.X+rb.W-1, rb.Y+rb.H/2)
	if got, want := p.SelectedText(), "Hello brave new world\n\nSecond paragraph"; got != want {
		t.Fatalf("selected %q, want %q", got, want)
	}
	if _, _, ok := p.Selection(); !ok {
		t.Fatal("Selection reports none")
	}
	if len(p.SelectionRects()) != 2 {
		t.Fatalf("highlight rects = %d, want 2", len(p.SelectionRects()))
	}
}

func TestSelectionSkipsUserSelectNoneAndKeepsInlineText(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	p.SelectAll()
	got := p.SelectedText()
	if strings.Contains(got, "hidden") {
		t.Fatalf("user-select: none text selected: %q", got)
	}
	if want := "Hello brave new world\n\nSecond paragraph\n\ntail bold end"; got != want {
		// the div after a p is one line break from it, the p before it two
		if want2 := "Hello brave new world\n\nSecond paragraph\ntail bold end"; got != want2 {
			t.Fatalf("selected %q", got)
		}
	}
}

func TestDoubleClickSelectsWordAndCopyWritesClipboard(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	var clip memClipboard
	p.SetClipboard(&clip)
	a := textNodeWith(t, p, "Hello")
	r := p.TextRects(a)[0]
	x, y := r.X+r.W*0.3, r.Y+r.H/2 // inside "brave"
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y, ClickCount: 2})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y, ClickCount: 2})
	if got := p.SelectedText(); got != "brave" {
		t.Fatalf("double click selected %q", got)
	}
	if !p.Copy() || clip.s != "brave" {
		t.Fatalf("copy wrote %q", clip.s)
	}
	// Ctrl+C through the keyboard does the same
	clip.s = ""
	p.KeyDown(KeyInput{Key: "c", Modifiers: ModControl})
	if clip.s != "brave" {
		t.Fatalf("Ctrl+C wrote %q", clip.s)
	}
}

func TestTripleClickSelectsParagraph(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	b := textNodeWith(t, p, "Second")
	r := p.TextRects(b)[0]
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 5, Y: r.Y + 5, ClickCount: 3})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + 5, Y: r.Y + 5, ClickCount: 3})
	if got := p.SelectedText(); got != "Second paragraph" {
		t.Fatalf("triple click selected %q", got)
	}
}

func TestWrappedLineKeepsItsSpace(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div style="width:70px">alpha beta gamma delta</div>`, 300, 300)
	if n := len(p.TextBoxes(textNodeWith(t, p, "alpha"))); n < 3 {
		t.Fatalf("expected the text to wrap, got %d pieces", n)
	}
	p.SelectAll()
	if got := p.SelectedText(); got != "alpha beta gamma delta" {
		t.Fatalf("wrapped text selected as %q", got)
	}
}

func TestBreakAndPreservedNewline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div>one<br>two</div><pre style="margin:0">x
y</pre>`, 300, 300)
	p.SelectAll()
	if got, want := p.SelectedText(), "one\ntwo\nx\ny"; got != want {
		t.Fatalf("selected %q, want %q", got, want)
	}
}

func TestSelectionIsPaintedAndEventsFire(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	var types []string
	for _, ty := range []string{"selectstart", "selectionchange"} {
		ty := ty
		p.AddEventListener(NodeDocument, ty, func(e *Event) { types = append(types, ty) }, ListenerOptions{})
	}
	a := textNodeWith(t, p, "Hello")
	r := p.TextRects(a)[0]
	dragSelect(p, r.X+1, r.Y+3, r.X+r.W-1, r.Y+3)
	if len(types) == 0 || types[0] != "selectstart" || types[len(types)-1] != "selectionchange" {
		t.Fatalf("events %v", types)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	fills := 0
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.ID.Part() == partSelection {
			fills++
		}
	}
	if fills != 1 {
		t.Fatalf("selection fills = %d, want 1", fills)
	}
	// a canceled selectstart starts nothing
	p.ClearSelection()
	p.AddEventListener(NodeDocument, "selectstart", func(e *Event) { e.PreventDefault() }, ListenerOptions{})
	dragSelect(p, r.X+1, r.Y+3, r.X+r.W-1, r.Y+3)
	if p.SelectedText() != "" {
		t.Fatal("canceled selectstart still selected")
	}
}

func TestSelectionFollowsFocusIntoAControl(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><p>some text</p><input id=i value=abc>`, 300, 200)
	p.SelectAll()
	if p.SelectedText() == "" {
		t.Fatal("nothing selected")
	}
	p.Focus(byID(t, p, "i"), FocusOptions{})
	if p.SelectedText() != "" {
		t.Fatal("document selection survived focus moving into a text control")
	}
}

func TestSetSelectionRejectsHiddenText(t *testing.T) {
	p := newTestPage(t, selDoc, 400, 300)
	h := textNodeWith(t, p, "hidden")
	a := textNodeWith(t, p, "Hello")
	if err := p.SetSelection(TextPosition{a, 0}, TextPosition{h, 3}); err == nil {
		t.Fatal("selected into user-select: none text")
	}
	if p.SetSelection(TextPosition{a, 6}, TextPosition{a, 11}) != nil || p.SelectedText() != "brave" {
		t.Fatalf("SetSelection gave %q", p.SelectedText())
	}
	// edits that remove the selected text drop the selection
	p.Tree().Remove(a)
	if p.SelectedText() != "" {
		t.Fatal("selection of removed text remains")
	}
}

func FuzzSelection(f *testing.F) {
	f.Add(selDoc, 3.0, 4.0, 90.0, 40.0)
	f.Add(`<div style="columns:2;width:100px">a b c d e f g<br><br><table><tr><td>x<td>y</table><p>q`, 10.0, 10.0, 60.0, 80.0)
	f.Fuzz(func(t *testing.T, src string, x0, y0, x1, y1 float64) {
		if len(src) > 4096 {
			return
		}
		p := newTestPage(t, src, 200, 200)
		dragSelect(p, x0, y0, x1, y1)
		a := p.SelectedText()
		p.SelectAll()
		_ = p.SelectedText()
		_ = p.SelectionRects()
		p.Advance(2000)
		p.Pointer(PointerInput{Action: PointerDown, X: x0, Y: y0, ClickCount: 3})
		p.Pointer(PointerInput{Action: PointerUp, X: x0, Y: y0, ClickCount: 3})
		p.Copy()
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		p.Advance(2000) // past the double-click interval
		p.ClearSelection()
		dragSelect(p, x0, y0, x1, y1)
		if b := p.SelectedText(); b != a {
			t.Fatalf("the same drag selected %q then %q", a, b)
		}
	})
}
