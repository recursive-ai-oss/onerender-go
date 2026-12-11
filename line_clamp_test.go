package onerender

import (
	"strings"
	"testing"
)

// A line-clamped container ends after the clamped line when more lines
// follow, and is left alone when they fit (CSS Overflow 4 section 3.1).
func TestLineClampHeight(t *testing.T) {
	body := `<div id=a style="line-clamp:2;line-height:20px;white-space:pre">1
2
3
4</div>
<div id=b style="line-clamp:4;line-height:20px;white-space:pre">1
2
3
4</div>
<div id=c style="-webkit-line-clamp:2;display:-webkit-box;-webkit-box-orient:vertical;line-height:20px;white-space:pre"><div>1
2
3</div></div>
<div id=d style="display:-webkit-box;line-height:20px;white-space:pre;-webkit-line-clamp:2"><div>1
2
3</div></div>`
	p := regressPage(t, body, 300, 400)
	for id, want := range map[string]float64{"a": 40, "b": 80, "c": 40, "d": 60} {
		if h := rectOf(t, p, id).H; !near(h, want) {
			t.Errorf("%s is %v tall, want %v", id, h, want)
		}
	}
}

// The legacy flexible box without a line clamp lays its children out as a
// flex container.
func TestLegacyBoxIsFlex(t *testing.T) {
	p := regressPage(t, `<div id=a style="display:-webkit-box;-webkit-box-pack:center;width:200px"><span id=s style="width:50px">x</span></div>`, 300, 100)
	if r := rectOf(t, p, "s"); !near(r.X, 75) {
		t.Errorf("item at x=%v, want 75", r.X)
	}
}

// With hanging, the lines each-line would indent are the ones left flush, and
// the rest are indented (CSS Text 3 section 7.1).
func TestTextIndentEachLineHanging(t *testing.T) {
	for css, want := range map[string][2]float64{
		"text-indent:40px":                   {40, 0},
		"text-indent:40px each-line":         {40, 40},
		"text-indent:40px hanging":           {0, 40},
		"text-indent:40px each-line hanging": {0, 0},
	} {
		p := regressPage(t, `<div style="width:300px;`+css+`"><span id=a>aa</span><br><span id=b>bb</span></div>`, 400, 200)
		if a, b := rectOf(t, p, "a").X, rectOf(t, p, "b").X; !near(a, want[0]) || !near(b, want[1]) {
			t.Errorf("%s: lines at %v and %v, want %v", css, a, b, want)
		}
	}
}

// A ::first-line colour reaches the text of the first line only (CSS
// Pseudo-Elements 4 section 3.1).
func TestFirstLineColourPaintsFirstLineOnly(t *testing.T) {
	p := regressPage(t, `<style>#a::first-line{color:blue}</style><div id=a style="width:30px">aaa bbb</div>`, 300, 200)
	var coloured, plain int
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], f.Children...)
		if f.Kind == FragText {
			if f.cd().hasTextColor && f.cd().textColor.B > f.cd().textColor.R {
				coloured++
			} else if !f.cd().hasTextColor {
				plain++
			}
		}
	}
	if coloured != 1 || plain < 1 {
		t.Errorf("%d blue and %d plain text fragments, want one blue and the rest plain", coloured, plain)
	}
}

// Glyph outlines are drawn at the size the face's size-adjust descriptor
// gives, the same scale its advances use (CSS Fonts 5 section 2.2).
func TestDrawSizeFollowsSizeAdjust(t *testing.T) {
	ff := &FontFace{over: metricOverrides{sizeAdjust: 1.5}}
	if got := ff.drawSize(40); got != 60 {
		t.Errorf("drawSize = %v, want 60", got)
	}
	if got := (&FontFace{}).drawSize(40); got != 40 {
		t.Errorf("drawSize without a descriptor = %v, want 40", got)
	}
	if got := (*FontFace)(nil).drawSize(40); got != 40 {
		t.Errorf("drawSize of no face = %v, want 40", got)
	}
}

// lineTexts returns the text of each line box under the root, in order.
func lineTexts(p *Page) []string {
	var out []string
	var walk func(f *Fragment, inLine bool)
	walk = func(f *Fragment, inLine bool) {
		if f.Kind == FragLine {
			out = append(out, "")
			inLine = true
		}
		if f.Kind == FragText && inLine && len(out) > 0 {
			out[len(out)-1] += f.Text
		}
		for _, ch := range f.Children {
			walk(ch, inLine)
		}
	}
	walk(p.Root(), false)
	return out
}

