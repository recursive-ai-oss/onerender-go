package onerender

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// hitFullScan answers ElementsFromPoint the slow way: it builds the hit items
// of the whole page for this one query and walks them from the top.
func hitFullScan(p *Page, x, y float64) []NodeID {
	p.Layout()
	if p.root == nil || x < 0 || y < 0 || math.Round(x) >= p.opts.Width || math.Round(y) >= p.opts.Height {
		return nil
	}
	w := &hitWalk{pool: &hitPool{}, p: p}
	w.buildContext(p.root, 0, 0, identityAffine, nil, &w.list.items, nil)
	var out []NodeID
	seen := map[NodeID]bool{}
	for i := len(w.list.items) - 1; i >= 0; i-- {
		it := &w.list.items[i]
		if it.skip || it.node == NoNode || seen[it.node] || !w.hits(it, x, y) || p.Inert(it.node) {
			continue
		}
		seen[it.node] = true
		out = append(out, it.node)
	}
	if root := p.tree.root; root != NoNode && !seen[root] {
		out = append(out, root)
	}
	return out
}

var hitPieces = []string{
	"position:absolute;left:%dpx;top:%dpx;width:%dpx;height:%dpx",
	"position:relative;left:%dpx;top:%dpx;width:%dpx;height:%dpx",
	"transform:rotate(%ddeg);width:%[3]dpx;height:%[4]dpx",
	"transform:translate(%dpx,%dpx) scale(1.%d);width:%[3]dpx;height:%[4]dpx",
	"overflow:auto;height:%[4]dpx;width:%[3]dpx",
	"pointer-events:none;width:%[3]dpx;height:%[4]dpx",
	"visibility:hidden;height:%[4]dpx",
	"border-radius:50%%;width:%[3]dpx;height:%[4]dpx;background:#ccc",
	"float:left;width:%[3]dpx;height:%[4]dpx",
	"display:inline-block;width:%[3]dpx;height:%[4]dpx",
	"position:sticky;top:%dpx;height:%[4]dpx",
	"position:fixed;left:%dpx;top:%dpx;width:%dpx;height:%dpx",
	"position:absolute;z-index:%[1]d;left:%[2]dpx;top:%[1]dpx;width:%[3]dpx;height:%[4]dpx",
	"opacity:.5;margin:%dpx;padding:%dpx",
	"clip-path:circle(%[3]dpx at 20px 20px);width:%[3]dpx;height:%[4]dpx",
	"height:%[4]dpx",
	"overflow:hidden;height:%[4]dpx;width:%[3]dpx",
	"overflow:hidden;position:relative;margin-top:-%[1]dpx;height:%[4]dpx",
	"overflow:hidden;margin-left:%[2]dpx;height:%[1]dpx;border-radius:%[2]dpx",
	"overflow-x:hidden;height:%[4]dpx;width:%[3]dpx",
	"overflow:clip;overflow-clip-margin:%[1]dpx;height:%[4]dpx;width:%[3]dpx",
}

func hitStyle(r *rand.Rand) string {
	var parts []string
	for k := r.Intn(3) + 1; k > 0; k-- {
		parts = append(parts, fmt.Sprintf(hitPieces[r.Intn(len(hitPieces))], r.Intn(120), r.Intn(120), 20+r.Intn(160), 20+r.Intn(160)))
	}
	return strings.Join(parts, ";")
}

