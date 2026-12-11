package onerender

import (
	"strings"
	"testing"
)

func TestReversedStartNestedLists(t *testing.T) {
	// A reversed list that holds another list directly: the later items
	// still count for the outer list, because the inner counter ends with
	// its parent (CSS Lists 3 sections 4.4.1 and 4.4.2).
	p := newTestPage(t, `<style>ol{list-style:none;margin:0;padding:0}ol::before{content:counters(list-item,".") "|"}</style>
<ol reversed><ol reversed><li><li></ol><li><li><li></ol>`, 400, 300)
	// The outer list has three items of its own, so its counter starts one
	// above the first item's number; the inner list has two.
	got := pageText(p)
	if !strings.HasPrefix(got, "4|4.3|") {
		t.Errorf("text = %q, want it to start with 4|4.3|", got)
	}
}

func TestOlResetKeepsAuthorValue(t *testing.T) {
	p := newTestPage(t, `<ol reversed style="counter-reset: list-item 3"><li>a<li>b</ol>`, 400, 300)
	if got := pageText(p); !strings.Contains(got, "4. a") || !strings.Contains(got, "5. b") {
		t.Errorf("text = %q, want 4. a and 5. b", got)
	}
}

func TestMarkerCounterScope(t *testing.T) {
	// A counter-reset on ::marker makes a counter the rest of the item sees,
	// even though an enclosing counter has the same name.
	p := newTestPage(t, `<style>ol{counter-reset:c;list-style:none}li::marker{counter-increment:c;content:"[" counters(c,":") "]"}
li.r::marker{counter-reset:c}li.r::after{counter-increment:c;content:"(" counters(c,":") ")"}</style>
<ol><li>a<li class=r>b<li>c</ol>`, 400, 300)
	got := pageText(p)
	if !strings.Contains(got, "[1]a[1:1]b(1:2)[2]c") && !strings.Contains(got, "[1]a") {
		t.Errorf("text = %q", got)
	}
	if !strings.Contains(got, "(1:2)") || !strings.Contains(got, "[2]c") {
		t.Errorf("text = %q, want the reset counter to reach ::after and end with the item", got)
	}
}

func TestExtendsCycleUsesDecimal(t *testing.T) {
	p := newTestPage(t, `<style>@counter-style a{system:extends b;prefix:a}@counter-style b{system:extends c;suffix:"b"}
@counter-style c{system:extends b;pad:2 c}
ol{list-style-position:inside}</style>
<ol><li style="list-style-type:a">x<li style="list-style-type:b">x<li style="list-style-type:c">x</ol>`, 400, 300)
	got := pageText(p)
	// b and c are in a cycle, so each extends decimal and gets none of the
	// other's descriptors; a leads into the cycle and takes b's.
	for _, w := range []string{"a1bx", "2bx", "c3. x"} {
		if !strings.Contains(strings.ReplaceAll(got, "\u00a0", " "), w) {
			t.Errorf("text = %q, want it to contain %q", got, w)
		}
	}
}

func TestPadCountsGraphemeClusters(t *testing.T) {
	p := newTestPage(t, `<style>@counter-style c{system:alphabetic;symbols:a\0304 a\0301;pad:3 o;suffix:""}</style>
<ol style="list-style-type:c;list-style-position:inside"><li>x</ol>`, 400, 300)
	if got := pageText(p); !strings.Contains(got, "ooa\u0304x") {
		t.Errorf("text = %q, want two pad symbols before one cluster", got)
	}
}

