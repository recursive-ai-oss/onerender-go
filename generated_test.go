package onerender

import (
	"math"
	"sort"
	"strings"
	"testing"
)

// pageText joins the text of every text fragment of a laid-out page in
// reading order (top to bottom, then left to right), so generated text can
// be read back.
func pageText(p *Page) string {
	type piece struct {
		x, y float64
		s    string
	}
	var ps []piece
	var walk func(f *Fragment, ox, oy float64)
	walk = func(f *Fragment, ox, oy float64) {
		x, y := ox+f.X, oy+f.Y
		if f.Kind == FragText {
			ps = append(ps, piece{x, y, f.Text})
		}
		for _, c := range f.Children {
			walk(c, x, y)
		}
	}
	walk(p.Root(), 0, 0)
	sort.SliceStable(ps, func(i, j int) bool {
		if math.Abs(ps[i].y-ps[j].y) > 0.5 {
			return ps[i].y < ps[j].y
		}
		return ps[i].x < ps[j].x
	})
	var sb strings.Builder
	for _, q := range ps {
		sb.WriteString(q.s)
	}
	return sb.String()
}

func TestCountersNestedAndScoped(t *testing.T) {
	// CSS Lists 3 section 4.4: counter-reset on a nested list makes a new
	// counter, counters() joins the values of every counter in scope.
	p := newTestPage(t, `<style>ol{counter-reset:n;list-style:none;margin:0;padding:0}li{counter-increment:n}
li::before{content:counters(n,".") " "}</style><ol><li>a<ol><li>b</li><li>c</li></ol></li><li>d</li></ol>`, 400, 300)
	if got, want := pageText(p), "1 a1.1 b1.2 c2 d"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestCounterSetReversedAndStyles(t *testing.T) {
	p := newTestPage(t, `<style>.x{counter-reset:k 3}.x i{counter-increment:k 2}.x i::before{content:counter(k,upper-roman) counter(k,lower-alpha) "|"}</style>
<div class=x><i></i><i></i></div><ol reversed start=5><li>a<li>b</ol>`, 400, 300)
	got := pageText(p)
	// k is 5 then 7: V/e and VII/g; the reversed list counts 5, 4.
	if !strings.Contains(got, "Ve|VIIg|") {
		t.Errorf("text = %q, want it to contain %q", got, "Ve|VIIg|")
	}
	if !strings.Contains(got, "5. a") || !strings.Contains(got, "4. b") {
		t.Errorf("reversed list markers missing from %q", got)
	}
}

func TestCounterValueText(t *testing.T) {
	for _, c := range []struct {
		n     int
		style string
		want  string
	}{
		{1994, "lower-roman", "mcmxciv"},
		{1994, "upper-roman", "MCMXCIV"},
		{27, "lower-alpha", "aa"},
		{3, "upper-latin", "C"},
		{7, "decimal-leading-zero", "07"},
		{-3, "decimal", "-3"},
		{2, "lower-greek", "β"},
	} {
		got, ok := counterValueText(c.n, c.style)
		if !ok || got != c.want {
			t.Errorf("counterValueText(%d, %q) = %q, %v; want %q", c.n, c.style, got, ok, c.want)
		}
	}
	// lower-alpha has no representation of 0: the decimal fallback applies.
	if got, _ := counterValueText(0, "lower-alpha"); got != "0" {
		t.Errorf("counterValueText(0, lower-alpha) = %q, want the decimal fallback", got)
	}
}

func TestQuotesNest(t *testing.T) {
	p := newTestPage(t, `<style>q{quotes:"<" ">" "[" "]"}</style><q>a<q>b<q>c</q></q></q><q style="quotes:none">n</q>`, 400, 300)
	// The third level reuses the last pair.
	if got, want := pageText(p), "<a[b[c]]>n"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestContentAttrAndStrings(t *testing.T) {
	p := newTestPage(t, `<style>a::after{content:" (" attr(href) ")"}b::before{content:"\201C" "x" "\201D"}</style><a href="/u">l</a><b></b>`, 400, 300)
	if got, want := pageText(p), "l (/u)“x”"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestParseContent(t *testing.T) {
	for _, c := range []struct {
		in string
		ok bool
	}{
		{`"a" counter(x) counters(y, ".") attr(href) open-quote`, true},
		{`url(a.png) "b"`, true},
		{`"unterminated`, false},
		{`counters(a)`, false},
		{``, false},
	} {
		if _, ok := parseContent(c.in); ok != c.ok {
			t.Errorf("parseContent(%q) ok = %v, want %v", c.in, ok, c.ok)
		}
	}
}

func TestListMarkerOutsideAndInside(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}ul{margin:0;padding:0 0 0 40px}</style>
<ul><li id=a>one</li><li id=b style="list-style-position:inside">two</li><li id=c style="list-style:none">three</li></ul>`, 400, 300)
	a, b, c := rectOf(t, p, "a"), rectOf(t, p, "b"), rectOf(t, p, "c")
	if a.X != 40 || b.X != 40 || c.X != 40 {
		t.Errorf("list items start at %v %v %v, want 40", a.X, b.X, c.X)
	}
	// An inside marker takes room in the line; an outside one does not.
	ta := p.TextRects(textChild(t, p, "a"))
	tb := p.TextRects(textChild(t, p, "b"))
	if len(ta) != 1 || len(tb) != 1 || !(tb[0].X > ta[0].X+1) {
		t.Errorf("text starts at %v and %v; the inside marker should push the second right", ta, tb)
	}
}

func textChild(t *testing.T, p *Page, id string) NodeID {
	t.Helper()
	tr := p.Tree()
	for c := tr.FirstChild(byID(t, p, id)); c != NoNode; c = tr.NextSibling(c) {
		if tr.Kind(c) == NodeText {
			return c
		}
	}
	t.Fatalf("#%s has no text child", id)
	return NoNode
}

func TestFirstLetterAndFirstLine(t *testing.T) {
	// A first-line font-size makes the first line taller (CSS Pseudo-Elements
	// 4 section 3.1); a floated first-letter takes the line's left edge.
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px "Liberation Sans"}p{width:200px;margin:0}
#a::first-line{font-size:28px;line-height:40px}#b::first-letter{float:left;font-size:40px;line-height:40px}</style>
<p id=a>Lorem ipsum dolor sit amet consectetur adipiscing elit sed do</p>
<p id=b>Lorem ipsum dolor sit amet consectetur adipiscing elit sed do</p>`, 800, 600)
	a := rectOf(t, p, "a")
	if a.H < 40+20 || a.H > 40+20*3 {
		t.Errorf("first-line paragraph height = %v; the first line should be 40 and the rest 20 each", a.H)
	}
	tb := p.TextRects(textChild(t, p, "b"))
	// The letter is a text box of the node too (as when it is not floated);
	// the rest of the text starts right of it.
	if len(tb) < 3 || tb[0].X != 0 || tb[1].X < 20 {
		t.Errorf("text of the floated first-letter paragraph starts at %v, want the letter first and the rest right of it", tb)
	}
}

func TestEmptyBlocksWithInlineContentCollapseThrough(t *testing.T) {
	// CSS 2.2 section 8.3.1: a block whose only content is an empty inline
	// box has no line boxes, so its margins collapse through it.
	p := newTestPage(t, `<style>body{margin:0}div{margin-bottom:4px}</style>
<div id=a>x</div><div id=b><span></span></div><div id=c><span></span></div><div id=d>y</div>`, 400, 300)
	b, c, d := rectOf(t, p, "b"), rectOf(t, p, "c"), rectOf(t, p, "d")
	if b.H != 0 || c.H != 0 || b.Y != c.Y {
		t.Errorf("empty blocks b=%v c=%v should both be empty and adjoin", b, c)
	}
	if d.Y != b.Y {
		t.Errorf("d starts at %v; the adjoining margins collapse to one gap, so it should sit where b is (%v)", d.Y, b.Y)
	}
}

func TestBlockInInlineRects(t *testing.T) {
	// CSS 2.2 section 9.2.1.1: an inline box split by a block reports the
	// anonymous block between its pieces as a rectangle of its own.
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px "Liberation Sans"}</style>
<div style="width:200px"><span id=s>a<div style="height:30px;width:80px"></div>b</span></div>`, 400, 300)
	rs := p.Rects(byID(t, p, "s"))
	if len(rs) != 3 {
		t.Fatalf("span rects = %v, want 3", rs)
	}
	if rs[1].W != 200 || rs[1].H != 30 {
		t.Errorf("middle rect = %v, want the width of the container and the block's height", rs[1])
	}
}

func TestAspectRatioSizing(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}div{aspect-ratio:2/1}</style><div style="width:300px">
<div id=a style="height:50px"></div><div id=b style="max-height:50px"></div><div id=c style="display:inline-block;height:20px"></div></div>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 100, 50)
	wantRect(t, p, "b", 0, 50, 100, 50)
	if r := rectOf(t, p, "c"); r.W != 40 || r.H != 20 {
		t.Errorf("inline-block = %v, want 40x20", r)
	}
}

func TestClosedDetailsShowsSummaryOnly(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/20px "Liberation Sans"}</style><details id=d><summary>s</summary><p id=hidden>x</p></details><details id=o open><summary>s</summary><p id=shown>x</p></details>`, 400, 300)
	if r, ok := p.BoundingClientRect(byID(t, p, "hidden")); ok && r.H > 0 {
		t.Errorf("content of a closed details has a box %v", r)
	}
	if r := rectOf(t, p, "shown"); r.H == 0 {
		t.Error("content of an open details has no box")
	}
}

