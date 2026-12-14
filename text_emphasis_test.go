package onerender

import "testing"

func TestEmphasisGrowsTightLine(t *testing.T) {
	// CSS Text Decoration 3 section 3.3: marks sit outside the inline box as
	// ruby annotations do. A tight line grows by the marks' height; a line
	// with half-leading to spare holds them in it (heights observed in
	// browsers: 58px for 40px text on a 40px line, 200px on a 200px line).
	h := func(css string) float64 {
		p := newTestPage(t, `<style>body{margin:0}div{font:40px/1 Liberation Sans;`+css+`}</style><div id=d>ABC</div>`, 400, 300)
		return rectOf(t, p, "d").H
	}
	plain := h("")
	if got := h("text-emphasis:filled circle"); got <= plain {
		t.Errorf("height with marks = %v, want more than %v", got, plain)
	}
	if got := h("line-height:5;text-emphasis:filled circle"); got != 200 {
		t.Errorf("height with ample leading = %v, want 200", got)
	}
}

// With line-height normal the marks of an inline box stand beyond the line
// box, and the line and the text on it stay where they are without marks;
// the marks of the block's own text still make room.
func TestEmphasisLeavesNormalLineAlone(t *testing.T) {
	h := func(css string) (float64, float64) {
		p := newTestPage(t, `<style>body{margin:0;font:20px Liberation Sans}a{`+css+`}</style><div id=d><a id=a>seen</a></div>`, 400, 300)
		return rectOf(t, p, "d").H, rectOf(t, p, "a").Y
	}
	ph, py := h("")
	mh, my := h("text-emphasis:filled circle")
	if mh != ph || my != py {
		t.Errorf("with marks: line %v, text top %v; without: %v, %v", mh, my, ph, py)
	}
	block := func(css string) float64 {
		p := newTestPage(t, `<style>body{margin:0;font:16px Liberation Sans}p{margin:0;`+css+`}</style><p id=p>emphasis</p>`, 400, 300)
		return rectOf(t, p, "p").H
	}
	if got, plain := block("text-emphasis:circle"), block(""); got <= plain {
		t.Errorf("block with its own marks is %v tall, want more than %v", got, plain)
	}
}

func TestCaretInTabTakesNearerEnd(t *testing.T) {
	// A caret inside a tab goes to the nearer end of the tab.
	p := newTestPage(t, `<body style="margin:0;font:16px/20px Liberation Sans"><pre id=p style="margin:0">  tab	spaced</pre>`, 800, 200)
	for x, want := range map[float64]int{54: 5, 60: 5, 66: 6} {
		if c, _ := p.CaretFromPoint(x, 5); c.Offset != want {
			t.Errorf("caret at x=%v = %d, want %d", x, c.Offset, want)
		}
	}
}

func FuzzParseEmphasisStyle(f *testing.F) {
	for _, s := range []string{"filled circle", "open sesame", "'*'", `"\"`, "none", "dot double-circle", "triangle", "", "\x00"} {
		f.Add(s, false)
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, s string, vertical bool) {
		m, ok := parseEmphasisStyle(s, vertical)
		m2, ok2 := parseEmphasisStyle(s, vertical)
		if m != m2 || ok != ok2 {
			t.Fatal("parseEmphasisStyle is not deterministic")
		}
		parseEmphasisPosition(s)
		parseEmphasisSkip(s)
		canTakeEmphasis(s, parseEmphasisSkip(s))
	})
}

// In vertical text the marks go to the side that left or right names (CSS
// Text Decoration 4 section 3.2), and over is the right side.
func TestEmphasisVerticalSides(t *testing.T) {
	for _, tc := range []struct {
		mode, pos string
		left      bool
	}{
		{"vertical-rl", "", false},
		{"vertical-rl", "over left", true},
		{"vertical-rl", "under right", false},
		{"vertical-rl", "under left", true},
		{"vertical-lr", "under left", true},
		{"vertical-lr", "over right", false},
		{"vertical-rl", "left", false},
		{"sideways-lr", "", false},
		{"sideways-lr", "over left", true},
		{"sideways-rl", "under left", true},
	} {
		p := newTestPage(t, `<body style="margin:0"><p style="writing-mode:`+tc.mode+`;margin:20px;font:20px Liberation Sans;text-emphasis:filled circle;text-emphasis-position:`+tc.pos+`">ab</p></body>`, 300, 300)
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
		if len(runs) < 2 {
			t.Fatalf("%s %q: %d glyph runs", tc.mode, tc.pos, len(runs))
		}
		text, mark := runs[0], runs[len(runs)-1]
		if left := mark.X+mark.W/2 < text.X+text.W/2; left != tc.left {
			t.Errorf("%s %q: marks left of the text = %v, want %v (text %v, mark %v)", tc.mode, tc.pos, left, tc.left, text, mark)
		}
	}
}

