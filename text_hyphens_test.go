package onerender

import (
	"fmt"
	"testing"

	"recursiveai.org/go/onefont"
)

// runBoxes lists the glyph runs of a page as box and text.
func runBoxes(t *testing.T, p *Page) []string {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []string
	for i, it := range l.All() {
		if it.Kind == ItemGlyphRun {
			r := l.RunOf(i)
			_, xs, _, _ := l.GlyphsOf(i)
			out = append(out, formatRun(it.Root, r.Text, xs))
		}
	}
	return out
}

func formatRun(b Rect, text string, xs []float64) string {
	return fmt.Sprintf("%.3f,%.3f %.3f %q %.3f", b.X, b.Y, b.W, text, xs)
}

func TestSoftHyphenShowsWhereInlineBoxesSplitTheWord(t *testing.T) {
	// A soft hyphen at a wrap shows its hyphen however inline boxes cut the
	// text around it (CSS Text 3 section 5.1).
	page := func(h string) []string {
		return runBoxes(t, newTestPage(t, `<body style="margin:0"><div style="font:16px monospace;width:6ch;hyphens:manual">`+h+`</div>`, 800, 600))
	}
	want := page("high&shy;way")
	if len(want) != 3 {
		t.Fatalf("plain case has %d runs: %v", len(want), want)
	}
	for _, h := range []string{"<span>high</span>&shy;way", "high<span>&shy;</span>way", "high<span>&shy;way</span>", "<span>high</span>&shy;<span>way</span>", "high&shy;<span>way</span>"} {
		got := page(h)
		if len(got) != len(want) {
			t.Errorf("%s: %d runs %v, want %v", h, len(got), got, want)
			continue
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: run %d is %q, want %q", h, i, got[i], want[i])
			}
		}
	}
}

func TestHyphenateCharacter(t *testing.T) {
	// CSS Text 4 section 5.4: the string replaces the hyphen, and its width
	// counts when deciding whether the line fits.
	p := newTestPage(t, `<body style="margin:0"><div id=a style="font:16px monospace;width:4ch;hyphens:manual;hyphenate-character:'/-/'">ab&shy;cd&shy;ef</div>
<div id=b style="font:16px monospace;width:4ch;hyphens:manual;hyphenate-character:''">ab&shy;cd&shy;ef</div>
<div id=c style="font:16px monospace;width:4ch;hyphens:manual;hyphenate-character:'\2022'">ab&shy;cd&shy;ef</div>`, 800, 600)
	// "ab/-/" is five characters in a four character box, so nothing fits
	// and each piece overflows on a line of its own.
	if a := rectOf(t, p, "a"); a.H < 3*18 {
		t.Errorf("a is %v high, want at least three lines", a.H)
	}
	// An empty string shows no hyphen: "abcd" fills a line; a bullet is one
	// character, so "ab•" and "cdef" make two lines.
	if b := rectOf(t, p, "b"); !near(b.H, 2*18) {
		t.Errorf("b is %v high, want two lines", b.H)
	}
	if c := rectOf(t, p, "c"); !near(c.H, 2*18) {
		t.Errorf("c is %v high, want two lines", c.H)
	}
}

func TestLineFillingItsBoxExactlyFits(t *testing.T) {
	// Lengths in ch reach layout rounded to three decimals; ten characters
	// still fit in 10ch.
	p := newTestPage(t, `<body style="margin:0"><div id=a style="font:32px monospace;width:10ch">Deoxyribo- nucleic</div>`, 800, 600)
	if a := rectOf(t, p, "a"); a.H > 2*37+1 {
		t.Errorf("height %v, want two lines", a.H)
	}
}

