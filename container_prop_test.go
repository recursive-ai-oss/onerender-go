package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Incremental updates under container queries must equal a full recompute of
// the same document: nested containers of both types, rules that change
// sizes, container units, and edits to widths and the viewport.
func TestContainerQueriesIncrementalEqualsFull(t *testing.T) {
	if testing.Short() {
		t.Skip("property test")
	}
	const css = `<style>body{margin:0}
.c{container-type:inline-size;border:2px solid;padding:3px}
.s{container-type:size;height:90px}
.i{height:10px;background:#888}
.u{width:30cqw;height:4px}
@container (min-width: 120px){ .i{height:25px} .c{padding:9px} }
@container (min-width: 250px){ .i{height:40px} .u{width:10cqw} }
@container (max-width: 60px){ .i{display:none} }
@container (min-height: 50px){ .u{height:12px} }
</style>`
	for seed := int64(1); seed <= 40; seed++ {
		rng := rand.New(rand.NewSource(seed))
		var sb strings.Builder
		sb.WriteString(css)
		var gen func(depth int)
		n := 0
		gen = func(depth int) {
			for k := 0; k < 1+rng.Intn(3); k++ {
				n++
				cls := []string{"c", "s", "c", ""}[rng.Intn(4)]
				fmt.Fprintf(&sb, `<div id=d%d class="%s" style="width:%dpx">`, n, cls, 40+rng.Intn(300))
				sb.WriteString(`<div class=i></div><div class=u></div>`)
				if depth < 3 {
					gen(depth + 1)
				}
				sb.WriteString(`</div>`)
			}
		}
		gen(0)
		doc := parseHTML(t, sb.String())
		p := NewPage(Options{Width: 600, Height: 400, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		for step := 0; step < 12; step++ {
			var edit string
			if rng.Intn(4) == 0 {
				w := float64(200 + rng.Intn(700))
				p.SetViewport(w, 400)
				edit = fmt.Sprintf("viewport %v", w)
			} else {
				id := fmt.Sprintf("d%d", 1+rng.Intn(n))
				ed := doc.Edit()
				node := p.DOMNode(byID(t, p, id))
				w := 30 + rng.Intn(400)
				if err := ed.SetAttribute(node, "style", fmt.Sprintf("width:%dpx", w)); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
				edit = fmt.Sprintf("%s width %d", id, w)
			}
			p.Layout()
			fresh := NewPage(Options{Width: p.opts.Width, Height: 400, Fonts: loadTestFonts(t)})
			if err := fresh.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			fresh.Layout()
			if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
				t.Fatalf("seed %d step %d (%s): incremental layout differs from a full one\nincremental:\n%.1500s\nfull:\n%.1500s", seed, step, edit, a, b)
			}
		}
	}
}
