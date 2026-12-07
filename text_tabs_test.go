package onerender

import (
	"strings"
	"testing"
)

// Tab stops count from the container's content edge, so a text-indent moves
// the text but not the stops (CSS Text 3 section 4.2).
func TestTabStopsIgnoreTextIndent(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px monospace"><div style="white-space:pre;tab-size:8;text-indent:3ch"><span id=a>a	b</span></div><div style="white-space:pre;tab-size:8"><span id=b>a	b</span></div>`, 800, 600)
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); !near(a.X+a.W, b.X+b.W) {
		t.Errorf("stops moved with the indent: right edges %v and %v", a.X+a.W, b.X+b.W)
	}
}

// A length tab-size computes where it is declared and inherits as an absolute
// length, whatever font size the descendants have.
func TestTabSizeLengthInheritsAbsolute(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:10px monospace"><div style="tab-size:5em"><div style="white-space:pre;font-size:20px"><span id=a>	</span></div></div>`, 800, 600)
	if a := rectOf(t, p, "a"); !near(a.W, 50) {
		t.Errorf("tab is %v wide, want 50", a.W)
	}
}

// A tab shorter than half a ch moves on to the following stop: with stops 3px
// apart and a 12px ch, three tabs reach 18px rather than 9px.
func TestTabShorterThanHalfChMovesOn(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px monospace"><div style="white-space:pre;tab-size:3px"><span id=a>			</span></div><span id=z style="font:20px monospace">0</span>`, 800, 600)
	zero := rectOf(t, p, "z").W
	if a := rectOf(t, p, "a"); !near(a.W, 1.5*zero) {
		t.Errorf("three short tabs are %v wide, want %v", a.W, 1.5*zero)
	}
}

// Preserved tabs and spaces at the end of a wrapped line hang together and
// never push the line over its width.
func TestPreWrapTabsHangTogether(t *testing.T) {
	p := newTestPage(t, "<body style='margin:0;font:20px/1 Ahem'><div id=t style='white-space:pre-wrap;width:2ch'>X<wbr>X\t  \t\t XX</div>", 800, 600)
	if h := rectOf(t, p, "t").H; !near(h, 40) {
		t.Errorf("height %v, want two lines of 20", h)
	}
}

// Percentages in the margins and padding of an inline box are of the
// containing block's width (CSS 2.2 section 8.1).
func TestInlineEdgePercentages(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px monospace"><div style="width:400px"><span id=a style="margin-left:50%">abc</span><span id=b style="padding-left:10%">d</span></div>`, 800, 600)
	if a := rectOf(t, p, "a"); !near(a.X, 200) {
		t.Errorf("margin-left:50%% puts the box at %v, want 200", a.X)
	}
	if b := rectOf(t, p, "b"); !near(b.W, 40+9.6) {
		t.Errorf("padding-left:10%% box is %v wide, want %v", b.W, 40+9.6)
	}
}

// A tab-size in ch is measured with the element's own font: 20px monospace
// has a 12px zero, so 5ch is 60px.
func TestTabSizeChUsesFontAdvance(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px monospace"><div style="white-space:pre;tab-size:5ch"><span id=a>	</span></div><span id=z>0</span>`, 800, 600)
	zero := rectOf(t, p, "z").W
	if a := rectOf(t, p, "a"); !near(a.W, 5*zero) {
		t.Errorf("tab is %v wide, want %v", a.W, 5*zero)
	}
}

// A text-overflow string holding a line tabulation or a next-line character
// reads them as spaces, so no control box is drawn for them.
func TestTextOverflowStringCollapsesControls(t *testing.T) {
	if got := parseTextOverflow("\"Hi\\0BHi\""); got != "Hi Hi" {
		t.Errorf("line tabulation: %q", got)
	}
	if got := parseTextOverflow("\"Hi\\85 Hi\""); got != "Hi Hi" {
		t.Errorf("next line: %q", got)
	}
}

// An out-of-flow box written inline beside an inline box's start edge adds no
// soft wrap opportunity, so the edge stays with the text that follows it; one
// written as a block leaves the edge on the line before the opportunity.
func TestAbsoluteBesideInlineEdgeKeepsEdgeWithText(t *testing.T) {
	const page = `<body style="margin:0;font:10px/10px monospace"><div style="width:70px">aaaaaaa <b id=b style="position:relative"><%s style="position:absolute"></%s>target</b></div>`
	in := newTestPage(t, strings.ReplaceAll(page, "%s", "span"), 800, 600)
	if r := rectOf(t, in, "b"); r.Y < 9 {
		t.Errorf("inline-written box: the edge stayed on the first line (y=%v)", r.Y)
	}
	blk := newTestPage(t, strings.ReplaceAll(page, "%s", "div"), 800, 600)
	if r := rectOf(t, blk, "b"); r.Y > 1 {
		t.Errorf("block-written box: the edge moved to the second line (y=%v)", r.Y)
	}
}

// With dir=auto a preformatted block takes the direction of each line from
// that line's first strong character, so start alignment puts a line that
// begins with a right-to-left character at the right edge (UAX #9 rule P1,
// HTML rendering of pre[dir=auto]).
func TestPreAutoDirectionPerLine(t *testing.T) {
	p := newTestPage(t, "<meta charset=utf-8><body style=\"margin:0;font:10px/10px monospace\"><pre dir=auto id=p style=\"width:200px;margin:0;text-align:start\"><span id=a>abc</span>\n<span id=b>\u05d0\u05d1\u05d2</span></pre>", 800, 600)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if a.X > 1 {
		t.Errorf("first line starts at %v, want the left edge", a.X)
	}
	if b.X+b.W < 199 {
		t.Errorf("Hebrew line ends at %v, want the right edge", b.X+b.W)
	}
}
