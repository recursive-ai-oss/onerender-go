package onerender

import "testing"

// shell builds html > head, body and returns the body.
func shell(tb testing.TB, b *Builder) BuildNode {
	tb.Helper()
	root, err := b.AddRoot("html")
	if err != nil {
		tb.Fatal(err)
	}
	var d Declaration
	d.Set("display", "block")
	b.SetDeclaration(root, d)
	head, _ := b.AddElement(root, "head")
	b.SetProperty(head, "display", "none")
	body, _ := b.AddElement(root, "body")
	b.SetProperty(body, "display", "block")
	b.SetProperty(body, "margin", "0")
	b.SetProperty(body, "font", "16px/20px Arial,sans-serif")
	return body
}

func TestBuilderBasic(t *testing.T) {
	b := NewBuilder(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	body := shell(t, b)
	div, _ := b.AddElement(body, "div")
	b.SetProperty(div, "display", "block")
	var d Declaration
	d.SetPx("width", 100)
	d.Set("height", "50px")
	d.Set("height", "bogus")
	if d.TrySet("width", "-5px") {
		t.Error("negative width accepted")
	}
	b.EditDeclaration(div, func(x *Declaration) {
		for k, v := range d.All() {
			x.Set(k, v)
		}
	})
	if _, err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	r, ok := b.Page().BoundingClientRect(b.NodeID(div))
	if !ok || r != (Rect{0, 0, 100, 50}) {
		t.Fatalf("div box %v %v", r, ok)
	}
	b.SetProperty(div, "width", "200px")
	b.Flush()
	r, _ = b.Page().BoundingClientRect(b.NodeID(div))
	if r.W != 200 {
		t.Fatalf("after edit %v", r)
	}
}

// A node can swap places with its descendant in one flush: the document
// never holds a node inside itself.
func TestBuilderMoveSwapsWithDescendant(t *testing.T) {
	b := NewBuilder(Options{Width: 200, Height: 200, Fonts: loadTestFonts(t)})
	body := shell(t, b)
	a, _ := b.AddElement(body, "div")
	c, _ := b.AddElement(a, "div")
	b.SetProperty(a, "display", "block")
	b.SetProperty(c, "display", "block")
	b.SetProperty(c, "height", "10px")
	if _, err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	// c is the first node the flush looks at, so its new child list is
	// built while it is still inside a
	if _, err := b.AddText(c, "x"); err != nil {
		t.Fatal(err)
	}
	if err := b.Move(c, body, BuildNode{}); err != nil {
		t.Fatal(err)
	}
	if err := b.Move(a, c, BuildNode{}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if got := b.Parent(a); got != c {
		t.Fatalf("a is under %v, want c", got)
	}
}
