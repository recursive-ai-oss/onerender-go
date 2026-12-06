package onerender

import (
	"math"
	"strings"
	"testing"
)

// stripOf builds a strip of block paragraphs, each a list of lines of the
// given height, for the fragmentation engine.
func stripOf(lineH float64, orphans, widows int, paras ...int) *Fragment {
	root := &Fragment{Kind: FragBox, Box: &Box{Style: NewStyle()}}
	y := 0.0
	for _, n := range paras {
		st := NewStyle()
		st.Orphans, st.Widows = orphans, widows
		p := &Fragment{Kind: FragBox, Box: &Box{Kind: BoxBlock, Style: st}, Y: y, H: float64(n) * lineH}
		for i := 0; i < n; i++ {
			p.Children = append(p.Children, &Fragment{Kind: FragLine, Y: float64(i) * lineH, H: lineH})
		}
		root.Children = append(root.Children, p)
		y += p.H
	}
	root.H = y
	return root
}

func cutEnds(cuts []Cut) []float64 {
	var out []float64
	for _, c := range cuts {
		out = append(out, c.End)
	}
	return out
}

func sameFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-6 {
			return false
		}
	}
	return true
}

func TestSliceBreaksBetweenLines(t *testing.T) {
	fr := CollectBreaks(stripOf(20, 1, 1, 7), FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 70 }, 10)
	if got, want := cutEnds(cuts), []float64{60, 120, 140}; !sameFloats(got, want) {
		t.Errorf("cuts end at %v, want %v", got, want)
	}
}

func TestSliceOrphansAndWidowsCountPerFragmentainer(t *testing.T) {
	// CSS Fragmentation 3 section 3.3: orphans and widows count the lines
	// in the fragmentainer. Seven lines cannot give every fragment three,
	// so the rule is dropped and the lines fill the columns.
	fr := CollectBreaks(stripOf(20, 3, 3, 7), FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 70 }, 10)
	if got, want := cutEnds(cuts), []float64{60, 120, 140}; !sameFloats(got, want) {
		t.Errorf("cuts end at %v, want %v", got, want)
	}
	// Eight lines in columns of 3 can honour it: 3, 3, then 2 would leave a
	// widow short, so the second column gives one up.
	fr = CollectBreaks(stripOf(20, 2, 2, 8), FragmentColumns, 32)
	cuts = fr.Slice(func(int) float64 { return 70 }, 10)
	if got, want := cutEnds(cuts), []float64{60, 120, 160}; !sameFloats(got, want) {
		t.Errorf("cuts end at %v, want %v", got, want)
	}
}

func TestSliceForcedBreak(t *testing.T) {
	root := stripOf(20, 1, 1, 2, 2)
	root.Children[1].Box.Style.BreakBefore = BreakColumn
	fr := CollectBreaks(root, FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 100 }, 10)
	if len(cuts) != 2 || !cuts[0].Forced || cuts[0].End != 40 || cuts[1].Start != 40 {
		t.Errorf("cuts = %+v, want a forced break at 40", cuts)
	}
}

func TestSliceAvoidInside(t *testing.T) {
	root := stripOf(20, 1, 1, 3, 3)
	root.Children[1].Box.Style.BreakInside = BreakAvoid
	fr := CollectBreaks(root, FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 100 }, 10)
	// The second block does not fit after the first; it moves whole.
	if got, want := cutEnds(cuts), []float64{60, 120}; !sameFloats(got, want) {
		t.Errorf("cuts end at %v, want %v", got, want)
	}
}

func TestSliceBounded(t *testing.T) {
	// A strip far taller than the fragmentainers cannot make more than the
	// limit of them.
	fr := CollectBreaks(stripOf(20, 1, 1, 1000), FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 20 }, 7)
	if len(cuts) != 7 {
		t.Errorf("got %d cuts, want the limit 7", len(cuts))
	}
	if fr2 := CollectBreaks(stripOf(20, 1, 1, 10), FragmentColumns, 32); len(fr2.Slice(func(int) float64 { return 0 }, 5)) > 5 {
		t.Error("zero-height fragmentainers must not loop")
	}
}