func TestLooseLineBreakWideSigns(t *testing.T) {
	// CSS Text 3 section 5.3: loose breaks before suffixes and after prefixes
	// next to ideographs; normal does not.
	loose, normal := breakKey{mode: LineBreakLoose}, breakKey{mode: LineBreakNormal}
	for _, h := range []string{"\u6587\u2103\u6587", "\u6587\u20ac\u6587", "\u6587\uffe5\u6587"} {
		if tailorFor(h, loose) == h {
			t.Errorf("loose leaves %q as it is", h)
		}
		if tailorFor(h, normal) != h {
			t.Errorf("normal changes %q", h)
		}
	}
	// The two-byte signs get their breaks added to the paragraph directly.
	for _, h := range []string{"\u6587\u00b0\u6587", "\u6587\u00a3\u6587"} {
		pa := &para{items: []item{{kind: itText, s: 0, e: len(h), st: &Style{LineBreak: LineBreakLoose}}}, brk: make([]byte, len(h)+1)}
		looseSignBreaks(pa, h)
		got := 0
		for _, b := range pa.brk {
			got += int(b & 1)
		}
		if got != 1 {
			t.Errorf("%q: %d opportunities added, want 1", h, got)
		}
		pa.items[0].st.LineBreak = LineBreakNormal
		pa.brk = make([]byte, len(h)+1)
		looseSignBreaks(pa, h)
		for _, b := range pa.brk {
			if b != 0 {
				t.Errorf("%q: normal adds an opportunity", h)
			}
		}
	}
}

func TestMinContentWithAnywhereWrap(t *testing.T) {
	// CSS Text 3 section 5.5: overflow-wrap: anywhere (and word-break:
	// break-word, which acts as it) counts every character boundary as a wrap
	// opportunity in min-content sizing; overflow-wrap: break-word does not.
	p := newTestPage(t, `<body style="margin:0;font:20px monospace"><div id=a style="width:min-content;overflow-wrap:anywhere">XXXX</div>
<div id=b style="width:min-content;word-break:break-word">XXXX</div>
<div id=c style="width:min-content;overflow-wrap:break-word">XXXX</div>`, 800, 600)
	one := rectOf(t, p, "a").W
	if one > 15 {
		t.Errorf("anywhere: min-content width %v, want one character", one)
	}
	if b := rectOf(t, p, "b").W; !near(b, one) {
		t.Errorf("word-break: break-word width %v, want %v", b, one)
	}
	if c := rectOf(t, p, "c").W; !near(c, 4*one) {
		t.Errorf("overflow-wrap: break-word width %v, want %v", c, 4*one)
	}
	// A space that hangs at the line end is no cluster that has to fit.
	q := newTestPage(t, `<body style="margin:0;font:20px monospace"><div id=a style="width:min-content;overflow-wrap:anywhere">i </div><div id=b style="width:min-content;overflow-wrap:anywhere">i</div>`, 800, 600)
	if a, b := rectOf(t, q, "a").W, rectOf(t, q, "b").W; !near(a, b) {
		t.Errorf("trailing space: width %v, want %v", a, b)
	}
}

func TestBreakAllKeepsPrefixWithWhatFollows(t *testing.T) {
	// UAX #14 rules LB23a and LB24: no break after a prefix such as the
	// backslash, the dollar sign or the euro sign, break-all included.
	for _, s := range []string{"XX\\X", "XX$X", "XX\u20acX"} {
		o := len(s) - 1
		if !breakAllKeeps([]byte(s), o) {
			t.Errorf("break-all breaks after the prefix in %q", s)
		}
		if breakAllKeeps([]byte(s), 1) {
			t.Errorf("break-all keeps the letters apart in %q", s)
		}
	}
}

func TestWordSpaceTransform(t *testing.T) {
	// CSS Text 4 section 2.2: <wbr> and U+200B become a space or an
	// ideographic space, and a space that meets another one collapses.
	p := newTestPage(t, `<body style="margin:0;font:20px monospace"><div id=a style="width:max-content;word-space-transform:space">a<wbr>b&#x200B;c</div>
<div id=b style="width:max-content">a b c</div>
<div id=c style="width:max-content;word-space-transform:space">a<wbr> b</div>
<div id=d style="width:max-content;word-space-transform:ideographic-space">a<wbr>b</div>
<div id=e style="width:max-content">abc</div>
<div id=f style="width:max-content;word-space-transform:space"><span style="word-space-transform:none">a&#x200B;b</span>c</div>`, 800, 600)
	if a, b := rectOf(t, p, "a").W, rectOf(t, p, "b").W; !near(a, b) {
		t.Errorf("width %v, want %v", a, b)
	}
	if c := rectOf(t, p, "c").W; !near(c, rectOf(t, p, "e").W) {
		t.Errorf("collapsing: width %v, want three characters", c)
	}
	if d := rectOf(t, p, "d").W; d < 2*12+15 {
		t.Errorf("ideographic space: width %v, want two letters and a wide space", d)
	}
	if f, e := rectOf(t, p, "f").W, rectOf(t, p, "e").W; !near(f, e) {
		t.Errorf("none inside: width %v, want %v", f, e)
	}
}

