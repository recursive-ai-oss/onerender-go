package onerender

import (
	"math"
	"testing"
)

// An underline set on an inline reaches the text of a block inside it
// (CSS Text Decoration 3 section 2: it propagates to in-flow block children).
func TestUnderlineReachesBlockInsideInline(t *testing.T) {
	got := underlineSpans(t, `<style>body{margin:0;font:20px/1 "Liberation Serif"}</style><div><a href="#"><div>#</div></a></div>`)
	if len(got) != 1 {
		t.Fatalf("%d underline fills, want 1", len(got))
	}
}

// An outside marker that is taller than the first line makes that line
// taller, also when the line sits in a block inside the list item (CSS Lists
// 3 section 3.1: the marker is part of the first line box).
func TestBigMarkerGrowsFirstLineOfBlockChild(t *testing.T) {
	h := func(mk string) float64 {
		p := regressPage(t, `<style>ol{margin:0;padding-left:40px;font:16px/1 monospace}li::marker{`+mk+`}</style><ol><li><div id=d>C<br>D</div></li></ol>`, 400, 300)
		return rectOf(t, p, "d").H
	}
	plain, big := h(""), h("font-size:32px")
	if !near(plain, 32) {
		t.Fatalf("plain height = %v, want 32", plain)
	}
	if big <= plain+1 {
		t.Errorf("height with a big marker = %v, want more than %v", big, plain)
	}
}

// A percentage letter-spacing is of the element's own font size, also when
// it is inherited (CSS Text 4 section 8.2).
func TestLetterSpacingPercentIsOfOwnFontSize(t *testing.T) {
	p := regressPage(t, `<style>div{font-size:20px}</style><div id=a style="letter-spacing:10%">x</div><div id=b style="letter-spacing:calc(0.05em + 5%)">x</div><div id=c style="letter-spacing:10%;font-size:2px"><div id=d>x</div></div>`, 800, 600)
	for id, want := range map[string]float64{"a": 2, "b": 2, "d": 2} {
		if got := p.tree.nodes[byID(t, p, id)].style.LetterSpacing; !near(got, want) {
			t.Errorf("%s: letter-spacing = %v, want %v", id, got, want)
		}
	}
}

// A word-spacing percentage inside calc() is of the width of a space too.
func TestWordSpacingPercentInCalc(t *testing.T) {
	p := regressPage(t, `<style>div{font:20px "Liberation Serif"}</style><div id=a style="word-spacing:100%">x</div><div id=b style="word-spacing:calc(400% + 1em)">x</div>`, 800, 600)
	a := p.tree.nodes[byID(t, p, "a")].style.WordSpacing
	b := p.tree.nodes[byID(t, p, "b")].style.WordSpacing
	if a <= 0 || !near(b, 4*a+20) {
		t.Errorf("word-spacing 100%% = %v, calc(400%% + 1em) = %v, want 4 times the first plus 20", a, b)
	}
}

// A boundary between two texts breaks by the white-space of their nearest
// common ancestor, not of the text before it (CSS Text 3 section 5.1).
func TestBreakBetweenNowrapTextAndFollowingText(t *testing.T) {
	h := func(body string) float64 {
		p := regressPage(t, `<style>div{width:1.5em;font:20px/1 "Liberation Serif"}.n{white-space:nowrap}</style>`+body, 800, 600)
		return rectOf(t, p, "d").H
	}
	if got := h(`<div id=d><span class=n>ab-</span>cd</div>`); !near(got, 40) {
		t.Errorf("a break after nowrap text under a wrapping parent: height %v, want 40", got)
	}
	if got := h(`<div id=d class=n><span><span class=n>12345</span></span> 67890</div>`); !near(got, 20) {
		t.Errorf("nowrap parent: height %v, want one line", got)
	}
}

// A numeric tab-size counts spaces of the block container, whatever font or
// spacing the inline box holding the tab has (CSS Text 3 section 4.2).
func TestTabSizeUnitIsTheBlocksSpace(t *testing.T) {
	p := regressPage(t, `<style>div{white-space:pre;font:10px "Liberation Mono"}span{tab-size:4;font-size:40px;letter-spacing:5px}</style><div><span id=d>`+"\t"+`</span>X</div>`, 800, 600)
	r := []Rect{rectOf(t, p, "d")}
	// four spaces of the 10px block font are 24 px (Liberation Mono: 0.6 em).
	if !near(r[0].W, 24) {
		t.Errorf("tab width = %v, want 24", r[0].W)
	}
}

// Space separators other than the plain space hang at the end of a line, so
// they stay out of its max-content width (CSS Text 3 section 4.1.3).
func TestOtherSpaceSeparatorsHangAtLineEnd(t *testing.T) {
	p := regressPage(t, `<style>div{width:max-content;font:20px "Liberation Mono"}</style><div id=d>xx&#x2002;&#x2003; &#x2007;</div>`, 800, 600)
	// The two letters are 24.006 px, a width rounded up to 24.015625 as layout
	// units are 1/64 px; the hanging spaces would add 12 more.
	if r := rectOf(t, p, "d"); math.Abs(r.W-24) > 1.0/32 {
		t.Errorf("width = %v, want the two letters only (24)", r.W)
	}
}

// break-spaces gives a wrap opportunity after every preserved tab as well
// (CSS Text 3 section 5.1).
func TestBreakSpacesWrapsAfterEachTab(t *testing.T) {
	p := regressPage(t, `<style>div{font:20px/1 "Liberation Mono"}#test{white-space:break-spaces;width:1ch}</style><div id=test>X`+"\t\t\t\t\t"+`X</div>`, 800, 600)
	if r := rectOf(t, p, "test"); !near(r.H, 6*20) {
		t.Errorf("height = %v, want six lines", r.H)
	}
}
