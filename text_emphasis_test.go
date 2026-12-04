package onerender

import "testing"

func TestEmphasisGrowsTightLine(t *testing.T) {
	// CSS Text Decoration 3 section 3.3: marks take the leading first, so a
	// line with no leading grows and one with plenty does not.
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
	p := newTestPage(t, `<style>body{margin:0;font:20px Liberation Sans}</style><div id=d><ruby>a<rtc><rt id=t>x</rt></rtc></ruby></div>`, 400, 200)
	if h := rectOf(t, p, "t").H; h < 20 {
		t.Errorf("annotation in rtc is %v tall, want full-size inline text", h)
	}
}
