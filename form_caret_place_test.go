package onerender

import (
	"math"
	"testing"
)

// Where browsers put the caret of a field, in whole px: the middle of an empty
// centred line rounds up, a place within text rounds down, and a field
// scrolled to the end of its text keeps the caret inside its content box.
func TestFieldCaretPlace(t *testing.T) {
	const src = `<body style="margin:0"><style>input{display:block;box-sizing:content-box;border:0;padding:0 0 0 2px;margin:0;font:16px 'Liberation Sans'}</style>` +
		`<input id=c style="width:151px;text-align:center"><input id=m value="caret in text"><input id=s size=12 value="a long value that does not fit in the field">`
	p := newTestPage(t, src, 400, 300)
	l := NewDisplayList()
	caret := func(id string, do func(NodeID)) (Rect, NodeID) {
		t.Helper()
		n := byID(t, p, id)
		p.Focus(n, FocusOptions{})
		do(n)
		r, _, ok := fieldCaret(t, p, l)
		if !ok {
			t.Fatalf("%s: no caret", id)
		}
		return r, n
	}
	if r, _ := caret("c", func(NodeID) {}); r.X != 78 { // 2 + 75.5
		t.Errorf("centred caret at %v, want 78", r.X)
	}
	r, n := caret("m", func(n NodeID) { p.SetSelectionRange(n, 5, 5, false) })
	want := 2 + p.measureString(p.tree.nodes[n].style, "caret")
	if want-math.Floor(want) < 0.5 {
		t.Fatalf("the text does not tell rounding down from rounding: %v", want)
	}
	if r.X != math.Floor(want) {
		t.Errorf("caret in text at %v, want %v", r.X, math.Floor(want))
	}
	r, n = caret("s", func(NodeID) { p.KeyDown(KeyInput{Key: "End"}) })
	box, _ := p.BoundingClientRect(n)
	if edge := box.X + box.W; r.X != math.Floor(edge)-1 {
		t.Errorf("caret at the end of a scrolled field at %v, want inside %v", r.X, edge)
	}
}
