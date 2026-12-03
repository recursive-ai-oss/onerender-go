package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

func TestUpdateKeepsStyledNodesAndSyncsAttributes(t *testing.T) {
	doc := parseHTML(t, `<body><div id=a class=x>one</div><div id=b>two</div></body>`)
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	a, b := byID(t, p, "a"), byID(t, p, "b")

	ed := doc.Edit()
	el := doc.DocumentElement().LastChild().FirstChild()
	_ = ed.SetAttribute(el, "class", "y")
	_ = ed.SetAttribute(el, "title", "hello")
	_ = ed.RemoveAttribute(el, "id")
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	// The node is the same styled node, with its attributes brought along.
	if p.NodeOf(cs.New.NodeAt(el.Index())) != a {
		t.Error("the styled node of an edited element changed")
	}
	if v, _ := p.Tree().Attr(a, "class"); v != "y" {
		t.Errorf("class = %q, want y", v)
	}
	if v, _ := p.Tree().Attr(a, "title"); v != "hello" {
		t.Errorf("title = %q, want hello", v)
	}
	if _, ok := p.Tree().Attr(a, "id"); ok {
		t.Error("removed attribute is still there")
	}
	if p.NodeOf(cs.New.NodeAt(doc.DocumentElement().LastChild().LastChild().Index())) != b {
		t.Error("an untouched sibling got a new styled node")
	}
}

func TestUpdateFreesRemovedNodes(t *testing.T) {
	doc := parseHTML(t, `<body><div id=a><p>x</p><p>y</p></div></body>`)
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	_ = p.LoadDocument(doc)
	p.Layout()
	before := p.Tree().Len()
	for i := 0; i < 20; i++ {
		a := p.DOMNode(byID(t, p, "a"))
		ed := doc.Edit()
		_ = ed.AppendHTML(a, "<p>z</p>")
		cs := ed.Commit()
		doc = cs.New
		_, _ = p.Update(doc, cs)
		ed = doc.Edit()
		_ = ed.Remove(doc.NodeAt(p.DOMNode(byID(t, p, "a")).Index()).LastChild())
		cs = ed.Commit()
		doc = cs.New
		_, _ = p.Update(doc, cs)
		p.Layout()
	}
	// Removed nodes are released for reuse, so the tree does not grow.
	if after := p.Tree().Len(); after > before+8 {
		t.Errorf("tree grew from %d to %d slots over 20 insert/remove rounds", before, after)
	}
}

func TestUpdateEquivalentToLoad(t *testing.T) {
	// A change set that does not start at the loaded document loads afresh.
	doc := parseHTML(t, `<body><p id=a>x</p></body>`)
	other := parseHTML(t, `<body><p id=a>y</p></body>`)
	ed := other.Edit()
	_ = ed.AppendHTML(other.DocumentElement().LastChild(), "<p>z</p>")
	cs := ed.Commit()
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	_ = p.LoadDocument(doc)
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	full := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	_ = full.LoadDocument(cs.New)
	full.Layout()
	if a, b := dumpGeometry(p), dumpGeometry(full); a != b {
		t.Error(firstDiff(a, b))
	}
}

func TestPresentationalAttributeEditRestyles(t *testing.T) {
	// A cellpadding edit changes the cells' typed style, not their computed style.
	src := `<body><table id=t cellpadding=2><tr><td id=c>x</td></tr></table></body>`
	set := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, []int{1, 0}), "cellpadding", "20")
	}
	if diff := editDiff(t, src, set); diff != "" {
		t.Fatal(diff)
	}
}

func TestSetViewportRestylesViewportUnits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="height:50vh"></div></body>`, 300, 200)
	wantRect(t, p, "a", 0, 0, 300, 100)
	p.SetViewport(500, 400)
	p.Layout()
	wantRect(t, p, "a", 0, 0, 500, 200)
}

func TestStyleSheetEditEqualsFull(t *testing.T) {
	src := `<style>p{margin:0}</style><body><p>one two three</p><p class=x>four</p></body>`
	edit := func(ed *onehtml.Editor, d *onehtml.Document) {
		var tx onehtml.Node
		for n := range d.DocumentElement().Descendants() {
			if n.Kind() == onehtml.TextNode && n.Parent().Is("style") {
				tx = n
			}
		}
		_ = ed.ReplaceText(tx, `p{margin:9px;font-size:24px}.x{border:2px solid}`)
	}
	if diff := editDiff(t, src, edit); diff != "" {
		t.Fatal(diff)
	}
}

func TestViewportChangeThenEditIntroducingViewportUnits(t *testing.T) {
	// A resize with nothing viewport-dependent skips the cascade; a later edit
	// that adds a vh unit must see the current viewport, not the old one.
	doc := parseHTML(t, `<body style="margin:0"><div id=a style="height:10px"></div></body>`)
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	_ = p.LoadDocument(doc)
	p.Layout()
	p.SetViewport(500, 400)
	ed := doc.Edit()
	_ = ed.SetAttribute(doc.DocumentElement().LastChild().FirstChild(), "style", "height:50vh")
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	wantRect(t, p, "a", 0, 0, 500, 200)
}

func TestHasViewportUnit(t *testing.T) {
	for s, want := range map[string]bool{"50vh": true, "calc(100% - 2vw)": true, "3.5svh": true, "10VMIN": true, "10px": false, "visible": false, "1 vh": false, "": false} {
		if got := hasViewportUnit(s); got != want {
			t.Errorf("hasViewportUnit(%q) = %v", s, got)
		}
	}
}