// The block overflow ellipsis takes room on the last line: content is
// displaced from its end until the ellipsis fits (CSS Overflow 4 section
// 4.2).
func TestBlockEllipsisDisplacesContent(t *testing.T) {
	for _, c := range []struct {
		css  string
		want []string
	}{
		{"width:9ch;line-clamp:2", []string{"aaaa bbbb", "cccc…"}},
		{"width:10ch;line-clamp:2", []string{"aaaa bbbb", "cccc dddd…"}},
		{"width:10ch;line-clamp:2 '[more]'", []string{"aaaa bbbb", "cccc[more]"}},
		{"width:9ch;line-clamp:2 no-ellipsis", []string{"aaaa bbbb", "cccc dddd"}},
		{"width:9ch;white-space:pre-wrap;line-clamp:2", []string{"aaaa bbbb ", "cccc…"}},
	} {
		p := regressPage(t, `<div id=a style="font:16px monospace;`+c.css+`">aaaa bbbb cccc dddd eeee</div>`, 400, 200)
		got := lineTexts(p)
		if len(got) > len(c.want) {
			got = got[:len(c.want)]
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: lines %q, want %q", c.css, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: lines %q, want %q", c.css, got, c.want)
				break
			}
		}
	}
}

// A ::first-line rule on the clamp container's own first line does not stop the
// clamp from hiding what follows (CSS Overflow 4 section 5.3.1), and the
// ellipsis keeps the container's style (section 4.2).
func TestLineClampWithFirstLine(t *testing.T) {
	p := regressPage(t, `<style>#a::first-line{color:purple;font-weight:bold}</style><div id=a style="font:16px/20px monospace;line-clamp:1;white-space:pre">one
two
three</div>`, 400, 200)
	if h := rectOf(t, p, "a").H; !near(h, 20) {
		t.Errorf("clamped box is %v tall, want 20", h)
	}
	if got := lineTexts(p); len(got) != 1 || strings.ReplaceAll(got[0], "\n", "") != "one…" {
		t.Errorf("lines %q, want [one…]", got)
	}
}

// A positioned box inside hidden content stays when its containing block lies
// outside the hidden content: an inline box open at the clamp point, or a
// block around the container (CSS Overflow 4 section 5.3.1).
func TestLineClampKeepsOutsideAbsolute(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:1;font:16px/20px monospace;white-space:pre;position:relative">one
<div>two<div id=x style="position:absolute;top:0;left:0;width:10px;height:10px"></div></div></div>
<div id=b style="line-clamp:2;font:16px/20px monospace;white-space:pre">one
<span style="position:relative">two
<div id=y style="position:absolute;top:0;left:0;width:10px;height:10px"></div>three</span></div>`, 400, 200)
	for _, id := range []string{"x", "y"} {
		if r := rectOf(t, p, id); !near(r.W, 10) || !near(r.H, 10) {
			t.Errorf("%s is %vx%v, want 10x10", id, r.W, r.H)
		}
	}
}

// The ellipsis shows a soft hyphen the displaced content ends with, keeps
// preserved spaces that cannot hang, and does not take a <wbr> in text that
// does not wrap for a break opportunity (CSS Overflow 4 section 4.2).
func TestBlockEllipsisAtSoftBreaks(t *testing.T) {
	for _, c := range []struct {
		html, want string
		hyphen     bool
	}{
		{`<div style="font:16px monospace;width:12ch;line-clamp:1;hyphens:manual">aaaaaaa&shy;bbbbbbb cc</div>`, "aaaaaaa…", true},
		{`<div style="font:16px monospace;width:12ch;line-clamp:1">abc <span style="white-space:pre">de  </span> fghijklmnop</div>`, "abc de  …", false},
		{`<div style="font:16px monospace;width:12ch;line-clamp:1;white-space:pre">abcdefgh<wbr>ijklmnop
xx</div>`, "…", false},
	} {
		p := regressPage(t, c.html, 400, 200)
		got := lineTexts(p)
		if len(got) != 1 || strings.NewReplacer("\u00ad", "", "\u200b", "").Replace(got[0]) != c.want {
			t.Errorf("%s: lines %q, want %q", c.html, got, c.want)
			continue
		}
		// The shown hyphen takes a character's room before the ellipsis.
		var w, ell float64
		var walk func(f *Fragment)
		walk = func(f *Fragment) {
			if f.Kind == FragText {
				w += f.W
				if f.Text == "…" {
					ell = f.W
				}
			}
			for _, ch := range f.Children {
				walk(ch)
			}
		}
		walk(p.Root())
		n := float64(len([]rune(c.want)))
		if c.hyphen {
			n++
		}
		if ell == 0 || !near(w, n*ell) {
			t.Errorf("%s: text is %v wide, want %v characters of %v", c.html, w, n, ell)
		}
	}
}

// Line boxes with no content are no lines for line-clamp to count (CSS 2.2
// section 9.4.2), and the ellipsis string may hold spaces.
func TestLineClampSkipsEmptyLines(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:2;font:16px/20px monospace;white-space:pre">one
two
<span></span></div>
<div id=b style="line-clamp:2 ' more';font:16px/20px monospace;white-space:pre">one
two
three</div>
<div id=c style="line-clamp:1;font:16px/20px monospace"><span><div>one</div><div>two</div></span></div>`, 400, 300)
	if h := rectOf(t, p, "a").H; !near(h, 40) {
		t.Errorf("a is %v tall, want 40", h)
	}
	found := false
	for _, l := range lineTexts(p) {
		found = found || strings.HasSuffix(strings.ReplaceAll(l, "\n", ""), "two more")
	}
	if !found {
		t.Errorf("lines %q: the second line of b should end with the string ' more'", lineTexts(p))
	}
	if h := rectOf(t, p, "c").H; !near(h, 20) {
		t.Errorf("c is %v tall, want 20", h)
	}
}

