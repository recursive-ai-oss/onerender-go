package onerender

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// A page edited in place must be what a page built from scratch on the edited
// document is, in geometry, scrollable overflow and painted items. These
// tests replay named edits that reach the fast paths: boxes of a long block
// made again by window, a block laid out alone and the boxes above it
// recomputed from it, and the margins around a block that left the tree.

// editStep is one commit: edits applied through an editor.
type editStep struct {
	name string
	do   func(ed *onehtml.Editor, doc *onehtml.Document) error
}

func scrollSignature(p *Page) string {
	var lines []string
	t := p.Tree()
	for id := NodeID(1); int(id) < t.Len(); id++ {
		if t.Kind(id) != NodeElement {
			continue
		}
		n := p.DOMNode(id)
		if !n.Valid() {
			continue
		}
		if sm, ok := p.ScrollMetrics(id); ok {
			lines = append(lines, fmt.Sprintf("%08d %s: %d %d %d %d", n.Index(), t.Tag(id), sm.ScrollWidth, sm.ScrollHeight, sm.ClientWidth, sm.ClientHeight))
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func replayEdits(t *testing.T, html string, w, h float64, steps []editStep) {
	t.Helper()
	fonts := loadTestFonts(t)
	doc := parseHTML(t, html)
	inc := NewPage(Options{Width: w, Height: h, Fonts: fonts})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	kept := NewDisplayList()
	if err := inc.Paint(kept, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		ed := doc.Edit()
		if err := s.do(ed, doc); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		cs := ed.Commit()
		doc = cs.New
		if _, err := inc.Update(doc, cs); err != nil {
			t.Fatalf("%s: Update: %v", s.name, err)
		}
		inc.Layout()
		full := NewPage(Options{Width: w, Height: h, Fonts: fonts})
		if err := full.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
			t.Fatalf("%s: geometry differs from a fresh page\n%s", s.name, firstDiff(a, b))
		}
		if a, b := scrollSignature(inc), scrollSignature(full); a != b {
			t.Fatalf("%s: scrollable overflow differs from a fresh page\n%s", s.name, firstDiff(a, b))
		}
		if err := inc.Paint(kept, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		samePaint(t, inc, kept, s.name)
	}
}

// byIDDoc finds an element of the committed document.
func byIDDoc(doc *onehtml.Document, id string) onehtml.Node { return doc.ElementByID(id) }

// Nodes inside an inline box of a long block container are made again with the
// rest of the window: they come out with the boxes a fresh build makes.
func TestWindowedRebuildInsideInlineBox(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><div id=c>`)
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&sb, `<div style="height:10px">row %d</div>`, i)
	}
	sb.WriteString(`loose text <span id=s>in a span <i id=i>italic <b id=b>bold</b></i> more</span> tail`)
	for i := 40; i < 80; i++ {
		fmt.Fprintf(&sb, `<div style="height:10px">row %d</div>`, i)
	}
	sb.WriteString(`</div>`)
	replayEdits(t, sb.String(), 400, 300, []editStep{
		{"text in the span", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "b").FirstChild(), "much bolder text that wraps onto another line of the container")
		}},
		{"block in the inline", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.SetAttribute(byIDDoc(d, "i"), "style", "display:block;height:15px")
		}},
		{"float in the inline", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.SetAttribute(byIDDoc(d, "b"), "style", "float:right;width:30px;height:30px")
		}},
		{"inline-block in the inline", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.SetAttribute(byIDDoc(d, "b"), "style", "display:inline-block;width:20px;height:20px")
		}},
		{"element appended inside the inline", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.AppendHTML(byIDDoc(d, "i"), `<u id=u>added</u><div id=nb>block</div>`)
		}},
		{"inline removed", func(ed *onehtml.Editor, d *onehtml.Document) error { return ed.Remove(byIDDoc(d, "s")) }},
		{"row inserted after the inline", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.AppendHTML(byIDDoc(d, "c"), `<span id=s2>new <em id=e2>inline</em></span>`)
		}},
		{"nested inline restyled", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.SetAttribute(byIDDoc(d, "e2"), "style", "position:absolute;top:3px")
		}},
	})
}

// A block laid out alone leaves the scrollable overflow of the boxes above it
// as a fresh layout has it, with transformed boxes among their children, and
// a transformed box that gains its first child or loses its last is laid out
// with the page.
func TestLayoutAloneKeepsOverflowWithTransformedChildren(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><div id=top style="width:300px">`)
	sb.WriteString(`<div id=tf style="transform:translate(500px,40px)"><div id=inner style="width:100px">first inner text</div></div>`)
	sb.WriteString(`<div id=empty style="transform:translate(900px,10px)"></div>`)
	sb.WriteString(`<div id=plain style="width:200px">plain text that is long enough to wrap onto more lines than one</div>`)
	sb.WriteString(`<div id=wrap><div id=t2 style="transform:rotate(30deg);width:80px;height:40px">r</div><div id=after>after text</div></div>`)
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&sb, `<div>filler %d</div>`, i)
	}
	sb.WriteString(`</div>`)
	replayEdits(t, sb.String(), 400, 300, []editStep{
		{"text in the block after", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "plain").FirstChild(), "short")
		}},
		{"text inside the transformed box", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "inner").FirstChild(), "second inner text that is much longer than the first and wraps a lot")
		}},
		{"width of a block after a transformed box", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.SetAttribute(byIDDoc(d, "after"), "style", "width:40px")
		}},
		{"text after a transformed box", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "after").FirstChild(), "after text that now wraps because it is long")
		}},
		{"empty transformed box gains a child", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.AppendHTML(byIDDoc(d, "empty"), `<div id=g>gained</div>`)
		}},
		{"text in the gained child", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "g").FirstChild(), "gained text that wraps within the three hundred pixel column of the page")
		}},
		{"transformed box loses its last child", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.Remove(byIDDoc(d, "g"))
		}},
		{"text after the emptied box", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "plain").FirstChild(), "plain text again that is long enough to wrap onto more lines than one")
		}},
		{"transformed first child removed", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.Remove(byIDDoc(d, "inner"))
		}},
		{"text after", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "after").FirstChild(), "x")
		}},
		{"first child back", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.PrependHTML(byIDDoc(d, "tf"), `<div id=inner2 style="width:100px">back</div>`)
		}},
		{"text after the box with its child back", func(ed *onehtml.Editor, d *onehtml.Document) error {
			return ed.ReplaceText(byIDDoc(d, "after").FirstChild(), "after again and longer than before so that it wraps")
		}},
	})
}

