package onerender_test

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

// Geometry queries of a page that was edited, resized and scrolled give what a
// page built afresh on the final document gives at the same scroll offsets.
//
// A page and its edits are made as a script from a seed, so a failing one can
// be printed and replayed.

var geoStyles = []string{
	"display:flex", "display:flex;flex-direction:column", "display:flex;flex-wrap:wrap;gap:4px",
	"display:grid;grid-template-columns:1fr auto", "display:inline-block", "display:inline-flex",
	"flex:1", "width:50%", "height:90px", "min-height:200px", "padding:8px", "margin:6px",
	"position:relative;top:3px", "position:sticky;top:0", "position:absolute;top:4px;left:9px",
	"position:fixed;bottom:4px;right:9px", "position:absolute", "overflow:auto;height:60px",
	"overflow:hidden;width:120px;height:50px", "background:#eee", "border:1px solid", "float:left",
	"display:table", "transform:translate(3px,2px)",
}

// geoElem is an element of a generated page, or a run of text when it has no
// tag.
type geoElem struct {
	tag   string
	style []string
	text  string
	kids  []*geoElem
}

const (
	geoNoEdit = iota
	geoSetContent
	geoSetStyle
	geoRemove
)

type geoScroll struct {
	into, root bool
	node       int
	x, y       float64
}

// geoStep is one edit, viewport change and set of scrolls. Targets are numbers
// taken modulo the elements or nodes there are.
type geoStep struct {
	op, target int
	kids       []*geoElem
	style      []string
	w, h       float64 // 0 keeps the viewport
	scrolls    []geoScroll
}

type geoScript struct {
	body  []*geoElem
	steps []geoStep
}

type geoGen struct{ r *rand.Rand }

func (g geoGen) markup(depth int, budget *int) (out []*geoElem) {
	for n := 1 + g.r.Intn(4); n > 0 && *budget > 0; n-- {
		*budget--
		switch g.r.Intn(8) {
		case 0:
			out = append(out, &geoElem{text: "some words that wrap onto lines "})
			continue
		case 1:
			out = append(out, &geoElem{tag: "button", style: g.style(), kids: []*geoElem{{text: "press"}}})
			continue
		}
		e := &geoElem{tag: []string{"div", "div", "div", "span", "section"}[g.r.Intn(5)], style: g.style()}
		if depth > 0 {
			e.kids = g.markup(depth-1, budget)
		} else {
			e.kids = []*geoElem{{text: "leaf"}}
		}
		out = append(out, e)
	}
	return out
}

func (g geoGen) style() (parts []string) {
	for n := g.r.Intn(4); n > 0; n-- {
		parts = append(parts, geoStyles[g.r.Intn(len(geoStyles))])
	}
	return parts
}

func geoNewScript(seed int64, steps int) geoScript {
	g := geoGen{rand.New(rand.NewSource(seed))}
	budget := 30
	s := geoScript{body: g.markup(3, &budget)}
	w, h := 480.0, 360.0
	for i := 0; i < steps; i++ {
		var st geoStep
		if g.r.Intn(4) > 0 {
			st.target = g.r.Intn(1 << 20)
			switch g.r.Intn(4) {
			case 0, 1:
				budget := 10
				st.op, st.kids = geoSetContent, g.markup(2, &budget)
			case 2:
				st.op, st.style = geoSetStyle, g.style()
			case 3:
				st.op = geoRemove
			}
		}
		if g.r.Intn(3) == 0 {
			w, h = float64(200+g.r.Intn(400)), float64(150+g.r.Intn(300))
			st.w, st.h = w, h
		}
		for k := g.r.Intn(3); k > 0; k-- {
			st.scrolls = append(st.scrolls, geoScroll{
				into: g.r.Intn(2) == 0, root: g.r.Intn(2) == 0, node: g.r.Intn(1 << 20),
				x: float64(g.r.Intn(100)), y: float64(g.r.Intn(400)),
			})
		}
		s.steps = append(s.steps, st)
	}
	return s
}

func geoHTML(sb *strings.Builder, list []*geoElem) {
	for _, e := range list {
		if e.tag == "" {
			sb.WriteString(e.text)
			continue
		}
		fmt.Fprintf(sb, `<%s style="%s">`, e.tag, strings.Join(e.style, ";"))
		geoHTML(sb, e.kids)
		fmt.Fprintf(sb, "</%s>", e.tag)
	}
}

