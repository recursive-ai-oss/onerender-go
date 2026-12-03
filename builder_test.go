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
	if err := b.Flush(); err != nil {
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
