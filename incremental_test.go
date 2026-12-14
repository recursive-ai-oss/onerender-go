package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// The incremental path (Update after an edit, SetViewport, Layout) must give
// the geometry and hit results of a page built from scratch on the final
// document. These tests drive random change sets and compare whole pages.

var (
	incInlineTags = []string{"span", "b", "span"}
	incTags       = []string{"div", "div", "p", "span", "section", "b", "ul", "li"}
	incWords      = []string{"alpha", "beta", "gamma", "delta", "a longer run of words that wraps", "x", "epsilon zeta eta", ""}
	incStyles     = []string{
		"width:120px", "width:50%", "height:40px", "margin:10px", "margin-top:-8px", "margin:0 auto",
		"padding:6px", "border:3px solid",
		"display:inline-block", "display:none", "display:flow-root",
		"position:relative;top:5px;left:7px",
		"overflow:hidden;height:25px", "vertical-align:top",
		"min-height:30px", "max-width:90px", "box-sizing:border-box;width:100px;padding:10px",
	}
	// incInherited are properties that children inherit, so an edit reaches
	// the text below the element as well.
	incInherited = []string{
		"text-align:center", "text-align:right", "line-height:30px", "font-size:20px", "font-weight:bold",
		"white-space:nowrap", "white-space:pre", "letter-spacing:2px", "word-spacing:5px", "text-indent:12px",
	}
	// incAbsolute are the declarations that take a box out of flow to an
	// offset from its containing block.
	incAbsolute = []string{
		"position:absolute;top:3px;left:4px", "position:absolute;right:0;bottom:0;width:30px;height:30px",
		"position:relative;top:5px;left:7px", "position:absolute;top:20%;left:10%;width:40px",
	}
	// incFloats float boxes and clear them.
	incFloats      = []string{"float:left", "float:right", "clear:both", "clear:left", "float:left;width:40px"}
	incSheetFloats = `.c1{float:left;width:60px}`
	incSheet       = `.c0{margin:4px;padding:2px}.c1{width:60px;padding-left:3px}.c2{border:1px solid;height:20px}` +
		`.c0 span{padding:0 8px}.c1+div{margin-left:5px}div>.c2{border:2px solid}.c3:first-child{margin-top:12px}`
	incSheetInherited = `.c0{font-size:12px}.c1{text-align:center}.c2{font-size:18px;line-height:1.5}.c3{white-space:pre-wrap}.c0 span{font-weight:bold}`
)

var incFormTags = []string{"button", "input", "textarea", "select", "fieldset", "label", "progress"}

type incGen struct {
	r       *rand.Rand
	extra   []string // declarations drawn on top of incStyles
	sheet   string   // rules added to incSheet
	nested  bool     // allow floats, positioned and atomic boxes inside inline boxes
	gen     bool     // edits also set the title attribute that generated content reads
	forms   bool     // markup also holds form controls
	root    bool     // edits also restyle the root element
	foreign bool     // markup also holds svg with foreignObject, and edits touch its attributes
}

func (g incGen) pick(s []string) string { return s[g.r.Intn(len(s))] }

// style returns declarations for an element. Inline elements get none that
// would put a block inside them: that shape (a block in an inline) has its own
// test below.
func (g incGen) style(inline, inInline bool) string {
	n := g.r.Intn(4)
	var parts []string
	for i := 0; i < n; i++ {
		d := g.pick(incStyles)
		if len(g.extra) > 0 && g.r.Intn(2) == 0 {
			d = g.pick(g.extra)
		}
		// A grid container is block-level too, so it cannot sit in an inline.
		if inline && (strings.Contains(d, "flow-root") || strings.Contains(d, "clear") || strings.Contains(d, "display:grid") || strings.Contains(d, "display:flex")) {
			continue
		}
		if inInline && !g.nested && (strings.Contains(d, "float") || strings.Contains(d, "absolute") || strings.Contains(d, "inline-block")) {
			continue
		}
		parts = append(parts, d)
	}
	return strings.Join(parts, ";")
}

