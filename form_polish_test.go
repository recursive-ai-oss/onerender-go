package onerender

import (
	"strings"
	"testing"
)

// A click on a control inside a label is that control's own: the label does
// not send it on to the control it labels.
func TestLabelDoesNotRetargetInnerControlClicks(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><label id=l><input id=a type=checkbox> text <input id=b type=text style="width:80px"></label>`, 400, 100)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	r, _ := p.BoundingClientRect(b)
	in := PointerInput{X: r.X + 10, Y: r.Y + r.H/2}
	in.Action = PointerDown
	p.Pointer(in)
	in.Action = PointerUp
	p.Pointer(in)
	if p.Focused() != b {
		t.Fatalf("focus is %v, want the clicked field", p.Focused())
	}
	if ch := chk(p, a); ch {
		t.Fatal("the label toggled its checkbox from a click on another control")
	}
	// the label's own text still forwards
	l, _ := p.BoundingClientRect(byID(t, p, "l"))
	in = PointerInput{X: l.X + 35, Y: l.Y + 8, Action: PointerDown}
	p.Pointer(in)
	in.Action = PointerUp
	p.Pointer(in)
	if !chk(p, a) {
		t.Fatal("a click on label text did not reach the control")
	}
}

func TestTextareaPageKeys(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 30; i++ {
		sb.WriteString("line\n")
	}
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=t rows=5 cols=20>`+sb.String()+`</textarea>`, 400, 300)
	id := byID(t, p, "t")
	p.Focus(id, FocusOptions{})
	p.SetSelectionRange(id, 0, 0, false)
	p.KeyDown(KeyInput{Key: "PageDown"})
	st, _ := p.State(id)
	lines := strings.Count(st.Value[:st.SelectionStart], "\n")
	if lines < 2 || lines > 6 {
		t.Fatalf("PageDown moved the caret %d lines", lines)
	}
	p.KeyDown(KeyInput{Key: "PageUp"})
	if st, _ = p.State(id); st.SelectionStart != 0 {
		t.Fatalf("PageUp left the caret at %d", st.SelectionStart)
	}
	for i := 0; i < 20; i++ {
		p.KeyDown(KeyInput{Key: "PageDown"})
	}
	if st, _ = p.State(id); st.SelectionStart != len(st.Value) {
		t.Fatalf("repeated PageDown stopped at %d of %d", st.SelectionStart, len(st.Value))
	}
}

func chk(p *Page, id NodeID) bool {
	st, _ := p.State(id)
	return st.Checked
}

var _ = strings.Count