func geoString(list []*geoElem) string {
	var sb strings.Builder
	geoHTML(&sb, list)
	return sb.String()
}

func geoElements(doc *onehtml.Document) (els []onehtml.Node) {
	var walk func(n onehtml.Node)
	walk = func(n onehtml.Node) {
		if n.Kind() == onehtml.ElementNode {
			els = append(els, n)
		}
		for c := range n.Children() {
			walk(c)
		}
	}
	for c := range doc.DocumentElement().Children() {
		if c.Is("body") {
			walk(c)
		}
	}
	return els
}

// geoEdit applies the edit of a step; a nil document means it changed nothing.
func geoEdit(doc *onehtml.Document, st geoStep) (*onehtml.Document, *onehtml.ChangeSet) {
	if st.op == geoNoEdit {
		return nil, nil
	}
	ed := doc.Edit()
	els := geoElements(doc)
	n := els[st.target%len(els)]
	switch st.op {
	case geoSetContent:
		_ = ed.SetInnerHTML(n, geoString(st.kids))
	case geoSetStyle:
		_ = ed.SetAttribute(n, "style", strings.Join(st.style, ";"))
	case geoRemove:
		if !n.Is("body") {
			_ = ed.Remove(n)
		}
	}
	if !ed.HasPending() {
		ed.Discard()
		return nil, nil
	}
	cs := ed.Commit()
	return cs.New, cs
}

func geoNodes(p *onerender.Page) (ids []onerender.NodeID) {
	t := p.Tree()
	var walk func(id onerender.NodeID)
	walk = func(id onerender.NodeID) {
		ids = append(ids, id)
		for c := t.FirstChild(id); c != onerender.NoNode; c = t.NextSibling(c) {
			walk(c)
		}
	}
	if r := t.Root(); r != onerender.NoNode {
		walk(r)
	}
	return ids
}

// geoDump lists every geometry query of every node, one line per node, naming
// nodes by their place in the tree so pages built apart can be compared.
func geoDump(t testing.TB, p *onerender.Page) string {
	ids := geoNodes(p)
	place := map[onerender.NodeID]int{onerender.NoNode: -1}
	for i, id := range ids {
		place[id] = i
	}
	var sb strings.Builder
	for i, id := range ids {
		fmt.Fprintf(&sb, "%d %s", i, p.Tree().Tag(id))
		b, ok := p.BoundingClientRect(id)
		fmt.Fprintf(&sb, " bound %v %v rects %v text %v", b, ok, p.Rects(id), p.TextRects(id))
		for _, tb := range p.TextBoxes(id) {
			fmt.Fprintf(&sb, " box %v", tb.Rect)
		}
		m, ok := p.ScrollMetrics(id)
		fmt.Fprintf(&sb, " scroll %v %v visible %v", m, ok, p.CheckVisibility(id, onerender.VisibilityOptions{}))
		if it, err := p.Intersection(id, onerender.IntersectionOptions{}); err == nil {
			fmt.Fprintf(&sb, " inter %+v", it)
		}
		sb.WriteByte('\n')
	}
	w, h := p.Viewport()
	for y := 1.0; y < h; y += h / 7 {
		for x := 1.0; x < w; x += w / 7 {
			c, ok := p.CaretFromPoint(x, y)
			fmt.Fprintf(&sb, "point %.0f %.0f hit %d caret %d %d %v\n", x, y, place[p.ElementFromPoint(x, y)], place[c.Text], c.Offset, ok)
		}
	}
	if root := p.Tree().Root(); root != onerender.NoNode && p.SelectAllChildren(root) == nil {
		fmt.Fprintf(&sb, "selection %v\n", p.SelectionRects())
	}
	facts, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range facts.Nodes {
		n := &facts.Nodes[i]
		fmt.Fprintf(&sb, "fact %d %s %v %v %d", i, n.Tag, n.HasBox, n.Box, n.PaintOrder)
		for _, tb := range n.TextBoxes {
			fmt.Fprintf(&sb, " %v", tb.Rect)
		}
		sb.WriteByte('\n')
	}
	// Positions moved by a difference and positions laid out from the top can
	// disagree in the last digits.
	return geoLongDecimal.ReplaceAllStringFunc(sb.String(), func(v string) string {
		f, _ := strconv.ParseFloat(v, 64)
		// A value half way between two steps must round the same way from
		// either side of its last digits.
		return strconv.FormatFloat(math.Round(f*1e4+1e-6)/1e4, 'f', -1, 64)
	})
}

