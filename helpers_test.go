package onerender

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"recursiveai.org/go/onehtml"
)

var (
	testFontsOnce sync.Once
	testFonts     *Fonts
)

// loadTestFonts returns the Liberation faces from testdata, loaded once.
// Fonts are read-only after loading, so pages in parallel tests may share them.
func loadTestFonts(tb testing.TB) *Fonts {
	tb.Helper()
	testFontsOnce.Do(func() {
		f := &Fonts{}
		for _, n := range []string{"LiberationSans-Regular", "LiberationSans-Bold", "LiberationSerif-Regular", "LiberationMono-Regular", "Ahem"} {
			b, err := os.ReadFile(filepath.Join("testdata", "fonts", n+".ttf"))
			if err != nil {
				tb.Fatal(err)
			}
			if _, err := f.Add(b); err != nil {
				tb.Fatal(err)
			}
		}
		testFonts = f
	})
	if testFonts == nil {
		tb.Fatal("test fonts did not load")
	}
	return testFonts
}

func parseHTML(tb testing.TB, src string) *onehtml.Document {
	tb.Helper()
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		tb.Fatal(err)
	}
	return doc
}

// newTestPage loads src into a page with the test fonts and lays it out.
func newTestPage(tb testing.TB, src string, w, h float64) *Page {
	tb.Helper()
	p := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(tb)})
	if err := p.LoadDocument(parseHTML(tb, src)); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

// newScriptPage is newTestPage with scripting on, so a canvas is a replaced
// element of its bitmap size.
func newScriptPage(tb testing.TB, src string, w, h float64) *Page {
	tb.Helper()
	p := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(tb), Scripting: true})
	if err := p.LoadDocument(parseHTML(tb, src)); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

// byID finds the element with the given id attribute.
func byID(tb testing.TB, p *Page, id string) NodeID {
	tb.Helper()
	t := p.Tree()
	for n := NodeID(1); int(n) < t.Len(); n++ {
		if t.Kind(n) == NodeElement {
			if v, ok := t.Attr(n, "id"); ok && v == id {
				return n
			}
		}
	}
	tb.Fatalf("no element with id %q", id)
	return NoNode
}

func rectOf(tb testing.TB, p *Page, id string) Rect {
	tb.Helper()
	r, ok := p.BoundingClientRect(byID(tb, p, id))
	if !ok {
		tb.Fatalf("element %q has no box", id)
	}
	return r
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// wantRect fails unless the element's border box is x, y, w, h.
func wantRect(tb testing.TB, p *Page, id string, x, y, w, h float64) {
	tb.Helper()
	r := rectOf(tb, p, id)
	if !near(r.X, x) || !near(r.Y, y) || !near(r.W, w) || !near(r.H, h) {
		tb.Errorf("#%s = %v, want {%v %v %v %v}", id, r, x, y, w, h)
	}
}

// dumpGeometry lists every node's fragment rectangles in tree order, as a
// string that two layouts of the same document must share.
func dumpGeometry(p *Page) string {
	var sb strings.Builder
	t := p.Tree()
	var walk func(id NodeID, depth int)
	walk = func(id NodeID, depth int) {
		if depth > 600 {
			return
		}
		switch t.Kind(id) {
		case NodeElement:
			fmt.Fprintf(&sb, "%d <%s>", depth, t.Tag(id))
			for _, r := range p.Rects(id) {
				fmt.Fprintf(&sb, " [%.3f %.3f %.3f %.3f]", r.X, r.Y, r.W, r.H)
			}
		case NodeText:
			fmt.Fprintf(&sb, "%d text", depth)
			for _, r := range p.TextRects(id) {
				fmt.Fprintf(&sb, " [%.3f %.3f %.3f %.3f]", r.X, r.Y, r.W, r.H)
			}
		}
		sb.WriteByte('\n')
		for c := t.FirstChild(id); c != NoNode; c = t.NextSibling(c) {
			walk(c, depth+1)
		}
	}
	if r := t.Root(); r != NoNode {
		walk(r, 0)
	}
	return sb.String()
}

// editDiff loads src, lays it out, applies edit through an editor, updates
// the page incrementally and returns "" when the result equals a full layout
// of the edited document, or the first difference.
func editDiff(tb testing.TB, src string, edit func(ed *onehtml.Editor, doc *onehtml.Document)) string {
	tb.Helper()
	return editDiffFonts(tb, loadTestFonts(tb), src, edit)
}

// editDiffFonts is editDiff with the page's fonts given.
func editDiffFonts(tb testing.TB, fonts *Fonts, src string, edit func(ed *onehtml.Editor, doc *onehtml.Document)) string {
	tb.Helper()
	doc := parseHTML(tb, src)
	inc := NewPage(Options{Width: 480, Height: 360, Fonts: fonts})
	if err := inc.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	inc.Layout()
	ed := doc.Edit()
	edit(ed, doc)
	cs := ed.Commit()
	if _, err := inc.Update(cs.New, cs); err != nil {
		tb.Fatal(err)
	}
	inc.Layout()
	full := NewPage(Options{Width: 480, Height: 360, Fonts: fonts})
	if err := full.LoadDocument(cs.New); err != nil {
		tb.Fatal(err)
	}
	full.Layout()
	a, b := dumpGeometry(inc), dumpGeometry(full)
	if a == b {
		return ""
	}
	return firstDiff(a, b) + "\n--- incremental\n" + a + "--- full\n" + b
}

// nthText returns the n-th text node of the document in tree order.
func nthText(doc *onehtml.Document, n int) onehtml.Node {
	i := 0
	for c := range doc.DocumentElement().Descendants() {
		if c.Kind() == onehtml.TextNode {
			if i == n {
				return c
			}
			i++
		}
	}
	return onehtml.Node{}
}

// matchMedia is MatchMedia for tests that expect the limit not to be reached.
func matchMedia(tb testing.TB, p *Page, q string) *MediaWatch {
	tb.Helper()
	w, err := p.MatchMedia(q)
	if err != nil {
		tb.Fatal(err)
	}
	return w
}

// hostEditedPage is a page whose host applies the page's attribute edits to
// its own document and hands the change back.
func hostEditedPage(t *testing.T, src string) *Page {
	t.Helper()
	p := newTestPage(t, src, 400, 400)
	doc := p.Document()
	p.SetAttributeEditor(func(e AttributeEdit) {
		ed := doc.Edit()
		el := p.DOMNode(e.Node)
		var err error
		if e.Remove {
			err = ed.RemoveAttribute(el, e.Name)
		} else {
			err = ed.SetAttribute(el, e.Name, e.Value)
		}
		if err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		doc = cs.New
	})
	return p
}