func (g incGen) class(inInline bool) string {
	if inInline && !g.nested {
		return g.classNoFloat()
	}
	switch g.r.Intn(4) {
	case 0:
		return fmt.Sprintf(" class=c%d", g.r.Intn(4))
	case 1:
		return fmt.Sprintf(` class="c%d c%d"`, g.r.Intn(4), g.r.Intn(4))
	}
	return ""
}

// classNoFloat picks a class that does not float its element (c1 does).
func (g incGen) classNoFloat() string {
	switch g.r.Intn(3) {
	case 0:
		return fmt.Sprintf(" class=c%d", []int{0, 2, 3}[g.r.Intn(3)])
	case 1:
		return " class=\"c2 c3\""
	}
	return ""
}

// fragment returns random markup of at most depth levels.
func (g incGen) fragment(depth int, budget *int, inline bool) string {
	var sb strings.Builder
	n := 1 + g.r.Intn(3)
	for i := 0; i < n && *budget > 0; i++ {
		*budget--
		if g.r.Intn(3) == 0 {
			sb.WriteString(g.pick(incWords))
			continue
		}
		tag := g.pick(incTags)
		if g.forms && !inline && g.r.Intn(3) == 0 {
			tag = g.pick(incFormTags)
		}
		if inline {
			tag = g.pick(incInlineTags)
		}
		if g.foreign && !inline && g.r.Intn(4) == 0 {
			g.foreignMarkup(&sb, depth, budget)
			continue
		}
		isInline := tag == "span" || tag == "b"
		fmt.Fprintf(&sb, `<%s%s style="%s">`, tag, g.class(inline), g.style(isInline, inline))
		if depth > 0 {
			sb.WriteString(g.fragment(depth-1, budget, isInline))
		} else {
			sb.WriteString(g.pick(incWords))
		}
		fmt.Fprintf(&sb, "</%s>", tag)
	}
	return sb.String()
}

// foreignMarkup writes an svg whose foreignObject holds random HTML, below a
// group with a transform and with a view box.
func (g incGen) foreignMarkup(sb *strings.Builder, depth int, budget *int) {
	fmt.Fprintf(sb, `<svg width="%d" height="%d" viewBox="0 0 %d %d" style="display:block"><g transform="translate(%d %d)"><foreignObject x="%d" y="%d" width="%d" height="%d"%s>`,
		100+g.r.Intn(200), 50+g.r.Intn(100), 100+g.r.Intn(100), 50+g.r.Intn(50), g.r.Intn(20), g.r.Intn(20), g.r.Intn(20), g.r.Intn(20), 20+g.r.Intn(100), 20+g.r.Intn(60), g.class(false))
	if depth > 0 {
		sb.WriteString(g.fragment(depth-1, budget, false))
	} else {
		sb.WriteString(g.pick(incWords))
	}
	sb.WriteString(`</foreignObject></g><rect width="10" height="10"/></svg>`)
}

var incSVGAttrs = [][2]string{{"width", "30"}, {"width", "80"}, {"height", "25"}, {"height", "60"}, {"x", "7"}, {"y", "9"},
	{"transform", "scale(1.5)"}, {"transform", "rotate(10)"}, {"viewBox", "0 0 50 50"}, {"preserveAspectRatio", "xMinYMin slice"}, {"style", "display:none"}, {"style", "opacity:.5"}}

func (g incGen) document() string {
	budget := 30
	sheet := incSheet + g.sheet
	return "<!doctype html><style>" + sheet + "</style><body style=\"margin:" +
		fmt.Sprint(g.r.Intn(12)) + "px\">" + g.fragment(4, &budget, false) + "</body>"
}

// editable lists the elements below body (the ones an edit may touch).
func editable(doc *onehtml.Document) (els, texts []onehtml.Node) {
	for n := range doc.DocumentElement().Descendants() {
		switch n.Kind() {
		case onehtml.ElementNode:
			if n.Is("html") || n.Is("head") || n.Is("style") || n.Is("body") {
				continue
			}
			els = append(els, n)
		case onehtml.TextNode:
			if p := n.Parent(); p.Valid() && p.Is("style") {
				continue
			}
			texts = append(texts, n)
		}
	}
	return
}

