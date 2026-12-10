package onerender

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// paginate loads html as a print document and paginates it at 300 by 200
// with the page's own @page rules deciding the rest.
func paginate(tb testing.TB, html string, opts PagedOptions) (*Page, *PagedDocument) {
	tb.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		tb.Fatal(err)
	}
	p := NewPage(Options{Width: 260, Height: 160, Print: true, Fonts: loadTestFonts(tb)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	if opts.Width == 0 {
		opts.Width, opts.Height = 300, 200
	}
	return p, p.Paginate(opts)
}

const pagedHead = `<style>html,body{margin:0}@page{size:300px 200px;margin:20px`

func TestPaginateSplitsBetweenBlocks(t *testing.T) {
	_, d := paginate(t, pagedHead+`}</style><div style="height:100px;break-inside:avoid">a</div><div style="height:100px;break-inside:avoid">b</div><div style="height:100px;break-inside:avoid">c</div>`, PagedOptions{})
	if len(d.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(d.Pages))
	}
	if a := d.Pages[0].Area; a != (Rect{20, 20, 260, 160}) {
		t.Errorf("page area %v", a)
	}
}

func TestPageMarginBoxesCounters(t *testing.T) {
	_, d := paginate(t, pagedHead+`;@bottom-center{content:counter(page) " of " counter(pages)}}</style><div style="height:150px;break-inside:avoid"></div><div style="height:150px;break-inside:avoid"></div>`, PagedOptions{})
	var got []string
	for _, pb := range d.Pages {
		for _, mb := range pb.MarginBoxes {
			got = append(got, mb.Name+"="+mb.Text)
		}
	}
	want := "bottom-center=1 of 2 bottom-center=2 of 2"
	if strings.Join(got, " ") != want {
		t.Errorf("margin boxes %q, want %q", got, want)
	}
}

func TestBreakToRightInsertsBlankPage(t *testing.T) {
	_, d := paginate(t, pagedHead+`}</style><div style="height:30px">a</div><div style="height:30px;break-before:right">b</div>`, PagedOptions{})
	if len(d.Pages) != 3 || !d.Pages[1].Blank || d.Pages[0].Blank || d.Pages[2].Blank {
		t.Fatalf("pages %d, blank flags %v %v %v", len(d.Pages), d.Pages[0].Blank, d.Pages[1].Blank, d.Pages[len(d.Pages)-1].Blank)
	}
}

func TestNamedPageChangesWidth(t *testing.T) {
	_, d := paginate(t, `<style>html,body{margin:0}@page{size:300px 200px;margin:0}@page wide{size:500px 200px;margin:0}</style><div style="height:40px">a</div><div style="page:wide;height:40px">b</div>`, PagedOptions{})
	if len(d.Pages) != 2 || d.Pages[0].Size[0] != 300 || d.Pages[1].Size[0] != 500 || d.Pages[1].Name != "wide" {
		t.Fatalf("pages %+v", d.Pages)
	}
}

func TestTableHeaderRepeatsOnEveryPage(t *testing.T) {
	var rows strings.Builder
	for i := 0; i < 12; i++ {
		rows.WriteString(`<tr style="height:30px"><td style="padding:0">r</td></tr>`)
	}
	p, d := paginate(t, pagedHead+`}</style><table style="border-collapse:collapse;width:100%"><thead><tr style="height:30px"><th style="padding:0">h</th></tr></thead><tbody>`+rows.String()+`</tbody></table>`, PagedOptions{})
	if len(d.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(d.Pages))
	}
	var head NodeID = NoNode
	for id := range p.tree.nodes {
		if p.tree.nodes[id].tag == "thead" {
			head = NodeID(id)
		}
	}
	if fr := d.Fragments(head); len(fr) != 3 {
		t.Errorf("header on %d pages, want 3", len(fr))
	}
}

func TestTargetCounterAndLeader(t *testing.T) {
	html := pagedHead + `}ul{margin:0;padding:0;list-style:none}li{line-height:10px;font-size:10px}.n{display:inline-block}li::before{content:leader('.')}.n::after{content:target-counter(attr(href url),page)}</style>
<ul><li><a class=n href="#t"></a></li></ul><div style="height:200px"></div><div id=t style="height:20px"></div>`
	p, d := paginate(t, html, PagedOptions{})
	var link NodeID = NoNode
	for id := range p.tree.nodes {
		if p.tree.nodes[id].tag == "a" {
			link = NodeID(id)
		}
	}
	fr := d.Fragments(link)
	if len(d.Pages) != 2 || len(fr) != 1 {
		t.Fatalf("pages %d, link fragments %v", len(d.Pages), fr)
	}
	// The leader pushes the page number to the right end of the line.
	if r := fr[0].Box; r.X+r.W < 279.9 || r.X+r.W > 280.1 {
		t.Errorf("link ends at %v, want the area's right edge 280", r.X+r.W)
	}
}

