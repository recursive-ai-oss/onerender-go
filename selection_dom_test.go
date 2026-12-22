package onerender

import (
	"errors"
	"testing"
)

func TestSelectionRangeFollowsTreeOrder(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><p id="p">alpha <i>beta</i> gamma</p><p id="q">delta</p></body>`, 300, 100)
	pp, q := byID(t, p, "p"), byID(t, p, "q")
	alpha := p.Tree().nodes[pp].first
	delta := p.Tree().nodes[q].first

	// A backward selection keeps its anchor and focus and reports the range
	// with the earlier point first.
	if p.SelectBetween(TextPosition{delta, 2}, TextPosition{alpha, 1}) != nil {
		t.Fatal("SelectBetween refused text points")
	}
	a, f, ok := p.Selection()
	if !ok || a != (TextPosition{delta, 2}) || f != (TextPosition{alpha, 1}) {
		t.Fatalf("Selection %v %v %v", a, f, ok)
	}
	s, e, ok := p.SelectionRange()
	if !ok || s != (TextPosition{alpha, 1}) || e != (TextPosition{delta, 2}) {
		t.Fatalf("SelectionRange %v %v %v", s, e, ok)
	}

	// Points on elements: both paragraphs, from the start of p to the end of q.
	if p.SelectBetween(TextPosition{pp, 0}, TextPosition{q, 1}) != nil {
		t.Fatal("SelectBetween refused element points")
	}
	if s, e, _ := p.SelectionRange(); s != (TextPosition{pp, 0}) || e != (TextPosition{q, 1}) {
		t.Fatalf("element range %v %v", s, e)
	}
	if got := p.SelectedText(); got != "alpha beta gamma\n\ndelta" {
		t.Errorf("SelectedText of both paragraphs: %q", got)
	}

	if p.CollapseSelection(TextPosition{delta, 3}) != nil {
		t.Fatal("CollapseSelection")
	}
	if a, f, _ := p.Selection(); a != f || a != (TextPosition{delta, 3}) {
		t.Errorf("collapsed to %v %v", a, f)
	}
	if p.SelectAllChildren(pp) != nil {
		t.Fatal("SelectAllChildren")
	}
	if s, e, _ := p.SelectionRange(); s != (TextPosition{pp, 0}) || e != (TextPosition{pp, 3}) {
		t.Errorf("all children %v %v", s, e)
	}
	if p.ExtendSelection(TextPosition{delta, 1}) != nil {
		t.Fatal("ExtendSelection")
	}
	if a, f, _ := p.Selection(); a != (TextPosition{pp, 0}) || f != (TextPosition{delta, 1}) {
		t.Errorf("extended to %v %v", a, f)
	}

	// Refusals leave the selection alone.
	before, _, _ := p.Selection()
	if p.SelectBetween(TextPosition{delta, 6}, TextPosition{delta, 0}) == nil || p.SelectBetween(TextPosition{pp, 4}, TextPosition{pp, 0}) == nil || !errors.Is(p.SelectBetween(TextPosition{NodeID(9999), 0}, TextPosition{pp, 0}), ErrNotConnected) {
		t.Error("an offset or node outside the document was accepted")
	}
	if a, _, _ := p.Selection(); a != before {
		t.Error("a refused call changed the selection")
	}
	p.ClearSelection()
	if _, _, ok := p.SelectionRange(); ok {
		t.Error("range after ClearSelection")
	}
	if err := p.ExtendSelection(TextPosition{delta, 0}); !errors.Is(err, ErrNoSelection) {
		t.Error("ExtendSelection without a selection")
	}
}
