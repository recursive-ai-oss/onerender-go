package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const layerPropCSS = `<style>body{margin:0;font:16px/20px Liberation Sans}
#a,#b{position:absolute;box-sizing:border-box;overflow:auto;resize:both;border:1px solid #888;width:120px;height:70px}
#a{left:10px;top:10px}#b{left:200px;top:10px}#t{position:absolute;left:10px;top:150px;margin:0}
dialog{margin:0;padding:0;border:0;width:120px;height:50px;left:100px;top:200px}
[popover]{margin:0;padding:0;border:0;width:100px;height:40px;position:fixed;left:250px;top:150px;background:#ccc}
%s</style>`

const layerPropBody = `<div id=a>foo bar foo baz foo bar foo baz foo bar foo</div><textarea id=b>foo
bar foo</textarea><p id=t>foo bar foo</p><dialog id=d open><button id=x>x</button></dialog><div id=po popover>pop foo</div>`

var layerPropIDs = []string{"a", "b", "t", "d", "x", "po"}

// Resizing boxes, showing and hiding popovers and a modal dialog, and
// searching, step by step, give the geometry and the display list a page
// built in the final state gives.
func TestTopLayerResizeFindEqualsFreshPage(t *testing.T) {
	seeds := 40
	if testing.Short() {
		seeds = 8
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		p := newTestPage(t, fmt.Sprintf(layerPropCSS, "")+layerPropBody, 400, 300)
		query := ""
		pointerUsed := false
		for step := 0; step < 14; step++ {
			var what string
			switch r.Intn(7) {
			case 0, 1:
				id := []string{"a", "b"}[r.Intn(2)]
				rc := rectOf(t, p, id)
				x, y := rc.X+rc.W-5, rc.Y+rc.H-5
				dx, dy := float64(r.Intn(120)-60), float64(r.Intn(100)-50)
				what = fmt.Sprintf("drag %s by %v,%v", id, dx, dy)
				if !p.IsOverResizeHandle(x, y) {
					// covered by another box, or inert: the press would select text
					what += " (not on a handle)"
					break
				}
				pointerUsed = true
				p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerMove, X: x + dx, Y: y + dy})
				p.Pointer(PointerInput{Action: PointerUp, X: x + dx, Y: y + dy})
				if query != "" {
					// a press clears the selection the active match made
					p.FindText(query, FindOptions{})
				}
			case 2:
				what = "toggle popover"
				_, _ = p.TogglePopover(byID(t, p, "po"))
			case 3:
				d := byID(t, p, "d")
				if p.InTopLayer(d) {
					what = "close modal"
					p.CloseModal(d)
				} else {
					what = "show modal"
					_ = p.ShowModal(d)
				}
			case 4, 5:
				query = []string{"foo", "o b", "baz", "zzz"}[r.Intn(4)]
				what = "find " + query
				p.ClearSelection() // an earlier match's selection stays when a search finds nothing
				p.FindText(query, FindOptions{})
			case 6:
				what = "clear find"
				query = ""
				p.ClearFind()
				p.ClearSelection() // the active match's selection outlives the search
			}
			p.Frame()
			p.Layout()
			// the page built in the state the steps reached
			var css string
			for _, id := range []string{"a", "b"} {
				rc := rectOf(t, p, id)
				css += fmt.Sprintf("#%s{width:%vpx;height:%vpx}", id, rc.W, rc.H)
			}
			body := layerPropBody
			if !p.hasAttr(byID(t, p, "d"), "open") {
				// closing removed the attribute
				body = strings.Replace(body, "<dialog id=d open>", "<dialog id=d>", 1)
			}
			f := newTestPage(t, fmt.Sprintf(layerPropCSS, css)+body, 400, 300)
			if pointerUsed {
				// after a pointer press a script's focus shows no focus ring, so
				// the fresh page has seen a press too, on empty ground
				f.Pointer(PointerInput{Action: PointerDown, X: 395, Y: 295})
				f.Pointer(PointerInput{Action: PointerUp, X: 395, Y: 295})
			}
			for _, e := range p.TopLayer() {
				id := byID(t, f, nodeIDAttr(p, e))
				if p.Tree().Tag(e) == "dialog" {
					_ = f.ShowModal(id)
				} else {
					_ = f.ShowPopover(id)
				}
			}
			if query != "" {
				f.FindText(query, FindOptions{})
			}
			f.Frame()
			f.Layout()
			for _, id := range layerPropIDs {
				a, aok := p.BoundingClientRect(byID(t, p, id))
				b, bok := f.BoundingClientRect(byID(t, f, id))
				if aok != bok || a != b {
					t.Fatalf("seed %d step %d (%s): %s is %v, a fresh page has %v", seed, step, what, id, a, b)
				}
			}
			scrolled := false
			for _, id := range []string{"a", "b"} {
				if x, y := p.ScrollOffset(byID(t, p, id)); x != 0 || y != 0 {
					scrolled = true // a search scrolled a box; a fresh page is not scrolled
				}
			}
			if scrolled {
				continue
			}
			if la, lb := paintList(t, p), paintList(t, f); !sameItems(la, lb) {
				t.Logf("query %q: %d matches, a fresh page has %d; active %d and %d", query, p.FindCount(), f.FindCount(), p.FindActive(), f.FindActive())
				for i := 0; i < max(la.Len(), lb.Len()); i++ {
					var x, y string
					if i < la.Len() {
						x = fmt.Sprintf("%d %v", la.Item(i).Kind, la.Item(i).Rect)
					}
					if i < lb.Len() {
						y = fmt.Sprintf("%d %v", lb.Item(i).Kind, lb.Item(i).Rect)
					}
					if x != y {
						if i < 8 {
							t.Logf("item %d: %s | %s", i, x, y)
						}
					}
				}
				t.Fatalf("seed %d step %d (%s): the display list differs from a fresh page's", seed, step, what)
			}
		}
	}
}