var geoLongDecimal = regexp.MustCompile(`-?[0-9]+\.[0-9]{5,}(e-?[0-9]+)?`)

func geoDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for i := 0; i < len(al) && i < len(bl) && len(out) < 4; i++ {
		if al[i] != bl[i] {
			out = append(out, "edited: "+al[i]+"\nfresh:  "+bl[i])
		}
	}
	if len(out) == 0 {
		return fmt.Sprintf("line counts %d and %d", len(al), len(bl))
	}
	return strings.Join(out, "\n")
}

// geoRun replays a script and compares after every step; it reports the first
// step that differs, with the document there.
func geoRun(t testing.TB, s geoScript) (string, bool) {
	doc, err := onehtml.ParseBytes([]byte(`<!doctype html><body style="margin:0"><div style="height:40px">header</div><div>` +
		geoString(s.body) + `</div><div style="height:300px"></div>`))
	if err != nil {
		t.Fatal(err)
	}
	w, h := 480.0, 360.0
	inc := onerender.NewPage(onerender.Options{Width: w, Height: h})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	for step, st := range s.steps {
		if nd, cs := geoEdit(doc, st); nd != nil {
			doc = nd
			if _, err := inc.Update(doc, cs); err != nil {
				t.Fatalf("step %d: Update: %v", step, err)
			}
		}
		if st.w != 0 {
			w, h = st.w, st.h
			inc.SetViewport(w, h)
		}
		inc.Layout()
		ids := geoNodes(inc)
		for _, sc := range st.scrolls {
			id := ids[sc.node%len(ids)]
			if sc.into {
				inc.ScrollIntoView(id)
				continue
			}
			if sc.root {
				id = inc.Tree().Root()
			}
			inc.ScrollTo(id, sc.x, sc.y)
		}
		fresh := onerender.NewPage(onerender.Options{Width: w, Height: h})
		if err := fresh.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		fids := geoNodes(fresh)
		if len(fids) != len(ids) {
			return fmt.Sprintf("step %d: %d nodes, a fresh page has %d", step, len(ids), len(fids)), false
		}
		for i, id := range ids {
			if x, y := inc.ScrollOffset(id); x != 0 || y != 0 {
				fresh.ScrollTo(fids[i], x, y)
			}
		}
		if a, b := geoDump(t, inc), geoDump(t, fresh); a != b {
			return fmt.Sprintf("step %d: geometry differs from a fresh page (viewport %vx%v)\n%s\ndocument: %s",
				step, w, h, geoDiff(a, b), doc.DocumentElement().OuterHTML()), false
		}
	}
	return "", true
}

// GEO_SEEDS=from:to runs a wider range of seeds.
func TestEditedGeometryEqualsFresh(t *testing.T) {
	from, to := 0, 60
	if testing.Short() {
		to = 12
	}
	if v := os.Getenv("GEO_SEEDS"); v != "" {
		a, b, _ := strings.Cut(v, ":")
		from, _ = strconv.Atoi(a)
		to, _ = strconv.Atoi(b)
	}
	for seed := from; seed < to; seed++ {
		if msg, ok := geoRun(t, geoNewScript(int64(seed), 8)); !ok {
			t.Errorf("seed %d %s", seed, msg)
		}
	}
}

// Each case is a page and an edit after which positions once differed from
// those of a fresh page.
func TestEditedGeometryCases(t *testing.T) {
	const fixed = `<div style="position:absolute"><div style="position:fixed;bottom:4px;right:9px">f</div></div>`
	for _, c := range []struct {
		name, body, content string
	}{
		{"fixed in an absolute box, reused", `<div id=e></div><div><div>` + fixed + `</div></div>`, "words"},
		{"fixed in a transformed box, reused", `<div style="transform:translate(3px,2px);width:300px"><div id=e></div><div style="position:relative">` + fixed + `</div></div>`, "words"},
		{"fixed under a transformed box, reused", `<div style="transform:translate(3px,2px);width:300px"><div id=e></div><div><div style="position:fixed;top:4px">f</div></div></div>`, "words"},
	} {
		t.Run(c.name, func(t *testing.T) {
			geoCheckEdit(t, c.body, func(ed *onehtml.Editor, e onehtml.Node) error { return ed.SetInnerHTML(e, c.content) })
		})
	}
}