// With both properties set and different counts the legacy one is taken.
func TestLineClampLegacyCountWins(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:2;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:3;font:16px/20px monospace;white-space:pre">1
2
3
4</div>`, 400, 200)
	if h := rectOf(t, p, "a").H; !near(h, 60) {
		t.Errorf("a is %v tall, want 60", h)
	}
}

// With auto, a clamp point inside a descendant counts the bottom margin,
// border and padding the blocks around it close with (CSS Overflow 4 section
// 5.2).
func TestLineClampAutoCountsClosingEdges(t *testing.T) {
	for _, edge := range []string{"padding:15px;border:2px solid", "margin:17px"} {
		p := regressPage(t, `<div id=a style="line-clamp:auto;max-height:192px;font:16px/32px monospace;white-space:pre"><div style="`+edge+`">1
2
3
4
5
6</div></div>`, 400, 400)
		// Four lines and the edges around them are 162 tall; a fifth would not fit.
		if h := rectOf(t, p, "a").H; h > 192+1e-6 || h < 162-1e-6 {
			t.Errorf("%s: container is %v tall, want 162..192", edge, h)
		}
		got := 0
		for _, l := range lineTexts(p) {
			if l != "" {
				got++
			}
		}
		if got != 4 {
			t.Errorf("%s: %d lines, want 4", edge, got)
		}
	}
}

// A line-clamp container whose last line is followed only by a line box with
// no content has nothing to clamp, and the legacy property wins on a box that
// is not a legacy flexible box (CSS Overflow 4 section 5.3.1).
func TestLineClampTrailingEmptyBlock(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:2;font:16px/20px monospace"><span><div style="margin:0">one</div><div>two</div></span></div>
<div id=b style="line-clamp:2;-webkit-line-clamp:2;font:16px/20px monospace;white-space:pre">1
2
3</div>`, 400, 300)
	if h := rectOf(t, p, "a").H; !near(h, 40) {
		t.Errorf("a is %v tall, want 40", h)
	}
	for _, l := range lineTexts(p) {
		if strings.Contains(l, "…") {
			t.Errorf("a line has an ellipsis: %q", l)
		}
	}
	if h := rectOf(t, p, "b").H; !near(h, 60) {
		t.Errorf("b is %v tall, want 60 (no clamp)", h)
	}
}

// In a right-to-left paragraph the ellipsis takes the paragraph's direction,
// so it stands visually left of the text it follows (CSS Overflow 4 section
// 4.2).
func TestBlockEllipsisFollowsParagraphDirection(t *testing.T) {
	p := regressPage(t, `<div style="direction:rtl;line-clamp:1;font:16px/20px monospace;width:200px;white-space:pre">one
two</div>`, 400, 100)
	var ellX, textX float64
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], f.Children...)
		if f.Kind == FragText {
			if strings.Contains(f.Text, "…") {
				ellX = f.X
			} else if strings.Contains(f.Text, "one") {
				textX = f.X
			}
		}
	}
	if !(ellX < textX) {
		t.Errorf("ellipsis at x=%v, text at x=%v: want the ellipsis to the left", ellX, textX)
	}
}