// incOp is one edit, addressed by the child-index path from the document
// element so that it can be replayed on another copy of the document.
type incOp struct {
	kind int
	path []int
	arg  string
}

const incOpKinds = 9

func nodePath(n onehtml.Node) []int {
	var rev []int
	for c := n; c.Valid() && !c.Is("html"); c = c.Parent() {
		i := 0
		for s := c.PrevSibling(); s.Valid(); s = s.PrevSibling() {
			i++
		}
		rev = append(rev, i)
	}
	path := make([]int, len(rev))
	for i, v := range rev {
		path[len(rev)-1-i] = v
	}
	return path
}

func nodeAt(doc *onehtml.Document, path []int) onehtml.Node {
	n := doc.DocumentElement()
	for _, i := range path {
		n = n.FirstChild()
		for ; i > 0 && n.Valid(); i-- {
			n = n.NextSibling()
		}
		if !n.Valid() {
			return n
		}
	}
	return n
}

// genOp picks a random edit for the document. ok is false when the document
// has nothing the edit could address.
func (g incGen) genOp(cur *onehtml.Document) (op incOp, ok bool) {
	els, texts := editable(cur)
	kinds := incOpKinds
	if g.gen {
		kinds++
	}
	kind := g.r.Intn(kinds)
	if g.foreign && g.r.Intn(4) == 0 {
		kind = 10
	}
	pickEl := func() onehtml.Node { return els[g.r.Intn(len(els))] }
	inl := func(n onehtml.Node) bool { return n.Is("span") || n.Is("b") }
	budget := 6
	switch {
	case kind == 0 && g.root && g.r.Intn(6) == 0:
		return incOp{kind, nil, g.pick(incRootStyles)}, true
	case kind == 0 && len(els) > 0:
		el := pickEl()
		return incOp{kind, nodePath(el), g.style(inl(el), inl(el.Parent()))}, true
	case kind == 1 && len(els) > 0:
		el := pickEl()
		c := g.r.Intn(4)
		if c == 1 && inl(el.Parent()) && !g.nested {
			c = 0
		}
		return incOp{kind, nodePath(el), fmt.Sprintf("c%d", c)}, true
	case kind == 2 && len(els) > 0:
		return incOp{kind, nodePath(pickEl()), ""}, true
	case kind == 3 && len(texts) > 0:
		return incOp{kind, nodePath(texts[g.r.Intn(len(texts))]), g.pick(incWords)}, true
	case kind == 4:
		return incOp{kind, nodePath(cur.DocumentElement().LastChild()), g.fragment(2, &budget, false)}, true
	case kind == 5 && len(els) > 0:
		el := pickEl()
		return incOp{kind, nodePath(el), g.fragment(2, &budget, inl(el.Parent()))}, true
	case kind == 6 && len(els) > 0:
		el := pickEl()
		return incOp{kind, nodePath(el), g.fragment(2, &budget, inl(el))}, true
	case kind == 7 && len(els) > 1:
		return incOp{kind, nodePath(pickEl()), ""}, true
	case kind == 9 && len(els) > 0:
		return incOp{kind, nodePath(pickEl()), g.pick(incWords)}, true
	case kind == 10 && len(els) > 0:
		// an attribute of an svg part, or of anything: the ones that are not
		// read do nothing
		var svgs []onehtml.Node
		for _, e := range els {
			if e.Is("svg") || e.Is("g") || e.Is("foreignObject") || e.Is("rect") {
				svgs = append(svgs, e)
			}
		}
		if len(svgs) == 0 {
			return incOp{}, false
		}
		a := incSVGAttrs[g.r.Intn(len(incSVGAttrs))]
		return incOp{kind, nodePath(svgs[g.r.Intn(len(svgs))]), a[0] + "=" + a[1]}, true
	case kind == 8 && len(texts) > 0:
		return incOp{kind, nodePath(texts[g.r.Intn(len(texts))]), ""}, true
	}
	return incOp{}, false
}

