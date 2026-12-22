package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// After content is mounted and the viewport resized, scrolling the page moves
// the rectangle of every element by the offset. A flex item is laid out twice,
// to measure and to place it, and the fragments reused between the two must
// still lead up to the scrolled page. A page loaded afresh lays out the same
// way, so the reference is the unscrolled rectangles, not a fresh page.
func TestScrolledRectsAfterMount(t *testing.T) {
	fonts := loadTestFonts(t)
	const column = `display:flex;flex-direction:column`
	shell := `<!doctype html><body style="margin:0"><div style="` + column + `"><main style="` + column + `"></main></div><div style="height:900px"></div>`
	for _, c := range []struct {
		name, content string
		width         float64
	}{
		{"sibling of a flex item", `<div><span style="padding:8px">words</span><div style="padding:8px"><span><button>open</button></span></div></div>`, 269},
		{"block in a blockified span", `<span style="width:200px"><div style="padding:8px"><button>go</button></div></span>`, 419},
		{"inline in a flex span", `<span><span style="display:flex"><span><button>open</button></span></span></span>`, 183},
		{"inline in a positioned anchor", `<span><span style="position:relative;display:flex"><span><button>open</button></span></span></span>`, 183},
	} {
		doc := parseHTML(t, shell)
		p := NewPage(Options{Width: 800, Height: 300, Fonts: fonts})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		ed := doc.Edit()
		for n := range scanNodes(doc.DocumentElement()) {
			if n.Is("main") {
				if err := ed.SetInnerHTML(n, c.content); err != nil {
					t.Fatal(err)
				}
			}
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		p.Resize(c.width, 200, 1)
		want := dumpBounds(p, 30)
		p.SetScroll(0, 30)
		if got := dumpBounds(p, 0); got != want {
			t.Errorf("%s: rectangles did not move with the scroll\n%s", c.name, firstDiff(got, want))
		}
	}
}

// dumpBounds lists the bounding rectangle of every element, in node order,
// moved up by dy.
func dumpBounds(p *Page, dy float64) string {
	var sb strings.Builder
	for i := range p.tree.nodes {
		if id := NodeID(i); p.tree.Kind(id) == NodeElement {
			if r, ok := p.BoundingClientRect(id); ok {
				r.Y -= dy
				fmt.Fprintf(&sb, "<%s> %.3f %.3f %.3f %.3f\n", p.tree.Tag(id), r.X, r.Y, r.W, r.H)
			}
		}
	}
	return sb.String()
}

// The root element's rectangle moves with the viewport, so scrolling it into
// view goes back to the top; a scrolling element's own rectangle stays.
func TestRootRectMovesWithViewportScroll(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><div id=s style="height:50px;overflow:auto"><div style="height:200px"></div></div><div style="height:900px"></div>`, 400, 300)
	root, s := p.tree.root, byID(t, p, "s")
	p.SetScroll(0, 30)
	p.ScrollTo(s, 0, 40)
	for _, c := range []struct {
		name string
		id   NodeID
		y    float64
	}{{"root", root, -30}, {"scroller", s, -30}} {
		if r, ok := p.BoundingClientRect(c.id); !ok || r.Y != c.y {
			t.Errorf("%s: BoundingClientRect = %v %v, want y %v", c.name, r, ok, c.y)
		}
		if rs := p.Rects(c.id); len(rs) != 1 || rs[0].Y != c.y {
			t.Errorf("%s: Rects = %v, want y %v", c.name, rs, c.y)
		}
	}
	p.ScrollIntoView(root)
	if _, y := p.ScrollOffset(root); y != 0 {
		t.Errorf("scroll after ScrollIntoView(root) = %v, want 0", y)
	}
}
