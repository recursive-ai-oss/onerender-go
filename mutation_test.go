package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// The mutation tests widen the incremental property to what a live page does
// between edits: the pointer hovers elements whose style depends on it,
// style sheets change, and the host reads layout, metrics and styles in the
// middle of a sequence. After every step the page must match a page built
// from scratch on the same document with the same element hovered.

const mutHoverSheet = `.c0:hover{padding:9px}.c2:hover{min-height:33px;padding-left:4px}` +
	`div:hover>span{padding:0 20px}.c3:hover{color:red;font-weight:bold}`

// mutSheets are alternatives for the document's own style element.
var mutSheets = []string{
	incSheet + mutHoverSheet,
	`.c0{padding:20px}.c1{float:left;width:30px}.c2{height:50px}.c3{margin:5px 0}` + mutHoverSheet,
	`div{margin:2px}span{padding:3px}` + mutHoverSheet,
	mutHoverSheet,
}

// replaceSheet commits a new text for the style element, returning nil when
// the document has none.
func replaceSheet(doc *onehtml.Document, css string) (*onehtml.Document, *onehtml.ChangeSet) {
	for n := range doc.DocumentElement().Descendants() {
		if n.Kind() == onehtml.ElementNode && n.Is("style") && n.FirstChild().Valid() {
			ed := doc.Edit()
			if ed.ReplaceText(n.FirstChild(), css) != nil {
				ed.Discard()
				return nil, nil
			}
			cs := ed.Commit()
			return cs.New, cs
		}
	}
	return nil, nil
}

// readOnlyQueries uses the page's read APIs on random nodes; none of them may
// change what a later layout produces.
func readOnlyQueries(r *rand.Rand, p *Page, w, h float64) {
	t := p.Tree()
	for i := 0; i < 4 && t.Len() > 1; i++ {
		id := NodeID(1 + r.Intn(t.Len()-1))
		if !t.valid(id) || t.Kind(id) != NodeElement {
			continue
		}
		p.BoundingClientRect(id)
		p.ElementMetrics(id)
		p.ResolvedValue(id, "", "width")
		p.Rects(id)
	}
	p.ElementFromPoint(r.Float64()*w, r.Float64()*h)
	p.CursorAt(r.Float64()*w, r.Float64()*h)
}

// settle moves the pointer to a spot until the hover state has caught up with
// the layout it caused: a hover rule that resizes the hovered box can change
// what is under the pointer, so one move is not always the last.
func settle(p *Page, x, y float64) {
	for i := 0; i < 3; i++ {
		p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
		p.Layout()
	}
}

func runMutation(t *testing.T, seed int64, sets int) {
	g := incGen{r: rand.New(rand.NewSource(seed)), sheet: mutHoverSheet}
	fonts := loadTestFonts(t)
	doc := parseHTML(t, g.document())
	w, h := 480.0, 360.0
	inc := NewPage(Options{Width: w, Height: h, Fonts: fonts})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	px, py := 10.0, 10.0
	for i := 0; i < sets; i++ {
		var what []string
		if g.r.Intn(2) == 0 {
			px, py = float64(g.r.Intn(int(w))), float64(g.r.Intn(int(h)))
			inc.Pointer(PointerInput{Action: PointerMove, X: px, Y: py})
			what = append(what, fmt.Sprintf("move %v,%v", px, py))
		}
		if g.r.Intn(4) == 0 {
			if nd, cs := replaceSheet(doc, mutSheets[g.r.Intn(len(mutSheets))]); nd != nil {
				doc = nd
				if _, err := inc.Update(doc, cs); err != nil {
					t.Fatalf("seed %d set %d: Update: %v", seed, i, err)
				}
				what = append(what, "sheet")
				readOnlyQueries(g.r, inc, w, h)
			}
		}
		if nd, cs, ops := g.randomEdits(doc, 3); nd != nil {
			doc = nd
			if _, err := inc.Update(doc, cs); err != nil {
				t.Fatalf("seed %d set %d: Update: %v", seed, i, err)
			}
			what = append(what, fmt.Sprintf("edits %+v", ops))
		}
		if g.r.Intn(2) == 0 {
			readOnlyQueries(g.r, inc, w, h) // mid-sequence queries lay out on demand
		}
		if g.r.Intn(5) == 0 {
			w, h = float64(250+g.r.Intn(400)), float64(150+g.r.Intn(300))
			inc.Resize(w, h, 1)
			what = append(what, "resize")
		}
		// Browsers re-evaluate :hover after layout moves things; the host
		// does it with a move to the last position.
		settle(inc, px, py)
		got := dumpGeometry(inc)

		full := NewPage(Options{Width: w, Height: h, Fonts: fonts})
		if err := full.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		// A hover rule that moves boxes can leave more than one stable hover
		// state, so the fresh page takes the incremental page's rather than
		// finding its own.
		if hn := inc.DOMNode(inc.in().hover); hn.Valid() {
			full.in().hover = full.NodeOf(hn)
			full.restyleInteraction()
			full.Layout()
		}
		if want := dumpGeometry(full); got != want {
			t.Fatalf("seed %d set %d (%s): geometry differs from a fresh page\n%s\nhtml: %s", seed, i, strings.Join(what, "; "), firstDiff(got, want), doc.DocumentElement().OuterHTML())
		}
		if a, b := hitSignature(inc, w, h), hitSignature(full, w, h); a != b {
			t.Fatalf("seed %d set %d (%s): hit results differ from a fresh page\n%s", seed, i, strings.Join(what, "; "), firstDiff(a, b))
		}
	}
}

func TestMutationEqualsFull(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runMutation(t, int64(5000+s), sets)
	}
}