func TestRangeInputDefaultSize(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}input{display:block;margin:0}</style><input id=r type=range>`, 400, 300)
	wantRect(t, p, "r", 0, 0, 129, 16)
}

func TestReplacedWithoutRatio(t *testing.T) {
	// An iframe has no intrinsic ratio: width alone leaves the height at 150.
	p := newTestPage(t, `<style>body{margin:0}iframe{display:block;border:0}</style><iframe id=f style="width:200px"></iframe>`, 400, 400)
	wantRect(t, p, "f", 0, 0, 200, 150)
}

func TestMarkerFollowsDisplayChange(t *testing.T) {
	// A list item that stops being one loses its marker, also when it sits
	// where no layout visits it.
	doc := parseHTML(t, `<body><div style="display:none"><ul><li id=i>x</li></ul></div></body>`)
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	li := byID(t, p, "i")
	if p.Tree().PseudoNode(li, PseudoMarker) == NoNode {
		t.Fatal("a list item has no marker node")
	}
	ed := doc.Edit()
	if err := ed.SetAttribute(nodeAt(doc, []int{1, 0, 0, 0}), "style", "display:block"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if p.Tree().PseudoNode(byID(t, p, "i"), PseudoMarker) != NoNode {
		t.Error("a block that is no longer a list item kept its marker")
	}
}

// incGenerated are declarations that add generated content and counters;
// the property test draws them on top of the usual ones.
var incGenerated = []string{
	"counter-increment:k", "counter-reset:k 2", "counter-set:k 7", "display:list-item",
	"list-style:inside", "list-style:none", "list-style-type:upper-roman", "quotes:'<' '>'",
	"columns:2", "column-count:3;column-gap:6px;height:80px", "column-span:all", "break-before:column",
	"orphans:3;widows:3", "box-decoration-break:clone",
}

const incSheetGenerated = `.c0::before{content:counter(k) ". "}.c1::after{content:" " counters(k,"-")}.c2::before{content:open-quote attr(class)}` +
	`.c3::after{content:close-quote;display:block}.c1::first-letter{font-size:20px}.c2::first-line{font-size:18px}.c0{counter-increment:k}`

func TestIncrementalGenerated(t *testing.T) {
	incrementalMode(t, 7000, true, incMode{extra: incGenerated, sheet: incSheetGenerated})
}

func TestFirstLetterLenPunctuation(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.2: punctuation on both sides of the
	// letter, but an opening bracket or a dash after it starts the next word.
	for in, want := range map[string]string{
		"T)est": "T)", ")T)est": ")T)", "\"Hi.\" x": "\"H", "T est": "T", "A.": "A.",
		// Punctuation with no letter after it in the text is the letter itself.
		"\"(": "\"(", "“": "“",
		"T(rail": "T", "T–rail": "T", "–Test": "–T", "_T_est": "_T_",
		"« T »est": "« T", "T .est": "T .", "T est": "T",
	} {
		if got := firstLetterLen([]byte(in), ""); got != len(want) {
			t.Errorf("firstLetterLen(%q) = %q, want %q", in, in[:got], want)
		}
	}
}

func TestFirstLetterLenUnits(t *testing.T) {
	// A mark stays with the punctuation it follows; a conjunct is one letter;
	// a control character is the letter itself; "ij" is a digraph in Dutch.
	for _, c := range []struct{ in, lang, want string }{
		{"\u104e\u0300T\u0300\u104e\u0300est", "", "\u104e\u0300T\u0300\u104e\u0300"},
		{"\u0938\u094d\u0925\u0932", "hi", "\u0938\u094d\u0925"},
		{"\u0937\u094d\u0915\u094d\u0930\u0938", "hi", "\u0937\u094d\u0915\u094d\u0930"},
		{"\u0915\u094d\u0932\u093e\u0938", "hi", "\u0915\u094d\u0932\u093e"},
		{"\vTest", "", "\v"},
		{"IJsel", "nl", "IJ"}, {"ijsel", "nl-NL", "ij"}, {"“IJsel”", "nl", "“IJ"},
		{"IJsel", "en", "I"}, {"Ijsel", "nl", "I"},
	} {
		if got := firstLetterLen([]byte(c.in), c.lang); got != len(c.want) {
			t.Errorf("firstLetterLen(%q, %q) = %q, want %q", c.in, c.lang, c.in[:got], c.want)
		}
	}
}

func TestFirstLetterPunctuationMatchesSpan(t *testing.T) {
	// CSS Pseudo-Elements 4 section 3.2: the letter and the punctuation on
	// both sides of it lay out like an inline box wrapped around them.
	p := newTestPage(t, `<style>body{margin:0;font:16px "Liberation Serif"}
#a::first-letter,#b span{font-size:36px;line-height:2}</style>
<div id=a>)T)est</div><div id=b><span>)T)</span>est</div>`, 800, 600)
	a := p.TextRects(textChild(t, p, "a"))
	b := p.TextRects(textChild(t, p, "b"))
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	_, _ = a, b
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var runs []Rect
	for _, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			runs = append(runs, it.Root)
		}
	}
	if len(runs) != 4 {
		t.Fatalf("%d glyph runs, want 4", len(runs))
	}
	for k := 0; k < 2; k++ {
		want := runs[2+k]
		want.Y -= rb.Y
		if runs[k] != want {
			t.Errorf("run %d = %v, want %v as drawn inside the inline box", k, runs[k], want)
		}
	}
	if ra.H != rb.H {
		t.Errorf("heights %v and %v differ", ra.H, rb.H)
	}
}