func TestBalance(t *testing.T) {
	fr := CollectBreaks(stripOf(20, 1, 1, 9), FragmentColumns, 32)
	h := fr.Balance(3, 1000)
	if h != 60 {
		t.Errorf("Balance(3) = %v, want 60 (three lines a column)", h)
	}
	if got := fr.Balance(3, 40); got != 40 {
		t.Errorf("Balance with a 40px limit = %v, want the limit", got)
	}
	if got := fr.Balance(1, 1000); got != 180 {
		t.Errorf("Balance(1) = %v, want the strip length", got)
	}
}

func TestApplyCutsKeepsLinesAndMarksContinuation(t *testing.T) {
	root := stripOf(20, 1, 1, 5)
	fr := CollectBreaks(root, FragmentColumns, 32)
	cuts := fr.Slice(func(int) float64 { return 60 }, 10)
	parts := ApplyCuts(root, cuts, func(int) float64 { return 60 }, 32)
	if len(parts) != 2 {
		t.Fatalf("got %d parts, want 2", len(parts))
	}
	p0, p1 := parts[0][0], parts[1][0]
	if len(p0.Children) != 3 || len(p1.Children) != 2 || !p0.Continued || !p1.Resumed {
		t.Errorf("paragraph split into %d and %d lines (continued %v, resumed %v)", len(p0.Children), len(p1.Children), p0.Continued, p1.Resumed)
	}
}

const mcCSS = `body{margin:0;font:16px/20px "Liberation Sans"}p{margin:0}`

func TestMulticolBalancedColumns(t *testing.T) {
	// CSS Multi-column 1 section 7: with column-fill: balance the columns
	// get about the same height.
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="width:300px;column-count:3;column-gap:0"><p id=a>`+strings.Repeat("word ", 60)+`</p></div>`, 600, 600)
	m := rectOf(t, p, "m")
	if m.W != 300 || m.H < 60 || m.H > 200 {
		t.Errorf("container = %v", m)
	}
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) != 3 {
		t.Fatalf("paragraph has %d fragments, want 3 (one per column)", len(rs))
	}
	for i, r := range rs {
		if math.Abs(r.X-float64(i)*100) > 0.5 || math.Abs(r.W-100) > 0.5 {
			t.Errorf("fragment %d = %v, want x=%d w=100", i, r, i*100)
		}
	}
}

func TestMulticolFillAutoOverflowsToExtraColumns(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div id=m style="width:200px;column-count:2;column-gap:10px;column-fill:auto;height:40px"><p id=a>`+strings.Repeat("word ", 40)+`</p></div>`, 600, 600)
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) < 3 {
		t.Fatalf("paragraph has %d fragments, want columns past the second", len(rs))
	}
	if rs[2].X <= 200 {
		t.Errorf("third fragment at x=%v, want it beyond the container", rs[2].X)
	}
}

func TestMulticolSpanAll(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:300px;column-count:3;column-gap:0"><p>`+strings.Repeat("a ", 30)+`</p><h2 id=h style="column-span:all;margin:0;height:30px">t</h2><p id=b>`+strings.Repeat("b ", 30)+`</p></div>`, 600, 600)
	h := rectOf(t, p, "h")
	if h.X != 0 || h.W != 300 || h.H != 30 {
		t.Errorf("spanner = %v, want the full width", h)
	}
	if b := rectOf(t, p, "b"); b.Y < h.Y+h.H {
		t.Errorf("content after the spanner starts at %v, above its end %v", b.Y, h.Y+h.H)
	}
}

func TestMulticolRTLStartsAtTheRight(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:300px;column-count:3;column-gap:0;direction:rtl"><p id=a>`+strings.Repeat("word ", 60)+`</p></div>`, 600, 600)
	rs := p.Rects(byID(t, p, "a"))
	if len(rs) < 2 || !(rs[0].X > rs[1].X) {
		t.Errorf("fragments %v: the first column should be the rightmost", rs)
	}
}