// An initial letter follows the room ruby annotations take above the first
// line, and a letter that rises above the line is covered by it instead of
// pushing the text down (CSS Inline 3 section 5.1).
func TestInitialLetterBesideRuby(t *testing.T) {
	letterY := func(rt, kind string) (letter, line float64) {
		p := newTestPage(t, `<style>body{margin:0}div{font:20px/24px Liberation Sans;width:300px}div::first-letter{initial-letter:3 `+kind+`;color:lime}rt{font-size:40px}</style><div>Abc <ruby id=r>xyz<rt>`+rt+`</rt></ruby><br>def<br>ghi<br>jkl</div>`, 400, 300)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.All() {
			if it.Kind == ItemGlyphRun && letter == 0 {
				letter = it.Root.Y
			}
		}
		return letter, rectOf(t, p, "r").Y
	}
	l0, _ := letterY("", "drop")
	l1, r1 := letterY("X", "drop")
	if l1 <= l0 || r1 <= 0 {
		t.Errorf("drop: letter top with annotation %v, without %v; want lower", l1, l0)
	}
	_, r0 := letterY("", "raise")
	_, r2 := letterY("X", "raise")
	if r2-r0 > 49 {
		t.Errorf("raise: text pushed down by %v beyond the annotation's own room", r2-r0)
	}
}

// Ruby annotations: ruby-align: start keeps the narrower of base and
// annotation at the column's start where the other values centre it, and
// alternate or inter-character positions fall back to over, as in browsers.
func TestRubyAlignAndPosition(t *testing.T) {
	x := func(css string) (rt, base, under float64) {
		p := newTestPage(t, `<style>body{margin:0;font:20px Liberation Sans}</style><div><ruby style="`+css+`"><span id=b>ab</span><rt id=t>xyzwvutsrq</rt></ruby></div>`, 400, 200)
		return rectOf(t, p, "t").X, rectOf(t, p, "b").X, rectOf(t, p, "t").Y
	}
	_, bc, _ := x("")
	_, bs, _ := x("ruby-align:start")
	if bs != 0 || bc <= bs {
		t.Errorf("base x: centred %v, start %v; want start 0 and centred right of it", bc, bs)
	}
	_, _, yo := x("")
	_, _, yu := x("ruby-position:under")
	_, _, ya := x("ruby-position:alternate under")
	if yu <= yo || ya != yo {
		t.Errorf("annotation y: over %v, under %v, alternate under %v", yo, yu, ya)
	}
}

// An annotation outside a ruby container, as in an rtc, is plain inline text.
func TestRubyTextOutsideRuby(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px Liberation Sans}</style><div id=d><ruby>a</ruby><rt id=t>x</rt></div>`, 400, 200)
	if h := rectOf(t, p, "t").H; h < 20 {
		t.Errorf("annotation in rtc is %v tall, want full-size inline text", h)
	}
}

// A ruby is an inline box as tall as its font's content area, and an
// annotation wider than its base overhangs the text beside it by at most
// half its font size and half that text (CSS Ruby 1 section 4.3).
func TestRubyBoxAndOverhang(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px/24px Liberation Sans}</style><div id=d>aa <ruby id=r>b<rt id=t style="font-size:40px">XYZ</rt></ruby> cc</div><div id=e><ruby id=r2>b<rt id=t2 style="font-size:40px">XYZ</rt></ruby>|</div>`, 600, 400)
	if r := rectOf(t, p, "r"); r.H != 22 {
		t.Errorf("ruby height %v, want the 22px content area", r.H)
	}
	r, rt := rectOf(t, p, "r"), rectOf(t, p, "t")
	if left := r.X - rt.X; left < 13 || left > 14.5 {
		t.Errorf("left overhang %v, want half of the text before the ruby (13.9)", left)
	}
	if rt.W-r.W < 25 {
		t.Errorf("ruby %v narrower than its annotation %v by %v, want both overhangs taken off", r.W, rt.W, rt.W-r.W)
	}
	// At a line's edge nothing overhangs; the text after is one bar.
	r2, rt2 := rectOf(t, p, "r2"), rectOf(t, p, "t2")
	if r2.X != rt2.X || rt2.W-r2.W < 2 || rt2.W-r2.W > 3 {
		t.Errorf("edge ruby %v annotation %v, want only half the bar to overhang on the right", r2, rt2)
	}
}

