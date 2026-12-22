package onerender

import "testing"

func execPage(t *testing.T) (*Page, NodeID) {
	t.Helper()
	p := newTestPage(t, `<body style="margin:8px;font:16px Liberation Sans"><div id=e contenteditable><p>one two three</p><p>four five six</p></div><p id=o>outside</p>`, 400, 200)
	e := byID(t, p, "e")
	p.Focus(e, FocusOptions{})
	return p, e
}

func execHTML(p *Page, id NodeID) string { return p.DOMNode(id).InnerHTML() }

// selectIn selects [from, to) of the text node of the n-th paragraph.
func selectIn(t *testing.T, p *Page, e NodeID, para, from, to int) {
	t.Helper()
	pn := kid(p, e, para)
	tx := kid(p, pn, 0)
	if p.SetSelection(TextPosition{tx, from}, TextPosition{tx, to}) != nil {
		t.Fatal("SetSelection refused")
	}
}

func TestExecCommandFormats(t *testing.T) {
	p, e := execPage(t)
	selectIn(t, p, e, 0, 0, 3)
	steps := []struct{ cmd, want string }{
		{"bold", "<p><b>one</b> two three</p><p>four five six</p>"},
		{"Bold", "<p>one two three</p><p>four five six</p>"},
		{"underline", "<p><u>one</u> two three</p><p>four five six</p>"},
		{"strikeThrough", "<p><u><strike>one</strike></u> two three</p><p>four five six</p>"},
		{"superscript", "<p><u><strike><sup>one</sup></strike></u> two three</p><p>four five six</p>"},
		{"subscript", "<p><u><strike><sub>one</sub></strike></u> two three</p><p>four five six</p>"},
		{"subscript", "<p><u><strike>one</strike></u> two three</p><p>four five six</p>"},
	}
	for _, s := range steps {
		if !p.ExecCommand(s.cmd, "") {
			t.Fatalf("%s refused", s.cmd)
		}
		if got := execHTML(p, e); got != s.want {
			t.Fatalf("%s: %s, want %s", s.cmd, got, s.want)
		}
	}
	if p.ExecCommand("noSuchCommand", "") || p.QueryCommandEnabled("noSuchCommand") {
		t.Fatal("an unknown command ran")
	}
}

func TestExecCommandHistoryCoalescesTyping(t *testing.T) {
	p, e := execPage(t)
	if p.CanUndo() || p.ExecCommand("undo", "") {
		t.Fatal("undo with an empty history")
	}
	selectIn(t, p, e, 0, 0, 3)
	p.ExecCommand("bold", "")
	p.ExecCommand("insertText", "XY")
	if !p.CanUndo() || p.CanRedo() {
		t.Fatal("history flags after two edits")
	}
	if !p.ExecCommand("undo", "") || execHTML(p, e) != "<p><b>one</b> two three</p><p>four five six</p>" {
		t.Fatalf("undo of the typing: %s", execHTML(p, e))
	}
	if !p.CanRedo() {
		t.Fatal("no redo after undo")
	}
	p.ExecCommand("redo", "")
	selectIn(t, p, e, 1, 5, 5)
	before := execHTML(p, e)
	for _, c := range []string{"insertParagraph", "insertLineBreak", "forwardDelete"} {
		if !p.ExecCommand(c, "") {
			t.Fatalf("%s refused", c)
		}
	}
	if execHTML(p, e) == before {
		t.Fatal("the typing commands changed nothing")
	}
	p.ExecCommand("undo", "")
	if got := execHTML(p, e); got != before {
		t.Fatalf("one undo of the three typing commands left %s, want %s", got, before)
	}
}

func TestQueryCommandState(t *testing.T) {
	p, e := execPage(t)
	selectIn(t, p, e, 0, 0, 3)
	if p.QueryCommandState("bold") {
		t.Fatal("bold before formatting")
	}
	p.ExecCommand("bold", "")
	if !p.QueryCommandState("bold") || p.QueryCommandState("italic") || !p.QueryCommandEnabled("bold") {
		t.Fatal("state after bold")
	}
}

func TestDesignMode(t *testing.T) {
	p := newTestPage(t, `<body><p id=a>text</p><p id=i contenteditable=false>island</p><div id=h contenteditable>host</div>`, 300, 200)
	a, i, h := byID(t, p, "a"), byID(t, p, "i"), byID(t, p, "h")
	if p.Editable(a) || p.Editable(i) || p.EditingHost(h) != h {
		t.Fatal("hosts before designMode")
	}
	p.SetDesignMode(true)
	root := p.Tree().Root()
	for _, n := range []NodeID{a, i, h} {
		if !p.Editable(n) || p.EditingHost(n) != root {
			t.Fatalf("node %d under designMode: editable %v host %d, want the root %d", n, p.Editable(n), p.EditingHost(n), root)
		}
	}
	p.SetDesignMode(false)
	if p.Editable(a) || p.EditingHost(h) != h || p.DesignMode() {
		t.Fatal("hosts after designMode")
	}
}

func TestSelectionContainsNode(t *testing.T) {
	p := newTestPage(t, `<body><p id=a>hello <b id=b>bold</b> world</p><p id=c>second</p><p id=d>third</p>`, 300, 200)
	a, b, c, d := byID(t, p, "a"), byID(t, p, "b"), byID(t, p, "c"), byID(t, p, "d")
	atext := kid(p, a, 0)
	ctext := kid(p, c, 0)
	if p.SelectionContainsNode(a, true) {
		t.Fatal("contained without a selection")
	}
	if p.SelectBetween(TextPosition{atext, 3}, TextPosition{ctext, 4}) != nil {
		t.Fatal("SelectBetween refused")
	}
	cases := []struct {
		name    string
		id      NodeID
		partial bool
		want    bool
	}{
		{"a whole", a, false, false},
		{"a partial", a, true, true},
		{"b whole", b, false, true},
		{"first text whole (selected from its middle)", atext, false, true},
		{"c whole", c, false, false},
		{"c partial", c, true, true},
		{"d whole", d, false, false},
		{"d partial", d, true, false},
	}
	for _, k := range cases {
		if got := p.SelectionContainsNode(k.id, k.partial); got != k.want {
			t.Errorf("%s: %v, want %v", k.name, got, k.want)
		}
	}
}

// kid is the n-th child of a node.
func kid(p *Page, id NodeID, n int) NodeID {
	i := 0
	for c := range p.Tree().Children(id) {
		if i == n {
			return c
		}
		i++
	}
	return NoNode
}