// applyOp makes the edit through ed. A refused edit leaves the pending edits
// as they were; the caller ignores the error.
func applyOp(ed *onehtml.Editor, doc *onehtml.Document, op incOp) error {
	cur := ed.Pending()
	if cur == nil {
		cur = doc
	}
	n := nodeAt(cur, op.path)
	if !n.Valid() {
		return fmt.Errorf("no node at path")
	}
	switch op.kind {
	case 0:
		return ed.SetAttribute(n, "style", op.arg)
	case 1:
		return ed.SetAttribute(n, "class", op.arg)
	case 2:
		return ed.RemoveAttribute(n, "style")
	case 3:
		return ed.ReplaceText(n, op.arg)
	case 4:
		return ed.AppendHTML(n, op.arg)
	case 5:
		return ed.InsertHTMLBefore(n, op.arg)
	case 6:
		return ed.PrependHTML(n, op.arg)
	case 7, 8:
		return ed.Remove(n)
	case 9:
		return ed.SetAttribute(n, "title", op.arg)
	case 10:
		name, val, _ := strings.Cut(op.arg, "=")
		return ed.SetAttribute(n, name, val)
	}
	return nil
}

// randomEdits applies up to maxOps random edits through an editor and commits
// them. It returns a nil document when nothing changed.
func (g incGen) randomEdits(doc *onehtml.Document, maxOps int) (*onehtml.Document, *onehtml.ChangeSet, []incOp) {
	ed := doc.Edit()
	var ops []incOp
	for k := 1 + g.r.Intn(maxOps); k > 0; k-- {
		cur := ed.Pending()
		if cur == nil {
			cur = doc
		}
		op, ok := g.genOp(cur)
		if !ok {
			continue
		}
		if applyOp(ed, doc, op) == nil {
			ops = append(ops, op)
		}
	}
	if !ed.HasPending() {
		ed.Discard()
		return nil, nil, nil
	}
	cs := ed.Commit()
	return cs.New, cs, ops
}