func TestPaginateBounds(t *testing.T) {
	var b strings.Builder
	b.WriteString(pagedHead + `}</style>`)
	for i := 0; i < 50; i++ {
		b.WriteString(`<div style="height:150px;break-after:page"></div>`)
	}
	_, d := paginate(t, b.String(), PagedOptions{MaxPages: 7})
	if len(d.Pages) > 7 {
		t.Errorf("%d pages with MaxPages 7", len(d.Pages))
	}
	// Deep nesting must not recurse without a bound.
	deep := pagedHead + `}</style>` + strings.Repeat("<div>", 3000) + "x" + strings.Repeat("</div>", 3000)
	_, d = paginate(t, deep, PagedOptions{})
	if len(d.Pages) == 0 {
		t.Error("no pages for a deeply nested document")
	}
}

func TestParsePageSize(t *testing.T) {
	def := [2]float64{100, 50}
	for _, c := range []struct {
		in   string
		want [2]float64
		ok   bool
	}{
		{"auto", def, true},
		{"200px 100px", [2]float64{200, 100}, true},
		{"landscape", [2]float64{100, 50}, true},
		{"portrait", [2]float64{50, 100}, true},
		{"a4 landscape", [2]float64{297 * mmPx, 210 * mmPx}, true},
		{"10px landscape", def, false},
		{"0", def, true},
		{"0 4in", def, true},
		{"4in 0", def, true},
		{"bogus", def, false},
		{"1px 2px 3px", def, false},
	} {
		got, ok := parsePageSize(c.in, def)
		if ok != c.ok || (ok && (got[0]-c.want[0] > 1e-9 || c.want[0]-got[0] > 1e-9 || got[1]-c.want[1] > 1e-9 || c.want[1]-got[1] > 1e-9)) {
			t.Errorf("size %q = %v %v, want %v %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestDistributeMarginBoxes(t *testing.T) {
	// Three automatic boxes keep the centre box centred: the outer two get
	// equal room.
	w := distribute(220, [3]boxSpec{{gen: true, maxC: 10}, {gen: true, maxC: 20}, {gen: true, maxC: 10}})
	if w[0] != w[2] || w[0]+w[1]+w[2] < 219.99 || w[1] < 109 || w[1] > 111 {
		t.Errorf("widths %v", w)
	}
	// A lone box fills the side.
	if w := distribute(220, [3]boxSpec{{gen: true, maxC: 10}}); w[0] != 220 {
		t.Errorf("lone box %v", w)
	}
}

func FuzzPaginate(f *testing.F) {
	f.Add(`@page{size:0}html{height:100%;border:2px solid}`, `<h1>x</h1>`)
	f.Add(`@page{size:0 4in}`, `<h1>x</h1>`)
	f.Add(`@page{size:300px 200px;margin:20px;@top-center{content:counter(page)}}`, `<div style="height:300px">x</div>`)
	f.Add(`@page :first{margin:1px 2%}@page wide:left{size:a4 landscape;@bottom-left{content:string(s) "x";width:3px}}h1{string-set:s content(text);page:wide}`, `<h1>t</h1><h1>u</h1>`)
	f.Add(`@page{size:-1px;margin:calc(1px + 2%);@left-top{content:leader(".") target-counter(attr(id url),page)}}`, `<div id=a style="break-after:right">y</div>`)
	f.Add(`@page{margin:4em;padding:5% 1px;border:3px dotted red;visibility:hidden}`, `<div style="contain:size;height:900px;width:5px"></div><div style="position:absolute;height:600vh"><i style="position:fixed">f</i></div>`)
	f.Add(`@layer a,b;@layer b{@page{margin:auto;width:9em;height:1px}}@page{outline:3px dashed;border:solid;@top-left{content:open-quote open-quote close-quote close-quote;margin:auto -1e9px;width:50%;height:200%;counter-reset:x 5;counter-increment:x 1e9}@right-middle{content:counter(x);height:auto;width:calc(1px+2%)}}`, `<div style="page:q;z-index:1;display:flex;flex-flow:column wrap;height:900px"><i style="z-index:2">a</i><i>b</i></div>`)
	f.Add(`@page{size:300px 200px;margin:0}.f{display:flex;flex-wrap:wrap}.i{contain:size;width:25%;height:60px}`, `<div style="height:90px"></div><div class=f><div class=i style="margin-top:20px">a</div><div class=i>b</div><div class=i style="height:150px;margin-top:20px">c</div><div class=i style="break-before:page">d</div></div>`)
	f.Add(`@page{size:200px 100px;margin:5px}table{border-spacing:0 3px}td{height:37px}`, `<table><thead><tr><th>h</th></tr></thead><tr><td>a</td></tr><tr><td>b</td></tr><tr><td style="vertical-align:bottom">c</td></tr></table><div style="position:relative"><div style="position:absolute;top:-1e6px;height:1e7px">z</div></div>`)
	f.Fuzz(func(t *testing.T, css, body string) {
		if len(css)+len(body) > 4000 {
			return
		}
		doc, err := onehtml.ParseBytes([]byte("<style>" + strings.ReplaceAll(css, "</", "<\\/") + "</style>" + body))
		if err != nil {
			return
		}
		p := NewPage(Options{Width: 260, Height: 160, Print: true, Fonts: loadTestFonts(t), Limits: Limits{MaxBoxes: 5000}})
		if p.LoadDocument(doc) != nil {
			return
		}
		p.Layout()
		d := p.Paginate(PagedOptions{Width: 300, Height: 200, MaxPages: 50})
		if len(d.Pages) > 50 {
			t.Fatalf("%d pages", len(d.Pages))
		}
		l := NewDisplayList()
		for i := range d.Pages {
			// Painting never panics; a list limit is an error, not a crash.
			_ = d.PaintPage(l, i, PaintOptions{})
		}
		d2 := (func() *PagedDocument {
			p.Layout()
			return p.Paginate(PagedOptions{Width: 300, Height: 200, MaxPages: 50})
		})()
		if len(d2.Pages) != len(d.Pages) {
			t.Fatalf("pagination is not deterministic: %d then %d pages", len(d.Pages), len(d2.Pages))
		}
	})
}

func BenchmarkPaginateReport(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<style>html,body{margin:0}@page{size:794px 1123px;margin:72px;@bottom-center{content:"Page " counter(page) " of " counter(pages)}@top-left{content:string(ch)}}h1{string-set:ch content(text);margin:0 0 12px;font-size:20px}p{margin:0 0 10px;line-height:1.4}</style>`)
	for c := 0; c < 50; c++ {
		sb.WriteString(fmt.Sprintf("<h1>Chapter %d</h1>", c))
		for i := 0; i < 12; i++ {
			sb.WriteString(`<p>The quick brown fox jumps over the lazy dog and keeps running through the long report text so that paragraphs wrap over several lines in the page area. Another sentence follows to make each paragraph longer than a few lines of body text.</p>`)
		}
	}
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	p := NewPage(Options{Width: 650, Height: 979, Print: true, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	d := p.Paginate(PagedOptions{Width: 794, Height: 1123})
	if len(d.Pages) < 45 {
		b.Fatalf("%d pages, want a report of about 50", len(d.Pages))
	}
	b.ReportAllocs()
	for b.Loop() {
		p.Layout()
		p.Paginate(PagedOptions{Width: 794, Height: 1123})
	}
}

// Margin boxes are measured in pages that are reused and edited; each box
// must keep the content of its own text, not of the box measured after it.
func TestMarginBoxContentIsPerPage(t *testing.T) {
	p := newTestPage(t, `<style>@page{size:300px 200px;margin:40px;@bottom-center{content:"Page " counter(page) " of " counter(pages)}}p{margin:0;height:100px}</style><p>a</p><p>b</p><p>c</p><p>d</p>`, 220, 120)
	d := p.Paginate(PagedOptions{Width: 300, Height: 200})
	if len(d.Pages) < 3 {
		t.Fatalf("%d pages", len(d.Pages))
	}
	for i, pg := range d.Pages {
		found := false
		for _, mb := range pg.MarginBoxes {
			if mb.Name != "bottom-center" {
				continue
			}
			found = true
			want := "Page " + itoa(i+1) + " of " + itoa(len(d.Pages))
			if mb.Text != want {
				t.Errorf("page %d: text %q, want %q", i+1, mb.Text, want)
			}
			if mb.Content == nil || len(mb.Content.Children) == 0 {
				t.Fatalf("page %d: no content", i+1)
			}
			var got string
			var walk func(f *Fragment)
			walk = func(f *Fragment) {
				if f.Kind == FragText {
					got += f.Text
				}
				for _, c := range f.Children {
					walk(c)
				}
			}
			walk(mb.Content)
			if got != want {
				t.Errorf("page %d: content text %q, want %q", i+1, got, want)
			}
		}
		if !found {
			t.Errorf("page %d has no bottom-center box", i+1)
		}
	}
}

func itoa(n int) string { return fmt.Sprint(n) }

// Many flex lines that each push an item to the next page stay bounded: the
// number of pushes is limited, and pagination finishes within the page limit.
func TestPaginateManyFlexPushesIsBounded(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<style>@page{size:300px 100px;margin:0}body{margin:0}.f{display:flex;height:60px}.i{contain:size;width:20%;height:30px}.j{contain:size;width:20%;height:60px;margin-top:10px}</style>`)
	for i := 0; i < 700; i++ {
		sb.WriteString(`<div class=f><div class=i>a</div><div class=j>b</div></div>`)
	}
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 300, Height: 100, Print: true, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	d := p.Paginate(PagedOptions{Width: 300, Height: 100, MaxPages: 400})
	if len(d.Pages) > 400 || len(d.Pages) < 2 {
		t.Fatalf("%d pages", len(d.Pages))
	}
}

func TestZeroPageSizeUsesTheDefault(t *testing.T) {
	// A page size with a zero side is the initial size, as with auto.
	for _, size := range []string{"0", "0 4in", "4in 0"} {
		_, d := paginate(t, `<style>@page{size:`+size+`}</style><h1>x</h1>`, PagedOptions{Width: 300, Height: 200})
		if len(d.Pages) == 0 || d.Pages[0].Size != [2]float64{300, 200} {
			t.Errorf("size %q: pages %v", size, d.Pages)
		}
	}
}

// Three auto boxes on one side that all need no room share it in thirds, so
// the centre box does not take half.
func TestDistributeMarginBoxesAllEmptyShareEqually(t *testing.T) {
	w := distribute(450, [3]boxSpec{{gen: true}, {gen: true}, {gen: true}})
	for i, v := range w {
		if v != 150 {
			t.Fatalf("widths = %v, want 150 each (box %d)", w, i)
		}
	}
}

// A margin box with a content height takes the height of its text at the
// width it was given, not the whole page margin.
func TestPageMarginBoxContentHeight(t *testing.T) {
	_, d := paginate(t, pagedHead+`;@top-left{content:"x";height:max-content;margin-bottom:auto;font:10px/10px sans-serif;background:red}}</style><div>a</div>`, PagedOptions{})
	for _, mb := range d.Pages[0].MarginBoxes {
		if mb.Name == "top-left" {
			if mb.Rect.H != 10 {
				t.Fatalf("height = %v, want 10", mb.Rect.H)
			}
			return
		}
	}
	t.Fatal("no top-left margin box")
}

// A fixed side box smaller than the auto one on the other side does not
// decide the centre box's room: the two sides flex as one imaginary box.
func TestDistributeMarginBoxesSmallFixedSide(t *testing.T) {
	w := distribute(320, [3]boxSpec{{gen: true, minC: 96, maxC: 96}, {gen: true, minC: 64, maxC: 64}, {gen: true, fixed: true, fixedV: 32}})
	if w[1] != 80 || w[0] != 120 || w[2] != 32 {
		t.Fatalf("widths = %v, want [120 80 32]", w)
	}
}

// A corner box with content sizes and auto margins is centred in its corner
// at the size of its text.
func TestPageCornerBoxContentSize(t *testing.T) {
	_, d := paginate(t, pagedHead+`;margin:50px;@top-left-corner{content:"x";margin:auto;width:fit-content;height:fit-content;font:10px/10px sans-serif;background:red}}</style><div>a</div>`, PagedOptions{})
	for _, mb := range d.Pages[0].MarginBoxes {
		if mb.Name == "top-left-corner" {
			if mb.Rect.W > 15 || mb.Rect.H != 10 || mb.Rect.X < 20 {
				t.Fatalf("corner box = %v, want a 10px-high box about 6px wide, centred", mb.Rect)
			}
			return
		}
	}
	t.Fatal("no corner box")
}

// Margin boxes paint by z-index: below zero under the canvas background, the
// rest over it.
func TestPageMarginBoxZIndexOrder(t *testing.T) {
	_, d := paginate(t, pagedHead+`;@top-left{content:"";width:50px;height:20px;background:rgb(0,0,255);z-index:-1}@top-right{content:"";width:50px;height:20px;background:rgb(0,255,0)}}body{background:rgb(255,0,0)}</style><div style="height:40px"></div>`, PagedOptions{})
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	at := map[string]int{}
	for i, it := range l.Items() {
		if it.Kind != ItemFillRect {
			continue
		}
		switch c := it.Paint.Color; {
		case c.B == 1 && c.R == 0:
			at["under"] = i
		case c.R == 1 && c.G == 0:
			at["content"] = i
		case c.G == 1 && c.R == 0:
			at["over"] = i
		}
	}
	if len(at) != 3 || !(at["under"] < at["content"] && at["content"] < at["over"]) {
		t.Fatalf("paint positions %v, want under < content < over", at)
	}
}
