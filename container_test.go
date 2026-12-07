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

// A size container sizes without its content (size containment), so a unit
// that measures it settles on the box's own size; and it is not a containing
// block for absolutely positioned descendants (no layout containment).
func TestSizeContainerIgnoresContentAndKeepsContainingBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:flex;flex-direction:column;width:100px">
<div id=c style="aspect-ratio:1;container-type:size"><div id=i style="width:100%;height:100cqh"></div></div></div>
<div style="position:relative;width:100px;height:100px"><div style="container-type:inline-size;height:0">
<div id=a style="position:absolute;inset:0"></div></div></div>`, 800, 600)
	wantRect(t, p, "c", 0, 0, 100, 100)
	wantRect(t, p, "i", 0, 0, 100, 100)
	wantRect(t, p, "a", 0, 100, 100, 100)
}