// A block laid out twice, to measure it and to place it, gives each answer
// with the children where that layout had them, though both hold the same
// ones.
func TestEditedChildSharedByTwoLayouts(t *testing.T) {
	geoCheckEdit(t, `<div id=e><div><div style="display:grid;grid-template-columns:1fr auto">some words that wrap onto lines <div></div></div></div></div>`,
		func(ed *onehtml.Editor, e onehtml.Node) error {
			return ed.SetAttribute(e, "style", "display:flex;flex-direction:column;flex-wrap:wrap")
		})
}

// A grid item is laid out to measure it and again to place it, and the
// layouts of the grids around it hold what it made each time.
func TestEditedChildSharedByNestedLayouts(t *testing.T) {
	geoCheckEdit(t, `<div style="display:grid"><div id=e style="border:2px solid"></div><div style="display:grid;grid-template-columns:subgrid"><div style="display:grid;grid-template-rows:subgrid">x<div style="grid-row:1/3;padding:3px"></div></div></div></div>`,
		func(ed *onehtml.Editor, e onehtml.Node) error {
			return ed.RemoveAttribute(e, "style")
		})
}

// A box laid out alone after an edit is found by the layout of what it holds
// now, not by an older one that left nothing for the page to place.
func TestEditedContainedAfterPositionedChild(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<!doctype html><body style="margin:0"><div id=w><div id=a><div id=c></div></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	inc := onerender.NewPage(onerender.Options{Width: 480, Height: 360})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	var h float64 = 360
	for i := range 3 {
		ed := doc.Edit()
		switch i {
		case 0:
			err = ed.SetAttribute(doc.ElementByID("w"), "style", "overflow:hidden;width:120px;height:50px;display:inline-flex")
		case 1:
			err = ed.SetAttribute(doc.ElementByID("c"), "style", "position:absolute")
		case 2:
			err = ed.SetInnerHTML(doc.ElementByID("a"), "<div></div>")
		}
		if err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		doc = cs.New
		if _, err := inc.Update(doc, cs); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		if i == 0 {
			h = 191
			inc.SetViewport(481, h)
			inc.Layout()
		}
	}
	fresh := onerender.NewPage(onerender.Options{Width: 481, Height: h})
	if err := fresh.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	if a, b := geoDump(t, inc), geoDump(t, fresh); a != b {
		t.Errorf("geometry differs from a fresh page\n%s", geoDiff(a, b))
	}
}

// A float inside another float is not pulled along by a later box outside
// their formatting context.
func TestEditedFloatKeptInItsContext(t *testing.T) {
	geoCheckEdit(t, `x<div style="float:left;display:flex"><div style="height:60px"><button></button><div></div><div id=e></div>x</div>x</div><div style="display:flex"></div>`,
		func(ed *onehtml.Editor, e onehtml.Node) error { return ed.SetAttribute(e, "style", "float:left") })
}

// A box laid out alone is written over the fragment the page shows, which
// need not be the one of the last layout made of it.
func TestEditedUnitRelaidAfterOlderLayout(t *testing.T) {
	geoCheckEdit(t, `<div style="display:flex;flex-direction:column"><div style="display:flex;flex-direction:column"><div><button style="position:fixed"></button><div style="overflow:hidden;width:120px;height:50px;display:inline-flex"><div style="position:sticky"></div><div id=e></div></div></div></div></div>`,
		func(ed *onehtml.Editor, e onehtml.Node) error { return ed.Remove(e) })
}

// A float given a fragment of its own is still pulled along by the margin of
// a later box.
func TestEditedPulledFloatFragment(t *testing.T) {
	geoCheckEdit(t, `<div style="float:left"></div><span><div style="overflow:hidden;margin:6px"></div></span><div id=e></div>`,
		func(ed *onehtml.Editor, e onehtml.Node) error { return ed.SetInnerHTML(e, "x") })
}