// nodeIDAttr returns the id attribute of a node.
func nodeIDAttr(p *Page, n NodeID) string {
	v, _ := p.Tree().Attr(n, "id")
	return v
}

func FuzzFindText(f *testing.F) {
	f.Add("foo", true, false, false)
	f.Add("o b", false, true, true)
	f.Add("  \t\u00a0 ", false, false, false)
	f.Add("\xff\xfe a", true, true, false)
	f.Fuzz(func(t *testing.T, q string, matchCase, whole, back bool) {
		p := newTestPage(t, fmt.Sprintf(layerPropCSS, "")+layerPropBody, 400, 300)
		opts := FindOptions{MatchCase: matchCase, WholeWord: whole, Backwards: back}
		n := p.FindText(q, opts)
		if n != p.FindCount() || n != len(p.FindMatches()) {
			t.Fatalf("count %d, FindCount %d, matches %d", n, p.FindCount(), len(p.FindMatches()))
		}
		if n > 0 {
			if a := p.FindActive(); a < 0 || a >= n {
				t.Fatalf("active %d of %d", a, n)
			}
			p.FindNext()
			p.FindPrevious()
		}
		if m := p.FindText(q, opts); m != n {
			t.Fatalf("the same search found %d, then %d", n, m)
		}
		p.ClearFind()
	})
}

// sameItems compares two lists item by item without the identities of the
// nodes they came from: the backdrop of a dialog is a node the page makes when
// the dialog enters the top layer, so its number depends on the history.
func sameItems(a, b *DisplayList) bool {
	if a.Len() != b.Len() {
		return false
	}
	for i := 0; i < a.Len(); i++ {
		x, y := *a.Item(i), *b.Item(i)
		for _, it := range []*Item{&x, &y} {
			it.aux, it.ID, it.Node, it.Content, it.Context = 0, 0, 0, 0, 0
		}
		if x != y {
			return false
		}
	}
	return true
}

// Recolouring text, backgrounds and opacity, a modal's backdrop and the find
// highlight through a class gives the display list a page built with that
// class gives, whether or not the change takes the paint-only path.
func TestRecolourTopLayerFindEqualsFreshPage(t *testing.T) {
	const css = `<style>body{margin:0;font:16px/20px Liberation Sans}
dialog{margin:0;padding:0;border:0;width:120px;height:50px;left:100px;top:100px}
#t{margin:10px;background:#eee;color:#123}
.c1 #t{color:#a00;background:#cfc;opacity:.5}.c2 #t{color:#00a;opacity:.8}
dialog::backdrop{background:rgba(0,0,0,.5)}.c1 dialog::backdrop{background:rgba(255,0,0,.3)}
::search-text{background:#ff0}.c2 ::search-text{background:#0ff}
.c1 ::search-text:current{background:#f0f;color:#fff}.c3 #t{color:#0a0;background:#fdd;opacity:.7}</style>`
	const body = `<p id=t>foo bar foo baz</p><dialog id=d open>foo</dialog>`
	cls := []string{"", "c1", "c2", "c1 c2", "c3", "c3"}
	for seed := 0; seed < 8; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		doc := parseHTML(t, css+"<body id=bd>"+body)
		p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		_ = p.ShowModal(byID(t, p, "d"))
		p.FindText("foo", FindOptions{})
		p.Frame()
		p.Layout()
		for step := 0; step < 8; step++ {
			c := cls[r.Intn(len(cls))]
			ed := doc.Edit()
			if err := ed.SetAttribute(doc.ElementByID("bd"), "class", c); err != nil {
				t.Fatal(err)
			}
			cs := ed.Commit()
			if _, err := p.Update(cs.New, cs); err != nil {
				t.Fatal(err)
			}
			doc = cs.New
			if r.Intn(3) == 0 {
				p.FindNext()
			}
			p.Frame()
			p.Layout()
			act := p.FindActive()
			f := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
			if err := f.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			_ = f.ShowModal(byID(t, f, "d"))
			f.FindText("foo", FindOptions{})
			for i := 0; i < act; i++ {
				f.FindNext()
			}
			f.Frame()
			f.Layout()
			if la, lb := paintList(t, p), paintList(t, f); !sameItems(la, lb) {
				t.Fatalf("seed %d step %d (class %q): the display list differs from a fresh page's", seed, step, c)
			}
		}
	}
}
