package onerender

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// Benchmarks for the retained path. The 1,000-node page is a list UI: a
// header, a toolbar and rows of label, value and button. Every benchmark
// checks its result against a full layout before the timer starts.

const benchText = `Layout is the process of determining the size and position of boxes from the document and its style. ` +
	`Lines break at the places the text allows, and a line is as tall as its tallest inline box. `

func textPageHTML(paras int) string {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0;font:16px/24px 'Liberation Sans'}p{margin:0 0 12px}.n{font-weight:bold}h2{font-size:24px;margin:16px 0 8px}</style>`)
	for i := 0; i < paras; i++ {
		if i%10 == 0 {
			fmt.Fprintf(&sb, "<h2>Section %d</h2>", i/10)
		}
		sb.WriteString("<p>" + benchText + `<span class=n>bold run</span> ` + benchText + `<a href=#>a link</a> and more text to finish the paragraph.</p>`)
	}
	return sb.String()
}

// uiPageHTML returns a page of about 1,000 nodes: about 8 per row.
func uiPageHTML(rows int) string {
	var sb strings.Builder
	sb.WriteString(`<style>
body{margin:0;font:14px/20px 'Liberation Sans'}
.bar{height:40px;padding:8px 12px;background:#223}
.bar b{display:inline-block;width:120px;margin-right:8px}
.list{padding:8px}
.row{display:block;padding:4px 8px;margin-bottom:2px;border:1px solid #ccc;height:28px}
.row span{display:inline-block;width:200px}
.row .v{width:100px}
.row i{display:inline-block;width:60px;height:20px;vertical-align:top;background:#468}
.row:hover,.row.hot{background:#def;padding-left:20px}
</style><div class=bar><b>One</b><b>Two</b><b>Three</b></div><div class=list id=list>`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&sb, `<div class=row id=r%d><span>Item number %d</span><span class=v>%d units</span><i></i><span>note</span></div>`, i, i, i*7%1000)
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

func benchDoc(b *testing.B, src string) *onehtml.Document {
	b.Helper()
	return parseHTML(b, src)
}

func benchPage(b *testing.B, doc *onehtml.Document, w, h float64) *Page {
	b.Helper()
	p := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	return p
}

func elementCount(p *Page) int {
	n := 0
	for id := NodeID(1); int(id) < p.Tree().Len(); id++ {
		if p.Tree().Kind(id) != NodeInvalid {
			n++
		}
	}
	return n
}

func BenchmarkLoadAndLayoutTextPage(b *testing.B) {
	doc := benchDoc(b, textPageHTML(120))
	b.ReportAllocs()
	for b.Loop() {
		p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
		if err := p.LoadDocument(doc); err != nil {
			b.Fatal(err)
		}
		p.Layout()
	}
}

// BenchmarkRelayoutTextPage lays out every box again: a width change moves
// every line break.
func BenchmarkRelayoutTextPage(b *testing.B) {
	doc := benchDoc(b, textPageHTML(120))
	p := benchPage(b, doc, 800, 600)
	if p.Root().H < 5000 {
		b.Fatalf("text page is only %v px tall", p.Root().H)
	}
	w := 800.0
	b.ReportAllocs()
	for b.Loop() {
		if w == 800 {
			w = 700
		} else {
			w = 800
		}
		p.SetViewport(w, 600)
		p.Layout()
	}
}

func BenchmarkLoadAndLayoutUIPage(b *testing.B) {
	doc := benchDoc(b, uiPageHTML(125))
	b.ReportAllocs()
	for b.Loop() {
		p := NewPage(Options{Width: 1000, Height: 700, Fonts: loadTestFonts(b)})
		if err := p.LoadDocument(doc); err != nil {
			b.Fatal(err)
		}
		p.Layout()
	}
}

func BenchmarkRelayoutUIPage(b *testing.B) {
	doc := benchDoc(b, uiPageHTML(125))
	p := benchPage(b, doc, 1000, 700)
	w := 1000.0
	b.ReportAllocs()
	for b.Loop() {
		if w == 1000 {
			w = 900
		} else {
			w = 1000
		}
		p.SetViewport(w, 700)
		p.Layout()
	}
}

// warmEdits is how many edits a benchmark makes before it measures: the page
// then holds the fragments, lists and scratch its steady state reuses.
const warmEdits = 1500

// uiTree is the 1,000-node page loaded into a page, with the styled tree
// edited directly as a game UI would.
type uiTree struct {
	p   *Page
	row NodeID
	txt NodeID
}

func newUITree(b *testing.B) *uiTree {
	b.Helper()
	doc := benchDoc(b, uiPageHTML(125))
	p := benchPage(b, doc, 1000, 700)
	if n := elementCount(p); n < 900 || n > 1300 {
		b.Fatalf("the UI page has %d nodes, want about 1,000", n)
	}
	u := &uiTree{p: p, row: byID(b, p, "r50")}
	// the text node of the first span of row 50
	span := p.Tree().FirstChild(u.row)
	u.txt = p.Tree().FirstChild(span)
	if p.Tree().Kind(u.txt) != NodeText {
		b.Fatal("row has no text")
	}
	return u
}

// BenchmarkHoverRestyleTree swaps the style of one row between two looks that
// differ in paint and in padding, the way :hover changes a row.
func BenchmarkHoverRestyleTree(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	normal := *tr.Style(u.row)
	hot := normal
	hot.BackgroundColor = Color{R: 0.87, G: 0.93, B: 1, A: 1}
	hot.Padding[3] = PxLength(20)
	styles := [2]*Style{&normal, &hot}
	// correctness: the hot look moves the row's content and nothing else
	before := rectOf(b, u.p, "r49")
	tr.SetStyle(u.row, styles[1])
	u.p.Layout()
	if r := rectOf(b, u.p, "r49"); r != before {
		b.Fatalf("a neighbour moved: %v -> %v", before, r)
	}
	tr.SetStyle(u.row, styles[0])
	u.p.Layout()
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		u.p.Layout()
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		u.p.Layout()
	}
}

