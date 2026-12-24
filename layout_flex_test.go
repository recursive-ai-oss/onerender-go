package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// incFlex are declarations that make flex containers and shape their items;
// the property test draws them on top of the usual ones.
var incFlex = []string{
	"display:flex", "display:flex",
	"display:flex;flex-direction:column;height:160px",
	"display:flex;flex-direction:column", "display:flex;flex-direction:row-reverse",
	"display:flex;flex-wrap:wrap", "display:flex;flex-wrap:wrap-reverse;height:120px",
	"display:flex;flex-flow:column wrap;height:100px",
	"justify-content:center", "justify-content:space-between", "justify-content:space-evenly",
	"align-items:center", "align-items:flex-end", "align-items:baseline", "align-content:space-around",
	"gap:5px", "gap:3px 9px", "flex:1", "flex:1 1 0", "flex:none", "flex:2 1 30px",
	"flex-grow:3", "flex-shrink:0", "flex-basis:40px", "flex-basis:50%", "order:2", "order:-1",
	"align-self:stretch", "align-self:center", "margin:0 auto", "margin-left:auto",
	"min-width:0", "overflow:hidden", "display:inline-flex", "direction:rtl",
	"visibility:collapse", "visibility:collapse", "visibility:visible",
}

// TestIncrementalFlex drives random edits over documents full of flex
// containers; each step must equal a full layout of the edited document.
func TestIncrementalFlex(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(6000+s), sets, s%2 == 0, incMode{extra: incFlex})
	}
}

const flexTestCSS = `body{margin:0;font:16px/1.2 "Liberation Sans"}div{box-sizing:content-box}`

func flexPage(t testing.TB, body string, w float64) *Page {
	t.Helper()
	return newTestPage(t, "<!doctype html><style>"+flexTestCSS+"</style><body>"+body+"</body>", w, 600)
}

func TestFlexGrowShrinkAndOrder(t *testing.T) {
	p := flexPage(t, `<div id=c style="display:flex;width:300px">`+
		`<div id=a style="flex:1;height:10px"></div>`+
		`<div id=b style="flex:2;height:10px"></div>`+
		`<div id=z style="order:-1;width:30px;height:10px"></div></div>`+
		`<div id=d style="display:flex;width:100px"><div id=e style="width:80px;height:10px"></div><div id=f style="width:80px;height:10px"></div></div>`, 800)
	wantRect(t, p, "z", 0, 0, 30, 10)
	wantRect(t, p, "a", 30, 0, 90, 10)
	wantRect(t, p, "b", 120, 0, 180, 10)
	// Equal shrink factors scale by base size: 160 into 100 takes 30 off each.
	wantRect(t, p, "e", 0, 10, 50, 10)
	wantRect(t, p, "f", 50, 10, 50, 10)
}

func TestFlexMinContentAutomaticMinimum(t *testing.T) {
	// An item cannot shrink below its content (the longest word) unless
	// min-width says so (CSS Flexible Box Layout 1 section 4.5).
	p := flexPage(t, `<div style="display:flex;width:40px"><div id=a style="width:200px">unbreakableword</div><div id=b style="min-width:0;width:200px">x</div></div>`, 800)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if ra.W < 100 {
		t.Errorf("item shrank below its content: %v", ra)
	}
	if rb.W > 5 {
		t.Errorf("item with min-width 0 did not shrink: %v", rb)
	}
}

