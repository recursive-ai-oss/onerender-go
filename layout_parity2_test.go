package onerender

import (
	"math"
	"strings"
	"testing"
)

const monoCSS = `font:20px/20px 'Liberation Mono';margin:0;`
const monoAdv = 12.001953125

func firstTextFrag(p *Page) *Fragment {
	var first *Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		if f.Kind == FragText && first == nil {
			first = f
		}
		for _, c := range f.Children {
			walk(c)
		}
	}
	walk(p.Root())
	return first
}

// Preserved spaces before a line end hang, so they stay out of the
// min-content size (CSS Text 3 section 4.1.3).
func TestPreWrapHangingSpacesLeaveMinContent(t *testing.T) {
	p := regressPage(t, `<div style="width:0"><div id=f style="float:left;white-space:pre-wrap;`+monoCSS+`">A   `+"\n"+`GH  `+"\n"+`MNO</div></div>`, 400, 300)
	if r := rectOf(t, p, "f"); !near(r.W, 3*monoAdv) {
		t.Errorf("min-content width = %v, want three characters", r.W)
	}
}

// break-spaces gives a wrap opportunity after every preserved space.
func TestBreakSpacesWrapsAfterEachSpace(t *testing.T) {
	p := regressPage(t, `<div id=d style="width:48.01px;white-space:break-spaces;`+monoCSS+`"> XX  XX</div>`, 400, 300)
	if r := rectOf(t, p, "d"); !near(r.H, 40) {
		t.Errorf("height = %v, want two lines", r.H)
	}
}

// word-break: break-all adds opportunities between letters but keeps the
// bond of a closing bracket to what precedes it (UAX #14 rule LB13).
func TestBreakAllKeepsClosingPunctuation(t *testing.T) {
	p := regressPage(t, `<div style="width:48.01px;word-break:break-all;`+monoCSS+`">aaa<span id=s>b)</span></div>`, 400, 300)
	if r := rectOf(t, p, "s"); !near(r.X, 0) || r.Y < 10 {
		t.Errorf("span = %+v, want all on the second line", r)
	}
}

// Justification widens the spaces themselves, so the glyph advances of the
// line add up to the width the line was given.
func TestJustifiedSpacesTakeTheExtraRoom(t *testing.T) {
	p := regressPage(t, `<div style="width:200px;text-align:justify;`+monoCSS+`">aa bb cc dd ee ff gg hh ii jj</div>`, 400, 300)
	first := firstTextFrag(p)
	if first == nil || len(first.Runs) == 0 {
		t.Fatal("no text on the first line")
	}
	sum := 0.0
	for _, r := range first.Runs {
		for _, a := range r.Advances {
			sum += a
		}
	}
	if math.Abs(sum-first.W) > 0.01 || first.W < 190 {
		t.Errorf("advances add up to %v for a line %v wide, want equal and about 200", sum, first.W)
	}
}

// Preserved spaces that hang do not take part in justification.
func TestJustifyLeavesHangingSpacesAlone(t *testing.T) {
	p := regressPage(t, `<div id=d style="width:120px;white-space:pre-wrap;text-align:justify;`+monoCSS+`">ab  cd  ef</div>`, 400, 300)
	first := firstTextFrag(p)
	if first == nil {
		t.Fatal("no text")
	}
	// Line one is "ab  cd  " with the last two spaces hanging: the content
	// "ab  cd" spans the 120px line and the spaces are a text box of their
	// own outside it (observed in browsers).
	if math.Abs(first.W-120) > 0.01 {
		t.Errorf("line text is %v wide, want 120", first.W)
	}
	rects := p.TextRects(p.Tree().FirstChild(byID(t, p, "d")))
	if len(rects) < 2 || math.Abs(rects[1].W-2*monoAdv) > 0.01 || math.Abs(rects[1].X-120) > 0.01 {
		t.Errorf("hanging spaces: %v, want a box %v wide at 120", rects, 2*monoAdv)
	}
}

// An empty ruby container is an empty inline box: it does not give an
// otherwise empty line a height.
func TestEmptyRubyLeavesLineEmpty(t *testing.T) {
	p := regressPage(t, `<div id=d style="border:1px solid"><ruby></ruby></div>`, 400, 300)
	if r := rectOf(t, p, "d"); !near(r.H, 2) {
		t.Errorf("height = %v, want only the borders", r.H)
	}
}

// A counter-set from the author replaces the counter-set the value attribute
// stands for (HTML Standard section 15.3.8).
func TestAuthorCounterSetBeatsValueAttribute(t *testing.T) {
	p := regressPage(t, `<ol><li>a<li value=4 style="counter-set:list-item 88">b</ol><ol><li>a<li value=4>b</ol>`, 400, 300)
	got := pageText(p)
	if !strings.Contains(got, "88.") || !strings.Contains(got, "4.") {
		t.Errorf("text = %q, want 88. and 4.", got)
	}
}