// A second annotation after a base's own gets a column with an empty base.
func TestRubySecondAnnotationHasEmptyBase(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html>`+`<style>body{margin:0;font:20px/24px Liberation Sans}</style><div><ruby id=r>ab<rt id=t1>x</rt><rt id=t2>y</rt></ruby></div>`, 400, 200)
	t1, t2 := rectOf(t, p, "t1"), rectOf(t, p, "t2")
	if t2.X < t1.X+t1.W-0.01 || t1.Y != t2.Y {
		t.Errorf("annotations %v and %v, want side by side on one row", t1, t2)
	}
}

// In vertical-lr the room for marks goes on the side they are drawn: marks on
// the right leave the text at the block's left edge, marks on the left push
// it right.
func TestEmphasisRoomVerticalLr(t *testing.T) {
	gap := func(pos string) float64 {
		p := newTestPage(t, `<body style="margin:0"><p id=p style="writing-mode:vertical-lr;margin:0;font:20px/1 Liberation Sans;text-emphasis:filled circle;text-emphasis-position:`+pos+`">ab</p></body>`, 300, 300)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, it := range l.All() {
			if it.Kind == ItemGlyphRun {
				return it.Root.X - rectOf(t, p, "p").X
			}
		}
		t.Fatal("no text")
		return 0
	}
	if r, l := gap("over right"), gap("over left"); l-r < 8 {
		t.Errorf("text offset with marks right %v, left %v; want about one mark height more with marks left", r, l)
	}
}

// Emphasis marks under the text grow the line like annotations under a ruby
// base do (CSS Text Decoration 3 section 3.3), also for a font whose content
// area is exactly 1em, where the annotation does not reach into the base.
func TestEmphasisUnderLineMatchesRubyUnder(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}div{font:40px/1 Ahem;border-bottom:1px solid}</style>
<div id=e style="text-emphasis:circle;text-emphasis-position:under right">ab</div>
<div id=r style="ruby-position:under"><ruby>a<rt>&#x25CF;</rt>b<rt>&#x25CF;</rt></ruby></div>`, 400, 300)
	if e, r := rectOf(t, p, "e"), rectOf(t, p, "r"); e.H != r.H {
		t.Errorf("emphasis line box %v high, ruby line box %v: want equal", e.H, r.H)
	}
}

// An annotation over the base always reaches at least a pixel into it, even
// where the font's ascent leaves no room above 0.8em (the first line of a
// drop-cap paragraph depends on it).
func TestRubyOverReachesBase(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}div{font:20px/20px Ahem}</style><div><ruby id=r>xyz<rt id=t>XYZ</rt></ruby></div>`, 400, 300)
	r, rt := rectOf(t, p, "r"), rectOf(t, p, "t")
	if got := rt.Y + rt.H - r.Y; got != 1 {
		t.Errorf("annotation reaches %v px into the base, want 1 (ruby %v, annotation %v)", got, r, rt)
	}
}

// Annotations over a block's first line may reach into the space between it and the
// line above (the margin and anything empty in between, one pixel more), but
// not past borders or padding or into a wrapping block (heights observed in
// browsers for 16px Liberation Sans).
func TestRubyAbsorbedBySpaceAboveLine(t *testing.T) {
	const sty = `<style>body{margin:0;font:16px/normal Liberation Sans}p,div{margin:0}</style>`
	cases := []struct {
		name, html string
		h          float64
	}{
		{"no line above", `<div style="height:10px"></div>` + `<p id=d style="margin-top:4px"><ruby>base<rt>rt</rt></ruby></p>`, 22},
		{"line directly above", `<p>x</p><p id=d><ruby>base<rt>rt</rt></ruby></p>`, 25},
		{"line above and a margin", `<p>x</p><p id=d style="margin-top:4px"><ruby>base<rt>rt</rt></ruby></p>`, 21},
		{"empty box between", `<p>x</p><div style="height:3px"></div><p id=d><ruby>base<rt>rt</rt></ruby></p>`, 22},
		{"tall empty box between", `<p>x</p><div style="height:10px"></div><p id=d style="margin-top:4px"><ruby>base<rt>rt</rt></ruby></p>`, 18},
		{"zero-height boxes between", `<p>x</p><div></div><div></div><p id=d style="margin-top:4px"><ruby>base<rt>rt</rt></ruby></p>`, 22},
		{"border between", `<p style="border-bottom:1px solid">x</p><p id=d><ruby>base<rt>rt</rt></ruby></p>`, 26},
		{"inside a wrapper", `<p>x</p><div style="height:10px"></div><div><p id=d style="margin-top:4px"><ruby>base<rt>rt</rt></ruby></p></div>`, 22},
		{"box with its own text above", `<div style="height:20px">q</div><p id=d><ruby>base<rt>rt</rt></ruby></p>`, 23},
	}
	for _, tc := range cases {
		p := newTestPage(t, `<!DOCTYPE html>`+sty+tc.html, 400, 300)
		if got := rectOf(t, p, "d").H; got != tc.h {
			t.Errorf("%s: height %v, want %v", tc.name, got, tc.h)
		}
	}
}

// An annotation's box is the content area of its font whatever the line
// height around it, and tall annotations grow the line by their em height less
// a pixel (heights observed in browsers: 44px high for 40px text, lines of 31
// and then 30px under a 30px margin).
func TestRubyAnnotationBoxAndLineGrowth(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:20px/1.2 Liberation Sans}div{margin:30px 0 0 10px;width:600px}</style>
<div id=a>aa <ruby>b<rt id=t style="font-size:40px">XYZ</rt></ruby> cc</div>
<div id=b>aa<ruby>b<rt style="font-size:40px">XYZ</rt></ruby>cc</div>`, 800, 400)
	if h := rectOf(t, p, "t").H; h != 44 {
		t.Errorf("annotation %v high, want its 44px content area", h)
	}
	if a, b := rectOf(t, p, "a").H, rectOf(t, p, "b").H; a != 31 || b != 30 {
		t.Errorf("lines %v and %v high, want 31 and 30", a, b)
	}
}