// TestHitIndexEqualsFullScan changes random pages the ways a page changes
// (scrolling, restyling, transforms, resizing, hovering) and checks after each
// change that the kept hit items answer at random points as a scan of the
// whole page does.
func TestHitIndexEqualsFullScan(t *testing.T) {
	seeds := 80
	if testing.Short() {
		seeds = 30
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(seed)))
		var sb strings.Builder
		sb.WriteString(`<body style="margin:8px">`)
		n := 0
		var gen func(depth int)
		gen = func(depth int) {
			for k := r.Intn(3) + 1; k > 0; k-- {
				n++
				fmt.Fprintf(&sb, `<div id=e%d style="%s">`, n, hitStyle(r))
				if depth > 0 && r.Intn(3) != 0 {
					gen(depth - 1)
				} else {
					fmt.Fprintf(&sb, `text %d <span>inline</span><div style="height:300px">tall</div>`, n)
				}
				sb.WriteString(`</div>`)
			}
		}
		gen(3)
		src := sb.String()
		p := newTestPage(t, src, 400, 300)
		check := func(step int, what string) {
			t.Helper()
			for range 25 {
				x, y := float64(r.Intn(420)-10), float64(r.Intn(320)-10)
				got, want := p.ElementsFromPoint(x, y), hitFullScan(p, x, y)
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("seed %d step %d (%s) at (%v, %v): kept items give %v, a full scan %v", seed, step, what, x, y, got, want)
				}
				if f := p.ElementFromPoint(x, y); len(want) > 0 && x >= 0 && y >= 0 && math.Round(x) < 400 && math.Round(y) < 300 && f != want[0] {
					t.Fatalf("seed %d step %d (%s) at (%v, %v): ElementFromPoint %v, a full scan %v", seed, step, what, x, y, f, want[0])
				}
			}
		}
		check(-1, "load")
		doc := p.doc
		for step := range 14 {
			var what string
			switch r.Intn(5) {
			case 0:
				id := byID(t, p, fmt.Sprintf("e%d", 1+r.Intn(n)))
				p.ScrollTo(id, float64(r.Intn(80)), float64(r.Intn(200)))
				p.ScrollTo(p.tree.root, 0, float64(r.Intn(200)))
				what = "scroll"
			case 1, 2:
				id := fmt.Sprintf("e%d", 1+r.Intn(n))
				style := hitStyle(r)
				ed := doc.Edit()
				if err := ed.SetAttribute(p.DOMNode(byID(t, p, id)), "style", style); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
				what = id + " " + style
			case 3:
				p.SetViewport(float64(250+r.Intn(300)), float64(200+r.Intn(200)))
				what = "viewport"
			case 4:
				p.Pointer(PointerInput{Action: PointerMove, X: float64(r.Intn(300)), Y: float64(r.Intn(250))})
				what = "pointer"
			}
			p.Layout()
			check(step, what)
		}
	}
}

// TestHitIndexSeesTransformPatch pins that a box whose transform is swapped in
// place, with no new layout of its neighbours, moves for hit testing at once.
func TestHitIndexSeesTransformPatch(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="transform:translate(0px,0px);width:50px;height:50px"></div><div style="height:900px"></div>`, 200, 200)
	a := byID(t, p, "a")
	if got := p.ElementFromPoint(10, 10); got != a {
		t.Fatalf("before: %v, want the box", got)
	}
	doc := p.doc
	ed := doc.Edit()
	if err := ed.SetAttribute(p.DOMNode(a), "style", "transform:translate(100px,100px);width:50px;height:50px"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	if got := p.ElementFromPoint(10, 10); got == a {
		t.Fatal("the box still answers at its old place")
	}
	if got := p.ElementFromPoint(120, 120); got != a {
		t.Fatalf("at the new place: %v, want the box", got)
	}
}

// TestHitIndexTopLayerOrder shows and hides overlapping popovers and modal
// dialogs in random order and checks that the kept hit items stack them as a
// scan of the whole page does: the top layer above every stacking context, in
// the order its elements entered it.
func TestHitIndexTopLayerOrder(t *testing.T) {
	const src = `<style>body{margin:0}.t{position:fixed;margin:0;padding:0;border:0;width:120px;height:120px}
#a{left:10px;top:10px;z-index:5}#b{left:60px;top:40px}#c{left:30px;top:70px}#d{left:90px;top:10px}
#z{position:absolute;left:0;top:0;width:300px;height:200px;z-index:99}</style>
<div id=z>z</div><button id=btn>btn</button>
<div id=a class=t popover=manual>a</div><div id=b class=t popover=manual>b</div>
<dialog id=c class=t>c</dialog><dialog id=d class=t>d</dialog>`
	ids := []string{"a", "b", "c", "d"}
	seeds := 30
	if testing.Short() {
		seeds = 10
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(seed)))
		p := newTestPage(t, src, 300, 200)
		for step := range 12 {
			id := byID(t, p, ids[r.Intn(len(ids))])
			isDialog := p.tree.Tag(id) == "dialog"
			switch {
			case isDialog && r.Intn(3) == 0:
				p.CloseDialog(id, "", false)
			case isDialog:
				_ = p.ShowModal(id)
			case p.InTopLayer(id):
				_ = p.HidePopover(id)
			default:
				_ = p.ShowPopover(id)
			}
			p.Layout()
			for range 30 {
				x, y := float64(r.Intn(300)), float64(r.Intn(200))
				got, want := p.ElementsFromPoint(x, y), hitFullScan(p, x, y)
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("seed %d step %d at (%v, %v): kept items give %v, a full scan %v", seed, step, x, y, got, want)
				}
			}
		}
	}
}