// hitSignature lists what ElementFromPoint and ElementsFromPoint return on a
// grid, by document-node index so pages built apart can be compared.
func hitSignature(p *Page, w, h float64) string {
	var sb strings.Builder
	name := func(id NodeID) int {
		if id == NoNode {
			return -1
		}
		if n := p.DOMNode(id); n.Valid() {
			return n.Index()
		}
		return -2
	}
	for yi := 0; yi < 9; yi++ {
		for xi := 0; xi < 9; xi++ {
			x, y := w*float64(xi)/8.5+1, h*float64(yi)/8.5+1
			fmt.Fprintf(&sb, "%d", name(p.ElementFromPoint(x, y)))
			for _, id := range p.ElementsFromPoint(x, y) {
				fmt.Fprintf(&sb, ",%d", name(id))
			}
			sb.WriteByte(' ')
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	if len(al) == len(bl) {
		var more []string
		for i := range al {
			if al[i] != bl[i] && len(more) < 8 {
				more = append(more, fmt.Sprintf("%d: %s | %s", i, al[i], bl[i]))
			}
		}
		if len(more) > 1 {
			return "differing lines:\n" + strings.Join(more, "\n")
		}
	}
	for i := 0; i < len(al) && i < len(bl); i++ {
		if al[i] != bl[i] {
			return fmt.Sprintf("line %d:\n incremental: %s\n full:        %s\ncontext:\n%s", i, al[i], bl[i], strings.Join(al[max(0, i-6):i], "\n"))
		}
	}
	return fmt.Sprintf("line counts differ: %d vs %d", len(al), len(bl))
}

// runIncremental drives one seed: sets random change sets and compares after
// each. viewportSizes makes some sets also resize the viewport.
func runIncremental(t *testing.T, seed int64, sets int, resize bool, mode incMode) {
	g := incGen{r: rand.New(rand.NewSource(seed)), extra: mode.extra, sheet: mode.sheet, nested: mode.nested, gen: mode.gen, forms: mode.forms, root: mode.root, foreign: mode.foreign}
	fonts := loadTestFonts(t)
	src := g.document()
	doc := parseHTML(t, src)
	w, h := 480.0, 360.0
	inc := NewPage(Options{Width: w, Height: h, Fonts: fonts})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	for i := 0; i < sets; i++ {
		before := doc.DocumentElement().OuterHTML()
		pw, ph := w, h
		var ops []incOp
		if nd, cs, o := g.randomEdits(doc, incMaxOps); nd != nil {
			ops = o
			doc = nd
			if _, err := inc.Update(doc, cs); err != nil {
				t.Fatalf("seed %d set %d: Update: %v", seed, i, err)
			}
		}
		if resize && g.r.Intn(3) == 0 {
			w, h = float64(200+g.r.Intn(500)), float64(150+g.r.Intn(400))
			inc.SetViewport(w, h)
		}
		// Layout twice: the second call must be a no-op that changes nothing.
		inc.Layout()
		containedTotal += inc.contained
		inc.contained = 0
		gotGeo := dumpGeometry(inc)
		inc.Layout()
		if again := dumpGeometry(inc); again != gotGeo {
			t.Fatalf("seed %d set %d: a second Layout changed the geometry\n%s", seed, i, firstDiff(gotGeo, again))
		}
		full := NewPage(Options{Width: w, Height: h, Fonts: fonts})
		if err := full.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		if wantGeo := dumpGeometry(full); gotGeo != wantGeo {
			t.Fatalf("seed %d set %d: incremental geometry differs from a full layout\n%s\nviewport %vx%v, was %vx%v\nops: %+v\nbefore: %s\nafter:  %s", seed, i, firstDiff(gotGeo, wantGeo), w, h, pw, ph, ops, before, doc.DocumentElement().OuterHTML())
		}
		if g, f := hitSignature(inc, w, h), hitSignature(full, w, h); g != f {
			t.Fatalf("seed %d set %d: incremental hit results differ from a full layout\n%s", seed, i, firstDiff(g, f))
		}
	}
}

// incMaxOps bounds the edits in one change set.
var incMaxOps = 4

func incSeeds() (seeds int, sets int) {
	if testing.Short() {
		return 25, 8
	}
	return 250, 14
}

func TestIncrementalEqualsFull(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(s), sets, false, incMode{})
	}
}

func TestIncrementalEqualsFullWithResizes(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(1000+s), sets, true, incMode{})
	}
}

// incMode widens the generator to a class of declarations the main tests
// leave out.
// containedTotal counts the layouts answered by a contained relayout in the
// pages the property test laid out.
var containedTotal int

type incMode struct {
	extra   []string
	sheet   string
	nested  bool
	gen     bool
	forms   bool
	root    bool
	foreign bool
}

// The next tests each add one class of declarations. They are pinned to bugs
// found by this property test: they skip until the bug is fixed (run them
// with ONERENDER_KNOWN_BUGS=1 to see the failure).

func TestIncrementalInheritedStyle(t *testing.T) {
	incrementalMode(t, 2000, false, incMode{extra: incInherited, sheet: incSheetInherited})
}

// incContained are boxes of a fixed size that lay out on their own.
var incContained = []string{
	"width:140px;height:50px;overflow:hidden", "width:90px;height:70px;contain:layout", "width:120px;height:60px;overflow:auto",
	"width:100px;height:40px;contain:strict", "width:110px;height:45px;overflow:clip", "width:100px;height:30px;overflow:scroll",
}

