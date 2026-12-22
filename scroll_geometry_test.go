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
// moved up by dy. The root element is left out: its rectangle does not yet
// move with the viewport.
func dumpBounds(p *Page, dy float64) string {
	var sb strings.Builder
	for i := range p.tree.nodes {
		if id := NodeID(i); id != p.tree.root && p.tree.Kind(id) == NodeElement {
			if r, ok := p.BoundingClientRect(id); ok {
				r.Y -= dy
				fmt.Fprintf(&sb, "<%s> %.3f %.3f %.3f %.3f\n", p.tree.Tag(id), r.X, r.Y, r.W, r.H)
			}
		}
	}
	return sb.String()
}