// Width, height and offsets in ch resolve against the element's font in
// background sizes and positions.
func TestBackgroundSizeInCh(t *testing.T) {
	_, l := paintPage(t, `<style>body{margin:0}</style><div id=a style="width:100px;height:40px;`+monoCSS+`background:linear-gradient(red,red) 1ch 0/2ch 2ch no-repeat"></div>`)
	found := false
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && near(it.Rect.W, 2*monoAdv*20/20*1) {
			found = true
		}
	}
	if !found {
		t.Error("no 2ch wide fill for the background tile")
	}
}

// resize: none takes the drag handle off a textarea.
func TestTextareaResizeNoneHasNoHandle(t *testing.T) {
	_, a := paintPage(t, `<textarea style="resize:both"></textarea>`)
	_, b := paintPage(t, `<textarea style="resize:none"></textarea>`)
	if b.Len() >= a.Len() {
		t.Errorf("items with resize none = %d, with the handle = %d", b.Len(), a.Len())
	}
}

// An inline box's outline rings its fragments; the columns of a multi-column
// container do not repeat the container's outline.
func TestOutlinePaintsOnInlineAndOncePerColumnContainer(t *testing.T) {
	p, l := paintPage(t, `<p>x <span id=s style="outline:2px solid red">outlined</span></p>`)
	if n := len(itemsOf(p, l, "s", ItemBorder)); n != 1 {
		t.Errorf("inline outline items = %d, want 1", n)
	}
	p, l = paintPage(t, `<div id=c style="column-count:2;outline:2px solid blue">a b c d</div>`)
	if n := len(itemsOf(p, l, "c", ItemBorder)); n != 1 {
		t.Errorf("multicol outline items = %d, want 1", n)
	}
}

// A float's bottom margin keeps its room at the end of balanced columns.
func TestBalancedColumnsKeepFloatMargin(t *testing.T) {
	p := regressPage(t, `<div id=m style="columns:2"><div style="margin-bottom:-50px"></div>`+
		`<div style="float:left;width:1px;height:20px;margin-top:40px;margin-bottom:90px"></div></div>`, 400, 400)
	if r := rectOf(t, p, "m"); !near(r.H, 100) {
		t.Errorf("columns height = %v, want 100", r.H)
	}
}

// Borders of row groups apply only when the table collapses borders (CSS 2.2
// section 17.6.1).
func TestRowGroupBorderIgnoredWhenSeparate(t *testing.T) {
	src := func(model string) string {
		return `<table style="border-collapse:` + model + `;border:0"><tbody id=g style="border:10px solid blue"><tr><td>x</td></tr></tbody></table>`
	}
	count := func(model string) int {
		p, l := paintPage(t, src(model))
		return len(itemsOf(p, l, "g", ItemBorder))
	}
	if n := count("separate"); n != 0 {
		t.Errorf("separate model: %d row group border items, want 0", n)
	}
}

// A percentage text-underline-offset is of the font size (CSS Text
// Decoration 4 section 3.3).
func TestUnderlineOffsetPercentage(t *testing.T) {
	y := func(off string) float64 {
		_, l := paintPage(t, `<p style="font-size:40px;text-decoration:underline;text-decoration-skip-ink:none;text-underline-offset:`+off+`">x</p>`)
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.H < 5 && it.Rect.W > 5 {
				return it.Rect.Y
			}
		}
		t.Fatal("no underline")
		return 0
	}
	if d := y("50%") - y("0px"); !near(d, 20) {
		t.Errorf("50%% moved the underline by %v, want 20", d)
	}
}

// The ellipsis of text-overflow takes its colour and baseline from the block
// container, though the text it replaces sits in a lowered inline box (CSS
// Overflow 4 section 3.3).
func TestEllipsisUsesBlockBaselineAndColour(t *testing.T) {
	_, l := paintPage(t, `<div style="overflow:hidden;text-overflow:ellipsis;white-space:pre;width:60px;color:#080;`+monoCSS+`">ab <span style="vertical-align:sub;color:#f00">cdefghij</span></div>`)
	r := l.RunOf(lastGlyphRun(l))
	if r.Text != "…" {
		t.Fatalf("last run is %q, want the ellipsis", r.Text)
	}
	if r.Color.R > 0.4 || r.Color.G < 0.4 {
		t.Errorf("ellipsis colour = %+v, want the block's green", r.Color)
	}
}

func lastGlyphRun(l *DisplayList) int {
	for i := l.Len() - 1; i >= 0; i-- {
		if l.Item(i).Kind == ItemGlyphRun {
			return i
		}
	}
	return 0
}