// Edits inside boxes whose size their content cannot change are laid out on
// the box alone; the page must come out as a full layout makes it.
func TestIncrementalContainedBoxes(t *testing.T) {
	before := containedTotal
	incrementalMode(t, 7000, true, incMode{extra: incContained})
	if containedTotal == before {
		t.Error("no layout was answered by a contained relayout")
	}
	if testing.Verbose() {
		t.Logf("%d layouts answered by a contained relayout", containedTotal-before)
	}
}

// A contained relayout that moved the last baseline of the box is not
// confined to it: a box after an inline-block that holds it sits on that
// baseline. Seed 7143 found a box 45 px off.
func TestIncrementalContainedLastBaseline(t *testing.T) {
	runIncremental(t, 7143, 14, true, incMode{extra: incContained})
}

func TestIncrementalAbsolute(t *testing.T) {
	incrementalMode(t, 3000, true, incMode{extra: incAbsolute})
}

func TestIncrementalFloats(t *testing.T) {
	incrementalMode(t, 4000, true, incMode{extra: incFloats, sheet: incSheetFloats})
}

func TestIncrementalForeignObject(t *testing.T) {
	incrementalMode(t, 6000, true, incMode{foreign: true, extra: incAbsolute})
}

func TestIncrementalNestedOutOfInline(t *testing.T) {
	incrementalMode(t, 5000, false, incMode{extra: []string{"float:left", "display:inline-block", "position:absolute;top:2px;left:3px"}, nested: true})
}

// incSheetAttrs styles generated content: text, attributes, counters and
// list items, so edits reach them through classes, structure and attributes.
const incSheetAttrs = `.c0::before{content:attr(title) "-";color:red}.c1::after{content:" +" counter(n) " ";display:inline-block;width:20px}` +
	`.c2{counter-increment:n;display:list-item;margin-left:20px}.c3::before{content:counter(n) ". "}.c3{counter-reset:n 3}` +
	`.c0 span::after{content:"\"" attr(title)}.c2::marker{color:blue}div::first-line{font-weight:bold}p::before{content:open-quote}`

// TestIncrementalGeneratedAttrs adds pseudo-elements, counters, list items and
// attr() content to the generated documents.
func TestIncrementalGeneratedAttrs(t *testing.T) {
	incrementalMode(t, 6000, true, incMode{extra: []string{"counter-increment:n", "display:list-item", "counter-reset:n", "display:inline"}, sheet: incSheetAttrs, gen: true})
}

// TestIncrementalForms mixes form controls into the documents. Seed 8023 found
// control state outliving its node: the id was reused and the stale entry freed
// the new element's children.
func TestIncrementalForms(t *testing.T) {
	incrementalMode(t, 8000, true, incMode{forms: true})
}

// A textarea's text is its default value: editing the text changes the box.
func TestTextareaTextEdit(t *testing.T) {
	doc := parseHTML(t, `<body style="margin:0"><textarea style="width:100px">first</textarea></body>`)
	p := NewPage(Options{Width: 480, Height: 360, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	txt := nodeAt(doc, []int{1, 0, 0})
	ed := doc.Edit()
	if err := ed.ReplaceText(txt, "one two three four five six seven eight nine ten eleven twelve thirteen"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	full := NewPage(Options{Width: 480, Height: 360, Fonts: loadTestFonts(t)})
	if err := full.LoadDocument(cs.New); err != nil {
		t.Fatal(err)
	}
	full.Layout()
	if a, b := dumpGeometry(p), dumpGeometry(full); a != b {
		t.Fatalf("incremental geometry differs from a full layout\n%s", firstDiff(a, b))
	}
}

func incrementalMode(t *testing.T, base int64, resize bool, m incMode) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, base+int64(s), sets, resize, m)
	}
}

// Minimal repros of the defects the modes above found. Each compares an
// incremental update with a full layout of the same edited document.

func replaceText(n int, s string) func(*onehtml.Editor, *onehtml.Document) {
	return func(ed *onehtml.Editor, d *onehtml.Document) { _ = ed.ReplaceText(nthText(d, n), s) }
}

