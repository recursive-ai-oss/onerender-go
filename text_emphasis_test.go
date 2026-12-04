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
