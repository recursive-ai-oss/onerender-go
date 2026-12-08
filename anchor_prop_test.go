package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Incremental updates of a page with anchored boxes must equal a full
// recompute: moving or resizing an anchor, a containing block or the viewport
// moves every box placed against it.
func TestAnchorIncrementalEqualsFull(t *testing.T) {
	if testing.Short() {
		t.Skip("property test")
	}
	areas := []string{"top center", "bottom span-all", "left", "right center", "span-top", "x-start y-end", "none"}
	tries := []string{"none", "flip-block", "flip-inline, flip-start", "--f"}
	for seed := int64(1); seed <= 30; seed++ {
		rng := rand.New(rand.NewSource(seed))
		var sb strings.Builder
		sb.WriteString(`<style>body{margin:0;font:16px/1 Ahem}#cb{position:relative;width:300px;height:200px}.a{position:absolute;width:30px;height:20px}
@position-try --f{top:anchor(bottom);bottom:auto;left:anchor(left)}</style><div id=cb>`)
		n := 4
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&sb, `<div id=a%d class=a style="anchor-name:--a%d;left:%dpx;top:%dpx"></div>`, i, i, rng.Intn(250), rng.Intn(150))
			fmt.Fprintf(&sb, `<div id=t%d style="position:absolute;position-anchor:--a%d;width:%dpx;height:%dpx;position-area:%s;position-try-fallbacks:%s;`, i, i, 10+rng.Intn(60), 10+rng.Intn(60), areas[rng.Intn(len(areas))], tries[rng.Intn(len(tries))])
			if rng.Intn(2) == 0 {
				fmt.Fprintf(&sb, `left:anchor(--a%d right, 3px);top:anchor(bottom, 4px);`, 1+rng.Intn(n))
			}
			sb.WriteString(`"></div>`)
		}
		sb.WriteString(`</div>`)
		doc := parseHTML(t, sb.String())
		p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		for step := 0; step < 10; step++ {
			var edit string
			if rng.Intn(5) == 0 {
				w := float64(250 + rng.Intn(300))
				p.SetViewport(w, 300)
				edit = fmt.Sprintf("viewport %v", w)
			} else {
				var id, style string
				if rng.Intn(3) == 0 {
					id = fmt.Sprintf("t%d", 1+rng.Intn(n))
					style = fmt.Sprintf("position:absolute;position-anchor:--a%d;width:%dpx;height:%dpx;position-area:%s;position-try-fallbacks:%s", 1+rng.Intn(n), 10+rng.Intn(60), 10+rng.Intn(60), areas[rng.Intn(len(areas))], tries[rng.Intn(len(tries))])
				} else {
					i := 1 + rng.Intn(n)
					id = fmt.Sprintf("a%d", i)
					style = fmt.Sprintf("anchor-name:--a%d;left:%dpx;top:%dpx;width:%dpx", i, rng.Intn(250), rng.Intn(150), 10+rng.Intn(80))
				}
				ed := doc.Edit()
				if err := ed.SetAttribute(p.DOMNode(byID(t, p, id)), "style", style); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
				edit = id + " " + style
			}
			p.Layout()
			fresh := NewPage(Options{Width: p.opts.Width, Height: 300, Fonts: loadTestFonts(t)})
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