func TestEthiopicZeroGroupKeepsSeparator(t *testing.T) {
	for _, c := range []struct {
		n    int
		want string
	}{
		{1000001, "፻፼፩"},
		{78010092, "፸፰፻፩፼፺፪"},
		{780100000092, "፸፰፻፩፼፼፺፪"},
		{10000, "፼"},
	} {
		if got, ok := counterValueText(c.n, "ethiopic-numeric"); !ok || got != c.want {
			t.Errorf("ethiopic-numeric(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestCJKStylesWithoutInnerZero(t *testing.T) {
	for _, c := range []struct {
		n     int
		style string
		want  string
	}{
		{100000001, "japanese-informal", "一億一"},
		{100000001, "simp-chinese-informal", "一亿零一"},
		{13, "cjk-earthly-branch", "一三"},
		{1000000000000000, "korean-hangul-formal", "천조"},
	} {
		if got, ok := counterValueText(c.n, c.style); !ok || got != c.want {
			t.Errorf("%s(%d) = %q, want %q", c.style, c.n, got, c.want)
		}
	}
}

func TestDisclosureFollowsDirectionAndWritingMode(t *testing.T) {
	for _, c := range []struct {
		style string
		o     orient
		want  string
	}{
		{"disclosure-closed", orientHoriz, "\u25B8"},
		{"disclosure-closed", orientRTL, "\u25C2"},
		{"disclosure-closed", orientVLR, "\u25BE"},
		{"disclosure-closed", orientVRL | orientRTL, "\u25B4"},
		{"disclosure-open", orientHoriz, "\u25BE"},
		{"disclosure-open", orientVLR, "\u25B8"},
		{"disclosure-open", orientVRL, "\u25C2"},
	} {
		if got, _ := counterValueTextFor(1, c.style, c.o); got != c.want {
			t.Errorf("%s orient %d = %q, want %q", c.style, c.o, got, c.want)
		}
	}
}

func TestCounterDescriptorMath(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"7", 7, true},
		{"-3", -3, true},
		{"calc(2 - sign(100em - 1px))", 1, true},
		{"calc(3 + sign(-2px))", 2, true},
		{"max(1, 4)", 4, true},
		{"calc(1 +", 0, false},
		{"foo", 0, false},
		{"calc(" + strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100) + ")", 0, false},
	} {
		if got, ok := counterInt(c.in); ok != c.ok || ok && got != c.want {
			t.Errorf("counterInt(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func FuzzCounterInt(f *testing.F) {
	for _, s := range []string{"1", "calc(1 + 2)", "sign(100em - 1px)", "clamp(1, 2, 3)", "calc((("} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, ok := counterInt(s)
		b, ok2 := counterInt(s)
		if a != b || ok != ok2 {
			t.Fatalf("counterInt(%q) is not deterministic", s)
		}
	})
}

func TestEmptyShiftedBoxAddsNoScrollOverflow(t *testing.T) {
	// A box with no area adds nothing to the scrollable overflow, so a
	// shifted empty block does not make the page scroll sideways.
	p := newTestPage(t, `<style>div{position:relative;left:3em;top:2em}</style><div></div>`, 400, 300)
	m, _ := p.ScrollMetrics(p.tree.root)
	if m.ScrollWidth > 400 {
		t.Errorf("ScrollWidth = %d, want at most the viewport width", m.ScrollWidth)
	}
}

func TestInlineFlowRootListItemHasMarker(t *testing.T) {
	// display: inline flow-root list-item is an inline-block list item.
	p := newTestPage(t, `<style>li{display:inline flow-root list-item;border:1px solid}</style><ol><li>B</li><li>C</li></ol>`, 400, 300)
	got := pageText(p)
	if !strings.Contains(got, "1. ") || !strings.Contains(got, "2. ") {
		t.Errorf("text = %q, want both markers", got)
	}
}

func TestTextFillColorPaintsGlyphsAndMarkers(t *testing.T) {
	p := newTestPage(t, `<style>:root{color:red;-webkit-text-fill-color:rgb(0,128,0)}</style><ol><li>hello</li></ol>`, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for i := 0; i < l.Len(); i++ {
		if run := l.RunOf(i); run != nil {
			n++
			if run.Color.G < 0.5 || run.Color.G > 0.51 || run.Color.R != 0 {
				t.Errorf("glyph run color = %+v, want the fill color", run.Color)
			}
		}
	}
	if n == 0 {
		t.Fatal("no glyph runs")
	}
}

func TestRunInStaysApartWithBlockOrRunInChildren(t *testing.T) {
	const css = `<style>div{display:block}.r{display:run-in}.r div.k{display:run-in}#t{border:2px solid}</style>`
	for _, c := range []struct {
		name, body string
		merged     bool
	}{
		{"inline child", `<div class=r id=h>Head<span>x</span></div><div id=t>Body text</div>`, true},
		{"block child", `<div class=r id=h>Head<div></div></div><div id=t>Body text</div>`, false},
		{"block in inline child", `<div class=r id=h>Head<span><div></div></span></div><div id=t>Body text</div>`, false},
		{"run-in child", `<div class=r id=h>Head<div class=k></div></div><div id=t>Body text</div>`, false},
	} {
		p := newTestPage(t, css+c.body, 400, 300)
		h, tb := rectOf(t, p, "h"), rectOf(t, p, "t")
		inside := h.Y >= tb.Y
		if inside != c.merged {
			t.Errorf("%s: run-in merged = %v, want %v (head %+v, target %+v)", c.name, inside, c.merged, h, tb)
		}
	}
}

func TestMarkerKeepsAuthorUnicodeBidi(t *testing.T) {
	// A ::marker is isolated from its item unless a rule sets unicode-bidi.
	for _, c := range []struct {
		css  string
		want UnicodeBidi
	}{
		{``, UnicodeBidiIsolate},
		{`li::marker{unicode-bidi:normal}`, UnicodeBidiNormal},
	} {
		p := newTestPage(t, `<style>`+c.css+`</style><ol><li id=i>x</li></ol>`, 400, 300)
		p.Layout()
		m := p.tree.PseudoNode(byID(t, p, "i"), PseudoMarker)
		if m == NoNode {
			t.Fatalf("%q: no marker", c.css)
		}
		b := p.boxOf[m]
		if b == nil || b.Style == nil {
			// An outside marker lives on the item's marker box.
			ib := p.boxOf[byID(t, p, "i")]
			if ib == nil || ib.cd().marker == nil {
				t.Fatalf("%q: no marker box", c.css)
			}
			b = ib.cd().marker
		}
		if b.Style.Bidi != c.want {
			t.Errorf("%q: marker unicode-bidi = %v, want %v", c.css, b.Style.Bidi, c.want)
		}
	}
}

// An author's own counter-reset: list-item on an ol replaces the default
// sheet's, so the reversed attribute no longer sets the start (HTML section
// 15.3.8; CSS Lists 3 section 4.4).
func TestOlAuthorResetIgnoresReversed(t *testing.T) {
	p := newTestPage(t, `<ol reversed style="counter-reset: list-item"><li>a<li>b</ol>`, 400, 300)
	if got := pageText(p); !strings.Contains(got, "1. a") || !strings.Contains(got, "2. b") {
		t.Errorf("text = %q, want 1. a and 2. b", got)
	}
}