// In vertical text the emphasis marks add 10px, not 11, to the width of a
// line of 20px text on either side (width observed in browsers).
func TestEmphasisVerticalLineWidth(t *testing.T) {
	for _, wm := range []string{"vertical-rl", "vertical-lr"} {
		for _, pos := range []string{"over right", "over left", "under right"} {
			p := newTestPage(t, `<style>body{margin:0;font:20px/1 Liberation Sans}div{position:absolute;height:110px;text-emphasis:filled circle;writing-mode:`+wm+`;text-emphasis-position:`+pos+`}</style><div id=d>ab</div>`, 300, 200)
			if w := rectOf(t, p, "d").W; w != 30 {
				t.Errorf("%s %s: width %v, want 30", wm, pos, w)
			}
		}
	}
}

// text-emphasis-position: auto puts the marks under the line in Chinese and
// over it elsewhere (CSS Text Decoration 4 section 3.2).
func TestEmphasisPositionAutoFollowsLanguage(t *testing.T) {
	markSide := func(lang string) string {
		p := newTestPage(t, `<style>body{margin:0;font:20px/2 "Liberation Sans"}div{text-emphasis:dot;text-emphasis-position:auto}</style><div lang="`+lang+`">ab</div>`, 300, 200)
		var text, mark Rect
		for _, it := range paintKinds(t, p) {
			if it.Kind != ItemGlyphRun {
				continue
			}
			if text.H == 0 || it.Rect.H > text.H {
				if text.H != 0 {
					mark = text
				}
				text = it.Rect
			} else {
				mark = it.Rect
			}
		}
		if mark.H == 0 {
			t.Fatalf("%s: no mark drawn", lang)
		}
		if mark.Y < text.Y {
			return "over"
		}
		return "under"
	}
	if got := markSide("zh"); got != "under" {
		t.Errorf("zh: marks %s the text, want under", got)
	}
	if got := markSide("zh-Hant"); got != "under" {
		t.Errorf("zh-Hant: marks %s the text, want under", got)
	}
	if got := markSide("ja"); got != "over" {
		t.Errorf("ja: marks %s the text, want over", got)
	}
}

// The marks of a vertical line given as a string stand upright: each is
// turned back about its own centre, which a mark set sideways with the line
// is not (CSS Text Decoration 3 section 3.2).
func TestEmphasisStringMarksUprightInVerticalLine(t *testing.T) {
	turns := func(style string) int {
		p := newTestPage(t, `<style>body{margin:0;font:20px/2 "Liberation Sans"}div{writing-mode:vertical-rl;`+style+`}</style><div>abc</div>`, 300, 300)
		n := 0
		for _, it := range paintKinds(t, p) {
			if it.Kind == ItemPushTransform {
				n++
			}
		}
		return n
	}
	if plain, marked := turns(""), turns("text-emphasis-style:'V'"); marked-plain != 3 {
		t.Errorf("turned-back marks: %d more transforms than without marks, want 3", marked-plain)
	}
}

// Emphasis marks apply to a ruby base and not to its annotation (CSS Text
// Decoration 3 section 3.2).
func TestEmphasisMarksSkipRubyText(t *testing.T) {
	marks := func(html string) (n int) {
		p := newTestPage(t, `<style>body{margin:0;font:20px/2 Liberation Sans}ruby{text-emphasis:filled circle}</style>`+html, 400, 200)
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < l.Len(); i++ {
			if r := l.RunOf(i); r != nil && r.Text == "\u25CF" {
				n++
			}
		}
		return n
	}
	n := marks(`<ruby>ab<rt>cdef</rt></ruby>`)
	if n != 2 {
		t.Fatalf("%d marks, want 2: one for each base character and none for the annotation", n)
	}
}