func TestFlexWrapAndAlignContent(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-wrap:wrap;width:100px;height:100px;align-content:space-between">`+
		`<div id=a style="width:60px;height:10px"></div><div id=b style="width:60px;height:20px"></div><div id=c style="width:60px;height:10px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 60, 10)
	wantRect(t, p, "b", 0, 40, 60, 20)
	wantRect(t, p, "c", 0, 90, 60, 10)
}

func TestFlexReverseAndRTL(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:row-reverse;width:200px"><div id=a style="width:50px;height:10px"></div><div id=b style="width:30px;height:10px"></div></div>`+
		`<div style="display:flex;direction:rtl;width:200px"><div id=c style="width:50px;height:10px"></div><div id=d style="width:30px;height:10px"></div></div>`+
		`<div style="display:flex;flex-direction:column-reverse;height:100px"><div id=e style="height:20px"></div><div id=f style="height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 150, 0, 50, 10)
	wantRect(t, p, "b", 120, 0, 30, 10)
	wantRect(t, p, "c", 150, 10, 50, 10)
	wantRect(t, p, "d", 120, 10, 30, 10)
	wantRect(t, p, "e", 0, 100, 800, 20)
	wantRect(t, p, "f", 0, 70, 800, 30)
}

func TestFlexColumnAndGaps(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;height:200px;gap:10px;align-items:center"><div id=a style="width:40px;flex:1"></div><div id=b style="width:20px;height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 380, 0, 40, 160)
	wantRect(t, p, "b", 390, 170, 20, 30)
}

func TestFlexAutoMarginsAndStretch(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:200px;height:50px"><div id=a style="width:20px"></div><div id=b style="width:20px;height:10px;margin-left:auto;margin-top:auto"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 20, 50)
	wantRect(t, p, "b", 180, 40, 20, 10)
}

func TestFlexBaselineAlignment(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;align-items:baseline"><div id=a style="font-size:10px">a</div><div id=b style="font-size:40px">b</div></div>`, 800)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if ra.Y <= rb.Y || ra.Y+ra.H > rb.Y+rb.H+0.01 {
		t.Errorf("small item is not set on the large item's baseline: a=%v b=%v", ra, rb)
	}
}

func TestFlexIntrinsicSize(t *testing.T) {
	p := flexPage(t, `<div style="float:left"><div id=c style="display:flex"><div style="width:30px;height:5px"></div><div style="width:50px;height:5px;margin:0 10px"></div></div></div><div style="height:1px"></div>`, 800)
	wantRect(t, p, "c", 0, 0, 100, 5)
}

func TestFlexInlineFlexBaseline(t *testing.T) {
	p := flexPage(t, `<p>text <span id=f style="display:inline-flex"><span>boxed</span></span> text</p>`, 800)
	if r := rectOf(t, p, "f"); r.W <= 0 || r.H <= 0 {
		t.Errorf("inline-flex has no box: %v", r)
	}
}

func TestFlexAbsoluteStaticPosition(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;position:relative;width:200px;height:100px;justify-content:center;align-items:flex-end"><div id=a style="position:absolute;width:50px;height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 75, 70, 50, 30)
}

// A text change in one item must give what a fresh layout gives, and the
// item grows with its text.
func TestFlexIncrementalTextChange(t *testing.T) {
	const src = `<!doctype html><style>` + flexTestCSS + `</style><body><div style="display:flex;width:300px">` +
		`<div id=a>short</div><div id=b style="flex:1">middle text</div><div id=c style="flex-basis:50px">c</div></div></body>`
	if diff := editDiff(t, src, replaceText(1, "a considerably longer label")); diff != "" {
		t.Fatal(diff)
	}
	p := newTestPage(t, src, 480, 360)
	before := rectOf(t, p, "a")
	long := strings.Replace(src, ">short<", ">a considerably longer label<", 1)
	after := rectOf(t, newTestPage(t, long, 480, 360), "a")
	if after.W <= before.W {
		t.Errorf("the item did not grow with its text: %v then %v", before, after)
	}
}