// A justified line the ellipsis ends spreads the free room over the spaces
// that remain, not over ones the ellipsis displaced.
func TestBlockEllipsisJustifiesRemainingSpaces(t *testing.T) {
	p := regressPage(t, `<div style="display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:2;overflow:hidden;width:8ch;font:16px monospace;text-align:justify">
  XXX XXX XX XX XXXXX
</div>`, 400, 200)
	var ell, text *Fragment
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = append(stack[:len(stack)-1], f.Children...)
		if f.Kind == FragText && f.Text == "…" {
			ell = f
		} else if f.Kind == FragText && f.Text == "XX XX" {
			text = f
		}
	}
	if ell == nil || text == nil {
		t.Fatalf("lines %q: want a line XX XX and an ellipsis", lineTexts(p))
	}
	// The one space between the words takes all the free room: with 4 letters
	// of ch each and an ellipsis of ch, 8ch leaves 3ch for the space.
	var adv []float64
	for _, r := range text.Runs {
		adv = append(adv, r.Advances...)
	}
	if len(adv) != 5 {
		t.Fatalf("%d glyphs, want 5", len(adv))
	}
	if ch := adv[0]; !near(adv[2], 3*ch) || !near(adv[4], ch) {
		t.Errorf("advances %v: want the space to be 3 letters wide", adv)
	}
}

// A positioned box inside an inline box that opens after the clamp point
// stays, and laying its line out does not need the inline box's own pieces.
func TestLineClampAbsoluteInClosedInline(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:2;font:16px/32px serif;white-space:pre;position:relative">one
two
<span style="opacity:.5"><span id=x style="position:absolute;top:0;left:0;width:20px;height:20px"></span>three</span></div>`, 400, 400)
	if r := rectOf(t, p, "x"); !near(r.W, 20) || !near(r.H, 20) {
		t.Errorf("x is %vx%v, want 20x20", r.W, r.H)
	}
}

// A closing mark as the block overflow ellipsis hangs under
// hanging-punctuation: last, so it takes no room from the text (CSS Text 3
// section 8.2).
func TestBlockEllipsisHangs(t *testing.T) {
	for hang, want := range map[string]string{"none": "aaaa…", "last": "aaaa bbbb)"} {
		p := regressPage(t, `<div style="font:16px monospace;width:9ch;line-clamp:1 ')';hanging-punctuation:`+hang+`">aaaa bbbb cccc</div>`, 400, 100)
		got := lineTexts(p)
		if len(got) != 1 {
			t.Fatalf("%s: lines %q", hang, got)
		}
		if hang == "none" {
			want = "aaaa)"
		}
		if got[0] != want {
			t.Errorf("hanging-punctuation %s: line %q, want %q", hang, got[0], want)
		}
	}
}

// A positioned box inside a float the clamp hides stays when its containing
// block lies outside the float (CSS Overflow 4 section 5.3.1).
func TestLineClampKeepsAbsoluteInHiddenFloat(t *testing.T) {
	p := regressPage(t, `<div id=a style="line-clamp:2;font:16px/32px serif;white-space:pre;position:relative">one
two
<div style="float:left;width:50px;height:50px"><div id=x style="position:absolute;top:0;left:0;width:20px;height:20px"></div></div>three</div>`, 400, 400)
	if r := rectOf(t, p, "x"); !near(r.W, 20) || !near(r.H, 20) {
		t.Errorf("x is %vx%v, want 20x20", r.W, r.H)
	}
}

// The later of line-clamp and -webkit-line-clamp in cascade order decides the
// clamp, whichever order the declarations are written in (CSS Overflow 4
// section 5.1).
func TestLineClampLaterDeclarationWins(t *testing.T) {
	body := `<style>div{line-height:20px;white-space:pre;display:-webkit-box;-webkit-box-orient:vertical}</style>
<div id=a style="line-clamp:2;-webkit-line-clamp:3">1
2
3
4</div>
<div id=b style="-webkit-line-clamp:3;line-clamp:2">1
2
3
4</div>`
	p := regressPage(t, body, 300, 400)
	for id, want := range map[string]float64{"a": 60, "b": 40} {
		if h := rectOf(t, p, id).H; !near(h, want) {
			t.Errorf("%s is %v tall, want %v", id, h, want)
		}
	}
}