func TestCursiveLettersJoinAcrossElementsOfOtherStyles(t *testing.T) {
	// CSS Text 3 section 4.4: a font change inside a cursive word does not
	// break the joining, but margin, border or padding between the letters
	// does.
	ps := []byte("\u0639\u0639\u0639")
	levels := make([]onefont.BidiLevel, len(ps))
	at := func(o int) int { return o }
	text := func(s, e int) item { return item{kind: itText, s: s, e: e, parent: -1} }
	pa := &para{ps: ps, levels: levels, items: []item{text(0, 2), text(2, 4), text(4, 6)}}
	if !joinsAcross(pa, 0, 1, at) || !joinsAcross(pa, 1, -1, at) || !joinsAcross(pa, 1, 1, at) {
		t.Error("letters in neighbouring elements do not join")
	}
	if joinsAcross(pa, 0, -1, at) || joinsAcross(pa, 2, 1, at) {
		t.Error("the ends of the paragraph ask for a joiner")
	}
	pa.items = []item{text(0, 2), {kind: itOpen, startW: 5, parent: -1}, text(2, 4)}
	if joinsAcross(pa, 0, 1, at) {
		t.Error("letters join across a margin")
	}
	pa.ps = []byte("\u0639a")
	pa.levels = pa.levels[:3]
	pa.items = []item{text(0, 2), text(2, 3)}
	if joinsAcross(pa, 0, 1, at) {
		t.Error("an Arabic letter joins a Latin one")
	}
}

func TestShapingBreaksAtRaisedBoxes(t *testing.T) {
	// CSS Text 3 section 4.4: shaping is cut at the boundary of an element
	// that is raised or lowered, even when it is several elements up.
	base := &Style{}
	raised := &Style{VerticalAlign: VerticalAlign{Kind: VerticalAlignSuper}}
	pa := &para{items: []item{
		{kind: itText, parent: -1, st: base},
		{kind: itOpen, parent: -1, st: raised},
		{kind: itOpen, parent: 1, st: base},
		{kind: itText, parent: 2, st: base},
		{kind: itText, parent: -1, st: base},
		{kind: itText, parent: 2, st: base},
	}}
	if sameShift(pa, 0, 3) {
		t.Error("text beside a raised box counts as at the same shift")
	}
	if !sameShift(pa, 3, 5) {
		t.Error("two texts inside the raised box are not at the same shift")
	}
	if !sameShift(pa, 0, 4) {
		t.Error("two texts of the line are not at the same shift")
	}
}

func TestLetterSpacingBetweenCharactersOnly(t *testing.T) {
	// CSS Text 4 section 8.2: no spacing follows the last character of a
	// line, and between inline boxes the smaller of the two spacings applies.
	p := newTestPage(t, `<body style="margin:0;font:20px monospace"><div id=a style="width:max-content;letter-spacing:10px">ab</div>
<div id=b style="width:max-content">a<span style="letter-spacing:12px">a</span>a</div>
<div id=c style="width:max-content">a<span style="letter-spacing:12px">aa</span>a</div>
<div id=d style="width:max-content;letter-spacing:10px">ab<span>cd</span>ef</div>`, 800, 600)
	ch := rectOf(t, p, "b").W / 3
	if a := rectOf(t, p, "a").W; !near(a, 2*ch+10) {
		t.Errorf("two letters spaced by 10: width %v, want %v", a, 2*ch+10)
	}
	if b := rectOf(t, p, "b").W; !near(b, 3*ch) {
		t.Errorf("a lone spaced letter: width %v, want %v", b, 3*ch)
	}
	if c := rectOf(t, p, "c").W; !near(c, 4*ch+12) {
		t.Errorf("two spaced letters: width %v, want %v", c, 4*ch+12)
	}
	if d := rectOf(t, p, "d").W; !near(d, 6*ch+50) {
		t.Errorf("inherited spacing across boxes: width %v, want %v", d, 6*ch+50)
	}
}