// Hostile numbers neither hang nor produce non-finite geometry.
func TestFlexHostileValues(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<div style="display:flex;width:1e30px;flex-wrap:wrap">`)
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&sb, `<div style="flex:1e300 1e300 1e300px;margin:0 -1e300px;min-width:1e300px;gap:1e300px">x</div>`)
	}
	sb.WriteString(`</div>`)
	p := flexPage(t, sb.String(), 800)
	checkGeometry(t, p)
}

func TestFlexIncrementalInlineFlex(t *testing.T) {
	src := `<!doctype html><style>` + flexTestCSS + `</style><body><p>before <span style="display:inline-flex;gap:4px"><span>one</span><span>two</span></span> after</p></body>`
	if diff := editDiff(t, src, replaceText(1, "a much longer first label")); diff != "" {
		t.Fatal(diff)
	}
}

func FuzzFlexLayout(f *testing.F) {
	f.Add(`<div class=c><div>a</div><div>b</div><span>c</span>text</div>`, `.c{display:flex;gap:4px}.c>*{flex:1}`, 300.0, 200.0)
	f.Add(`<div class=c><div style="margin:auto">a</div><p>b</p><img width=3 height=4></div>`, `.c{display:flex;flex-flow:column wrap-reverse;height:50px;align-content:space-around}`, 100.0, 100.0)
	f.Add(`<div class=c><div>a</div><div style="position:absolute">b</div><div style="order:-3">c</div></div>`, `.c{display:inline-flex;direction:rtl;justify-content:safe center;align-items:last baseline}.c div{flex:1e308 1e308 1e308px;min-width:-1px}`, 50.0, 50.0)
	f.Add(`<div class=c><div class=c><div class=c>x</div></div></div>`, `.c{display:flex;flex-direction:column;width:calc(100% + 1e9px);gap:50%}`, 1e5, 1e5)
	f.Fuzz(func(t *testing.T, html, css string, w, h float64) {
		if math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) {
			return
		}
		src := "<style>" + css + "</style>" + html
		p := fuzzPage(t, src, w, h)
		if p == nil {
			return
		}
		p.Layout()
		checkGeometry(t, p)
		first := dumpGeometry(p)
		q := fuzzPage(t, src, w, h)
		q.Layout()
		if dumpGeometry(q) != first {
			t.Fatal("two pages from the same input differ")
		}
	})
}

// flexUIHTML is a 1,000-node UI built from flex containers: a toolbar and
// rows of an icon, a growing label, a value and two buttons.
func flexUIHTML(rows int) string {
	var sb strings.Builder
	sb.WriteString(`<style>
body{margin:0;font:14px/20px 'Liberation Sans'}
.bar{display:flex;gap:8px;align-items:center;padding:8px 12px;height:40px}
.bar b{flex:none;width:120px}
.list{display:flex;flex-direction:column;gap:2px;padding:8px}
.row{display:flex;align-items:center;gap:8px;padding:4px 8px;border:1px solid #ccc;height:28px}
.row i{flex:none;width:20px;height:20px}
.row .l{flex:1;min-width:0;overflow:hidden}
.row .v{flex:none;width:80px;text-align:right}
.row u{flex:none;width:40px;height:20px}
</style><div class=bar><b>One</b><b>Two</b><b>Three</b></div><div class=list id=list>`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&sb, `<div class=row id=r%d><i></i><span class=l>Item number %d</span><span class=v>%d</span><u></u><u></u></div>`, i, i, i*7%1000)
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

func BenchmarkFlexUILayout(b *testing.B) {
	doc := parseHTML(b, flexUIHTML(125))
	p := benchPage(b, doc, 1000, 700)
	if n := elementCount(p); n < 1000 {
		b.Fatalf("only %d nodes", n)
	}
	if r := rectOf(b, p, "r3"); r.W != 1000-16 || r.H != 38 {
		b.Fatalf("unexpected row geometry %v", r)
	}
	b.ReportAllocs()
	for b.Loop() {
		q := NewPage(Options{Width: 1000, Height: 700, Fonts: loadTestFonts(b)})
		if err := q.LoadDocument(doc); err != nil {
			b.Fatal(err)
		}
		q.Layout()
	}
}

// BenchmarkFlexUIRelayoutAfterTextChange measures the layout after one item's
// text changed.
func BenchmarkFlexUIRelayoutAfterTextChange(b *testing.B) {
	doc := parseHTML(b, flexUIHTML(125))
	p := benchPage(b, doc, 1000, 700)
	t := p.Tree()
	row := byID(b, p, "r60")
	label := t.NextSibling(t.FirstChild(row))
	txt := t.FirstChild(label)
	if t.Kind(txt) != NodeText {
		b.Fatal("no label text")
	}
	flip := false
	edit := func() {
		flip = !flip
		s := "Item number 60"
		if flip {
			s = "Item number 60 with a longer label"
		}
		t.SetText(txt, s)
		p.Layout()
	}
	edit()
	got := dumpGeometry(p)
	ref := newTestPage(b, flexUIHTML(125), 1000, 700)
	ref.Tree().SetText(firstTextOf(b, ref, "r60", 1), "Item number 60 with a longer label")
	ref.Layout()
	if dumpGeometry(ref) != got {
		b.Fatal("relayout after a text change differs from a full layout")
	}
	b.ReportAllocs()
	for b.Loop() {
		edit()
	}
}

func firstTextOf(tb testing.TB, p *Page, id string, child int) NodeID {
	t := p.Tree()
	n := t.FirstChild(byID(tb, p, id))
	for i := 0; i < child; i++ {
		n = t.NextSibling(n)
	}
	return t.FirstChild(n)
}

// TestIncrementalFlexNested lets flex containers and floats sit inside inline
// boxes as well.
func TestIncrementalFlexNested(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(7000+s), sets, s%2 == 0, incMode{extra: incFlex, nested: true})
	}
}

// A collapsed item takes no room along the main axis, and no gap, but its
// line keeps the cross size it had with it (CSS Flexbox 1 sections 4.4 and
// 9.4 step 10).
func TestFlexCollapsedItems(t *testing.T) {
	p := flexPage(t, `<div id=r style="display:flex;width:300px;column-gap:10px">`+
		`<div id=c style="visibility:collapse;width:50px;height:70px"></div>`+
		`<div id=a style="width:50px">a</div></div>`+
		`<div id=k style="display:flex;width:max-content;flex-direction:column">`+
		`<div style="visibility:collapse;width:80px;height:20px"></div>`+
		`<div id=b style="width:30px;height:50px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 50, 70)
	wantRect(t, p, "r", 0, 0, 300, 70)
	wantRect(t, p, "b", 0, 70, 30, 50)
	wantRect(t, p, "k", 0, 70, 80, 50)
	if got := p.Rects(byID(t, p, "c")); len(got) != 0 {
		t.Errorf("a collapsed item has boxes %v", got)
	}
	// Wrapped lines: the strut stays with the line of the item before it,
	// which the collapsed item no longer widens, so c and d share a line.
	p = flexPage(t, `<div id=r style="display:flex;flex-wrap:wrap;width:100px">`+
		`<div style="width:60px;height:10px"></div>`+
		`<div style="visibility:collapse;width:60px;height:40px"></div>`+
		`<div id=c style="width:60px;height:10px"></div>`+
		`<div id=d style="width:40px;height:10px"></div></div>`, 800)
	wantRect(t, p, "r", 0, 0, 100, 50)
	wantRect(t, p, "c", 0, 40, 60, 10)
	wantRect(t, p, "d", 60, 40, 40, 10)
	// Every item collapsed: one empty line of the largest strut.
	p = flexPage(t, `<div id=r style="display:flex;width:100px"><div style="visibility:collapse;height:25px">x</div></div>`, 800)
	wantRect(t, p, "r", 0, 0, 100, 25)
}

// Containers nested in containers that each hold a collapsed item are laid
// out twice each, not twice per level of nesting above them.
func TestFlexCollapsedNested(t *testing.T) {
	const depth = 40
	body := strings.Repeat(`<div style="display:flex"><i style="visibility:collapse">c</i>`, depth) + "x" + strings.Repeat("</div>", depth)
	p := flexPage(t, body, 800)
	if p.fpool.made > 100*depth {
		t.Errorf("%d fragments made for %d nested containers", p.fpool.made, depth)
	}
}