func TestMulticolBreakValues(t *testing.T) {
	p := newTestPage(t, `<style>`+mcCSS+`</style><div style="width:200px;column-count:2;column-gap:0"><p id=a>one</p><p id=b style="break-before:column">two</p></div>`, 600, 600)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if b.X != 100 || a.X != 0 || b.Y != a.Y {
		t.Errorf("a=%v b=%v: break-before: column should start b in the second column", a, b)
	}
}

func TestMulticolDeepNestingIsBounded(t *testing.T) {
	src := strings.Repeat(`<div style="columns:2">`, 300) + "x" + strings.Repeat("</div>", 300)
	p := newTestPage(t, "<style>"+mcCSS+"</style>"+src, 400, 400)
	checkGeometry(t, p)
}

func FuzzMulticol(f *testing.F) {
	f.Add(`<div class=c><p>a b c d e f g</p><h2>t</h2><p>h i j k l m n</p><div class=f>x</div></div>`, `.c{columns:3 40px;column-gap:5px;column-rule:2px solid;height:60px}h2{column-span:all}.f{float:left;height:90px}p{orphans:3;widows:3}`, 300.0, 200.0)
	f.Add(`<div class=c><p>a</p><p>b</p></div>`, `.c{column-count:1e9;column-width:1e-9px;column-gap:1e30px;column-fill:auto;height:1px}p{break-before:column;break-after:avoid-column;break-inside:avoid;border:1e9px solid}`, 100.0, 100.0)
	f.Add(`<div class=c><div class=c><div class=c>x y z</div></div></div>`, `.c{columns:2;direction:rtl;box-decoration-break:clone;padding:3px;border:2px solid}`, 400.0, 400.0)
	f.Add(`<span><a>foo</a></span>`, `html,body,span{column-count:2}span{display:table}a{vertical-align:10000000000000000em}`, 800.0, 600.0)
	f.Add(`<span><a>foo</a></span>`, `html,body,span{column-count:2}span{display:table;border-collapse:collapse;border:1px solid black}a{vertical-align:1e300em}`, 800.0, 600.0)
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

func FuzzSlice(f *testing.F) {
	f.Add(7, 3, 3, 70.0, 5)
	f.Add(100, 1, 1, 1e-9, 100000)
	f.Add(1, 1<<30, 1<<30, 1e300, 3)
	f.Fuzz(func(t *testing.T, lines, orphans, widows int, size float64, maxN int) {
		if lines < 0 || lines > 400 || math.IsNaN(size) {
			return
		}
		root := stripOf(20, orphans, widows, lines)
		fr := CollectBreaks(root, FragmentColumns, 32)
		cuts := fr.Slice(func(int) float64 { return size }, maxN)
		if len(cuts) > maxFragmentainers {
			t.Fatalf("%d cuts", len(cuts))
		}
		prev := 0.0
		for _, c := range cuts {
			if c.Start+1e-6 < prev || c.End+1e-6 < c.Start && !math.IsInf(c.End, 0) {
				t.Fatalf("cuts out of order: %+v", cuts)
			}
			prev = c.Start
		}
		fr.Balance(3, size)
	})
}

func BenchmarkMulticolLayout(b *testing.B) {
	html := `<style>` + mcCSS + `</style><div style="width:900px;column-count:3;column-gap:20px">` + strings.Repeat(`<p style="margin:0 0 8px">`+strings.Repeat("lorem ipsum dolor sit amet ", 12)+`</p>`, 120) + `</div>`
	doc := parseHTML(b, html)
	p := NewPage(Options{Width: 1000, Height: 800, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	if len(p.Rects(NodeID(0))) == 0 && p.Root() == nil {
		b.Fatal("no layout")
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := p.LoadDocument(doc); err != nil {
			b.Fatal(err)
		}
		p.Layout()
	}
}

func BenchmarkFragmentSlice(b *testing.B) {
	root := stripOf(20, 2, 2, 5000, 5000)
	fr := CollectBreaks(root, FragmentColumns, 32)
	b.ReportAllocs()
	for b.Loop() {
		fr.Slice(func(int) float64 { return 400 }, 100000)
	}
}
