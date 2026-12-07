package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

const cqPage = `<style>body { margin: 0 }
.box { container-type: inline-size; width: 50%; }
.item { background: red; height: 10px; }
@container (min-width: 300px) { .item { height: 40px; } }
.u { width: 50cqw; height: 5px; }
</style><div class="box"><div class="item"></div><div class="u"></div></div>`

func cqPageAt(t *testing.T, w float64) (*Page, NodeID, NodeID) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(cqPage))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: w, Height: 600})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p, firstByClass(p, "item"), firstByClass(p, "u")
}

func firstByClass(p *Page, c string) NodeID {
	for id := NodeID(0); int(id) < len(p.tree.nodes); id++ {
		if p.tree.Kind(id) == NodeElement && attrOf(p, id, "class") == c {
			return id
		}
	}
	return NoNode
}

func TestContainerQueryAndUnitsFollowLayout(t *testing.T) {
	p, item, u := cqPageAt(t, 800) // container 400px wide
	if r, _ := p.BoundingClientRect(item); r.H != 40 {
		t.Fatalf("item height at 400px container = %v, want 40", r.H)
	}
	if r, _ := p.BoundingClientRect(u); r.W != 200 {
		t.Fatalf("50cqw = %v, want 200", r.W)
	}
	p.SetViewport(400, 600) // container 200px wide
	p.Layout()
	if r, _ := p.BoundingClientRect(item); r.H != 10 {
		t.Fatalf("item height at 200px container = %v, want 10", r.H)
	}
	if r, _ := p.BoundingClientRect(u); r.W != 100 {
		t.Fatalf("50cqw = %v, want 100", r.W)
	}
}

func attrOf(p *Page, id NodeID, name string) string { v, _ := p.tree.Attr(id, name); return v }