func TestRestyleReachesText(t *testing.T) {
	// CSS 2.2 section 15.7: font-size is inherited, so the text follows its parent.
	src := `<body><div id=x style="font-size:20px">hello</div></body>`
	setStyle := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, []int{1, 0}), "style", "font-size:10px")
	}
	if diff := editDiff(t, src, setStyle); diff != "" {
		t.Fatal(diff)
	}
}

func TestAbsoluteSurvivesSiblingEdit(t *testing.T) {
	// CSS 2.2 section 10.1: the containing block is the initial one here, so
	// editing text elsewhere must not change where the box is.
	src := `<body><div><p style="position:absolute;right:0;bottom:0;width:30px;height:30px"></p></div><div>a</div></body>`
	if diff := editDiff(t, src, replaceText(0, "xyz")); diff != "" {
		t.Fatal(diff)
	}
}

func TestFloatCleanupHeight(t *testing.T) {
	src := `<body><ul><div style="float:left;width:60px"></div></ul><div><p>x</p></div></body>`
	remove := func(ed *onehtml.Editor, d *onehtml.Document) { _ = ed.Remove(nodeAt(d, []int{1, 1, 0})) }
	if diff := editDiff(t, src, remove); diff != "" {
		t.Fatal(diff)
	}
}

func TestNestedInInlineEdit(t *testing.T) {
	for _, src := range []string{
		`<body><b><span style="float:left">x</span></b></body>`,
		`<body><b><span style="display:inline-block">x</span></b></body>`,
	} {
		if diff := editDiff(t, src, replaceText(0, "gamma")); diff != "" {
			t.Errorf("%s\n%s", src, diff)
		}
	}
}

func TestResizeReevaluatesViewportStyles(t *testing.T) {
	for _, src := range []string{
		`<body style="margin:0"><div id=a style="height:50vh;width:25vw"></div></body>`,
		`<style>#a{height:20px}@media (min-width:400px){#a{height:80px}}</style><body style="margin:0"><div id=a></div></body>`,
	} {
		doc := parseHTML(t, src)
		inc := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
		if err := inc.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		inc.SetViewport(500, 400)
		inc.Layout()
		full := NewPage(Options{Width: 500, Height: 400, Fonts: loadTestFonts(t)})
		if err := full.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
			t.Errorf("%s\n%s", src, firstDiff(a, b))
		}
	}
}

// A float inside a list item waits for the item's top edge; laying out the
// item's marker must not place it. This seed found the marker placing the
// float at its own origin, which a repeat layout then moved.
func TestIncrementalFloatInListItem(t *testing.T) {
	runIncremental(t, 5059, 14, false, incMode{extra: []string{"float:left", "display:inline-block", "position:absolute;top:2px;left:3px"}, nested: true})
}

// incRootStyles restyle the root element: its font-size is what rem lengths
// and inherited text follow.
var incRootStyles = []string{"font-size:12px", "font-size:24px", "font-size:16px", "line-height:30px", ""}

// incGapStyles are declarations whose edits once left stale boxes: widths of
// inline-blocks inside inline boxes, positioned floats, flex containers taken
// out of flow, empty inline-level divs and grid tracks in viewport units.
var incGapStyles = []string{
	"display:inline-block;width:40px", "display:inline-block;width:110px", "float:left;position:relative;top:5px;left:7px",
	"float:right;position:relative;left:-4px", "position:absolute;display:flex;top:0;left:0", "display:flex", "line-height:40px",
	"font-size:30px", "font-size:8px", "font-size:2rem", "width:3rem", "display:grid;grid-template-columns:20vw 1fr;grid-template-rows:10vh auto",
	"display:grid;grid-template-columns:repeat(2,minmax(10vw,1fr))", "display:inline", "height:5vh", "width:30vw",
}

// TestIncrementalGaps adds the declarations above, edits of the root element
// and viewport resizes.
func TestIncrementalGaps(t *testing.T) {
	incrementalMode(t, 9000, true, incMode{extra: incGapStyles, nested: true, root: true, sheet: incSheetInherited})
}