// A positioned box inside a grid item follows the item when the grid's
// columns move.
func TestPositionedInGridItemAfterResize(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0"><div style="position:sticky;display:grid;grid-template-columns:1fr auto">x<div><div style="position:absolute"></div></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 480, Height: 360})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	for _, w := range []float64{307, 480, 200} {
		p.SetViewport(w, 360)
		fresh := onerender.NewPage(onerender.Options{Width: w, Height: 360})
		if err := fresh.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		if a, b := geoDump(t, p), geoDump(t, fresh); a != b {
			t.Fatalf("width %v: geometry differs from a fresh page\n%s", w, geoDiff(a, b))
		}
	}
}

// A block that is replayed from cache after a layout that was not kept still
// places its positioned descendants from where it now stands.
func TestEditedPendingAfterTwoEdits(t *testing.T) {
	doc, err := onehtml.ParseBytes([]byte(`<!doctype html><body style="margin:0"><div id=e style="height:40px">h</div><div><div><div><span style="position:absolute">leaf</span></div></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	opts := onerender.Options{Width: 480, Height: 360}
	inc := onerender.NewPage(opts)
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	for i := range 2 {
		ed := doc.Edit()
		e := doc.ElementByID("e")
		if i == 0 {
			err = ed.SetInnerHTML(e, "<button>p</button>")
		} else {
			err = ed.Remove(e)
		}
		if err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		doc = cs.New
		if _, err := inc.Update(doc, cs); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
	}
	fresh := onerender.NewPage(opts)
	if err := fresh.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	if a, b := geoDump(t, inc), geoDump(t, fresh); a != b {
		t.Errorf("geometry differs from a fresh page\n%s", geoDiff(a, b))
	}
}

// geoCheckEdit edits the element #e and compares the page with a fresh one.
func geoCheckEdit(t *testing.T, body string, edit func(*onehtml.Editor, onehtml.Node) error) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(`<!doctype html><body style="margin:0">` + body))
	if err != nil {
		t.Fatal(err)
	}
	opts := onerender.Options{Width: 480, Height: 360}
	inc := onerender.NewPage(opts)
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	ed := doc.Edit()
	if err := edit(ed, doc.ElementByID("e")); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := inc.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	fresh := onerender.NewPage(opts)
	if err := fresh.LoadDocument(cs.New); err != nil {
		t.Fatal(err)
	}
	if a, b := geoDump(t, inc), geoDump(t, fresh); a != b {
		t.Errorf("geometry differs from a fresh page\n%s", geoDiff(a, b))
	}
}

// A list item that moves between floated, positioned, inline-block and in-flow
// keeps or gains its marker where a fresh layout puts it.
func TestEditedListItemMarker(t *testing.T) {
	states := []string{"", "float:left", "position:absolute", "display:inline-block", "display:inline-block;float:left"}
	for _, from := range states {
		for _, to := range states {
			if from == to {
				continue
			}
			for _, inside := range []string{"", "list-style-position:inside;"} {
				t.Run(inside+from+" to "+to, func(t *testing.T) {
					body := `<ul><li id=e style="` + inside + from + `"></li><li style="` + inside + from + `">b</li></ul>`
					geoCheckEdit(t, body, func(ed *onehtml.Editor, e onehtml.Node) error { return ed.SetAttribute(e, "style", inside+to) })
				})
			}
		}
	}
}

// A block that becomes a table part, or stops being one, has its children
// wrapped again.
func TestEditedDisplayCases(t *testing.T) {
	for _, c := range []struct{ name, body, style string }{
		{"block to table", `<div id=e>x<div style="height:30px"></div></div>`, "display:table"},
		{"body to table", `<body id=e style="margin:0"><div style="height:40px">h</div>`, "display:table"},
		{"table to block", `<div id=e style="display:table">x<div style="height:30px"></div></div>`, "color:red"},
		{"split inline to grid", `<div><span id=e><div>a</div></span></div>`, "display:grid"},
		{"split inline to flex", `<div><span id=e><div>a</div></span></div>`, "display:flex"},
		{"grid to block", `<div><div id=e style="display:grid"><div><div style="margin:6px"></div><div></div></div><div><div style="height:50px"></div></div></div></div>`, ""},
		{"fixed to float in a table", `<div style="display:table"><div>a</div><div id=e style="position:fixed">b</div></div><div>c</div>`, "float:left"},
		{"row to block", `<div style="display:table"><div id=e style="display:table-row">x<div style="height:30px"></div></div></div>`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			geoCheckEdit(t, c.body, func(ed *onehtml.Editor, e onehtml.Node) error { return ed.SetAttribute(e, "style", c.style) })
		})
	}
}