// A block laid out alone takes the margins around it from the tree it is in:
// when a block with a vertical margin leaves the tree in the same edit, the
// margins of its children that reached its edges collapse with other margins
// than before.
func TestLayoutAloneAfterMarginBlockLeaves(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><div id=p>`)
	sb.WriteString(`<div id=m style="margin-bottom:30px;height:10px"></div>`)
	sb.WriteString(`<div id=e><div id=k style="margin-top:20px;margin-bottom:25px">kid text</div></div>`)
	sb.WriteString(`<div id=n style="margin-top:12px">next</div>`)
	sb.WriteString(`<div id=m2 style="margin:18px 0"></div>`)
	sb.WriteString(`<div id=e2><div id=k2 style="margin:14px 0">kid two</div></div>`)
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&sb, `<div>filler %d</div>`, i)
	}
	sb.WriteString(`</div>`)
	replayEdits(t, sb.String(), 400, 300, []editStep{
		{"margin block leaves and the next block's text changes", func(ed *onehtml.Editor, d *onehtml.Document) error {
			if err := ed.Remove(byIDDoc(d, "m")); err != nil {
				return err
			}
			return ed.ReplaceText(byIDDoc(d, "k").FirstChild(), "kid text that has changed and now wraps within the column of the page, over several lines of text")
		}},
		{"margin block between leaves with the following text changed", func(ed *onehtml.Editor, d *onehtml.Document) error {
			if err := ed.Remove(byIDDoc(d, "m2")); err != nil {
				return err
			}
			return ed.ReplaceText(byIDDoc(d, "k2").FirstChild(), "kid two changed, and long enough to wrap onto a second line in the page column of four hundred pixels wide")
		}},
		{"margin block comes back with a text change", func(ed *onehtml.Editor, d *onehtml.Document) error {
			if err := ed.InsertHTMLBefore(byIDDoc(d, "e"), `<div id=m3 style="margin-bottom:40px"></div>`); err != nil {
				return err
			}
			return ed.ReplaceText(byIDDoc(d, "k").FirstChild(), "short")
		}},
		{"margin block removed and sibling text edited", func(ed *onehtml.Editor, d *onehtml.Document) error {
			if err := ed.Remove(byIDDoc(d, "m3")); err != nil {
				return err
			}
			return ed.ReplaceText(byIDDoc(d, "n").FirstChild(), "next block with longer text that wraps onto a second line of the page column here")
		}},
		{"margin style cleared with a text change", func(ed *onehtml.Editor, d *onehtml.Document) error {
			if err := ed.SetAttribute(byIDDoc(d, "k"), "style", "margin:0"); err != nil {
				return err
			}
			return ed.ReplaceText(byIDDoc(d, "k2").FirstChild(), "k2")
		}},
	})
}