// BenchmarkTextChangeTree changes the text of one label between two strings
// of different widths.
func BenchmarkTextChangeTree(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	texts := [2]string{"Item number 50", "Renamed item with a longer label"}
	tr.SetText(u.txt, texts[1])
	u.p.Layout()
	if rs := u.p.TextRects(u.txt); len(rs) == 0 || rs[0].W < 100 {
		b.Fatalf("text did not change: %v", rs)
	}
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetText(u.txt, texts[i])
		u.p.Layout()
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetText(u.txt, texts[i])
		u.p.Layout()
	}
}

// BenchmarkSubtreeRelayoutTree changes the height of one row, which moves
// every row after it: one subtree resize on the 1,000-node page.
func BenchmarkSubtreeRelayoutTree(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	base := *tr.Style(u.row)
	tall := base
	tall.Height = PxLength(60)
	styles := [2]*Style{&base, &tall}
	tr.SetStyle(u.row, styles[1])
	u.p.Layout()
	r1 := rectOf(b, u.p, "r124")
	tr.SetStyle(u.row, styles[0])
	u.p.Layout()
	if r0 := rectOf(b, u.p, "r124"); r1.Y-r0.Y < 20 {
		b.Fatalf("the last row moved by %v, want about 32", r1.Y-r0.Y)
	}
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		u.p.Layout()
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		u.p.Layout()
	}
}

// The document path: an edit through onehtml, the cascade's restyle, the
// update of the styled tree and the layout. It allocates the new snapshot.

func benchDocEdit(b *testing.B, edit func(ed *onehtml.Editor, doc *onehtml.Document, flip bool)) {
	b.Helper()
	doc := benchDoc(b, uiPageHTML(125))
	p := benchPage(b, doc, 1000, 700)
	step := func(flip bool) {
		ed := doc.Edit()
		edit(ed, doc, flip)
		cs := ed.Commit()
		doc = cs.New
		if _, err := p.Update(doc, cs); err != nil {
			b.Fatal(err)
		}
		p.Layout()
	}
	step(true)
	step(false)
	// the page must equal a full layout of the document
	full := benchPage(b, doc, 1000, 700)
	if x, y := dumpGeometry(p), dumpGeometry(full); x != y {
		b.Fatalf("incremental differs from full:\n%s", firstDiff(x, y))
	}
	flip := false
	b.ReportAllocs()
	for b.Loop() {
		flip = !flip
		step(flip)
	}
}

func BenchmarkHoverRestyleDocument(b *testing.B) {
	benchDocEdit(b, func(ed *onehtml.Editor, doc *onehtml.Document, flip bool) {
		row := nodeAt(doc, []int{1, 1, 50})
		cls := "row"
		if flip {
			cls = "row hot"
		}
		_ = ed.SetAttribute(row, "class", cls)
	})
}

func BenchmarkTextChangeDocument(b *testing.B) {
	benchDocEdit(b, func(ed *onehtml.Editor, doc *onehtml.Document, flip bool) {
		txt := nodeAt(doc, []int{1, 1, 50, 0, 0})
		s := "Item number 50"
		if flip {
			s = "Renamed item with a longer label"
		}
		_ = ed.ReplaceText(txt, s)
	})
}

func BenchmarkSubtreeRelayoutDocument(b *testing.B) {
	benchDocEdit(b, func(ed *onehtml.Editor, doc *onehtml.Document, flip bool) {
		row := nodeAt(doc, []int{1, 1, 50})
		h := "28px"
		if flip {
			h = "60px"
		}
		_ = ed.SetStyle(row, "height", h, false)
	})
}

func BenchmarkLoadFont(b *testing.B) {
	data := readTestFont(b, "LiberationSans-Regular.ttf")
	if _, err := LoadFont(data, FontLimits{}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		LoadFont(data, FontLimits{})
	}
}

func BenchmarkLoadWOFF(b *testing.B) {
	data := makeWOFF(readTestFont(b, "LiberationSans-Regular.ttf"))
	if _, err := LoadFont(data, FontLimits{}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		LoadFont(data, FontLimits{})
	}
}

func BenchmarkResolveFontChain(b *testing.B) {
	fs := newFontSet(loadTestFonts(b))
	st := &Style{FontFamily: []string{"Liberation Sans", "serif"}, FontWeight: 700, FontStretch: 100, FontSize: 16}
	if fs.resolve(st).primary == nil {
		b.Fatal("no primary face")
	}
	b.ReportAllocs()
	for b.Loop() {
		fs.resolve(st)
	}
}
