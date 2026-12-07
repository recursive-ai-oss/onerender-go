package onerender

import "testing"

// An opening bracket at the start of the first line hangs in the indent: the
// text after it starts where the line would have started.
func TestHangingPunctuationFirst(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px/1 Ahem"><div id=a style="hanging-punctuation:first"><span id=s>(</span><span id=t>x</span></div>`, 400, 200)
	if x := rectOf(t, p, "t").X; !near(x, 0) {
		t.Errorf("text after a hanging bracket starts at %v, want 0", x)
	}
}

// A closing bracket at the end of the last line hangs and does not count
// toward the line's width.
func TestHangingPunctuationLast(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px/1 Ahem"><div id=a style="width:64px;hanging-punctuation:last">ab c)</div><div id=b style="width:64px">ab c)</div>`, 400, 200)
	if a, b := rectOf(t, p, "a").H, rectOf(t, p, "b").H; !near(a, 16) || !near(b, 32) {
		t.Errorf("heights %v and %v, want 16 and 32", a, b)
	}
}

// Collapsible ogham spaces at the end of a line go like spaces.
func TestTrailingOghamSpaceCollapses(t *testing.T) {
	p := newTestPage(t, "<meta charset=utf-8><body style='margin:0;font:16px/1 Ahem'><div id=a style='width:min-content'>ab\u1680cd</div><div id=b style='width:min-content'>ab<br>cd</div>", 400, 200)
	if a, b := rectOf(t, p, "a").W, rectOf(t, p, "b").W; !near(a, b) {
		t.Errorf("widths %v and %v differ", a, b)
	}
}

// word-break: manual finds no word boundaries in Thai.
func TestWordBreakManualKeepsThai(t *testing.T) {
	p := newTestPage(t, "<meta charset=utf-8><body style='margin:0;font:16px/1 Ahem'><div id=a lang=th style='width:1px;word-break:manual'>\u0e01\u0e23\u0e38\u0e07\u0e40\u0e17\u0e1e</div>", 400, 200)
	if h := rectOf(t, p, "a").H; !near(h, 16) {
		t.Errorf("height %v, want one line", h)
	}
}

// Between two atomic inlines in spans that do not wrap, the container's
// white-space decides, so the line may break between them.
func TestBreakBetweenAtomicsUsesCommonAncestor(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 Ahem"><div id=a style="width:20px"><span style="white-space:pre"><img width=20 height=20></span><span style="white-space:pre"><img width=20 height=20></span></div>`, 400, 200)
	if h := rectOf(t, p, "a").H; h < 40 {
		t.Errorf("height %v, want two lines of images", h)
	}
}

// An ideographic space at the start of the first line hangs with the first
// value, so the text after it starts at the line's edge.
func TestHangingPunctuationFirstIdeographicSpace(t *testing.T) {
	p := newTestPage(t, "<meta charset=utf-8><body style='margin:0;font:16px/1 Ahem'><div style='hanging-punctuation:first'><span>\u3000</span><span id=t>x</span></div>", 400, 200)
	if x := rectOf(t, p, "t").X; !near(x, 0) {
		t.Errorf("text after a hanging ideographic space starts at %v, want 0", x)
	}
}

// Hanging marks lie outside the line, so a shrink-to-fit box does not grow for
// them (CSS Text 3 section 8.1).
func TestHangingPunctuationShrinkToFit(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px/1 Ahem"><div id=a style="float:left;hanging-punctuation:first last">(abc)</div><div id=b style="float:left;clear:left">(abc)</div>`, 400, 200)
	if a, b := rectOf(t, p, "a").W, rectOf(t, p, "b").W; !near(a, 48) || !near(b, 80) {
		t.Errorf("widths %v and %v, want 48 and 80", a, b)
	}
}
