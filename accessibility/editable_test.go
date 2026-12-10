package accessibility_test

import (
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

func TestEditableAndCaretFacts(t *testing.T) {
	f, p := facts(t, `<body><div id=h contenteditable><p id=a>abc<span id=i contenteditable=false>x</span></p></div><p id=o>out</p>`, nil)
	for id, want := range map[string][2]bool{"h": {true, true}, "a": {true, false}, "i": {false, false}, "o": {false, false}} {
		n := byID(t, f, p, id)
		if n.Editable != want[0] || n.EditingHost != want[1] {
			t.Errorf("#%s editable=%v host=%v, want %v", id, n.Editable, n.EditingHost, want)
		}
	}
	if !p.Focus(byIDNode(t, p, "h"), onerender.FocusOptions{FromKeyboard: true}) {
		t.Fatal("no focus")
	}
	p.KeyDown(onerender.KeyInput{Key: "ArrowRight"})
	f2, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range f2.Nodes {
		if n.HasCaret {
			found = true
			if n.Kind != accessibility.KindText || n.Text != "abc" || n.CaretOffset != 1 || n.HasSelectionAnchor {
				t.Errorf("caret on %+v", n)
			}
		}
	}
	if !found {
		t.Fatal("no node reports the caret")
	}
}

func byIDNode(t testing.TB, p *onerender.Page, id string) onerender.NodeID {
	t.Helper()
	for n := onerender.NodeID(1); int(n) < p.Tree().Len(); n++ {
		if v, ok := p.Tree().Attr(n, "id"); ok && v == id {
			return n
		}
	}
	t.Fatalf("no #%s", id)
	return onerender.NoNode
}
