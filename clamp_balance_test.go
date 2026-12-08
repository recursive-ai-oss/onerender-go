package onerender

import (
	"strings"
	"testing"
)

func allText(l *DisplayList) string {
	texts, _ := glyphRunTexts(l)
	return strings.Join(texts, "|")
}

// A line-clamp container balances the lines it keeps: the greedy clamp keeps
// two lines, balancing the text of those moves the 4 down, the second line no
// longer fits the height, and the clamp is made again on the balanced lines
// (CSS Overflow 4 section 5; CSS Text 4 section 5.2).
func TestLineClampReclampsAfterBalance(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;font-family:monospace;width:9.1ch;line-height:1;max-height:3lh;text-wrap:balance}span{font-size:2em}</style><div class=c>1 2 <span>3</span> <span>4</span> 5 6 <span>999</span></div>`)
	got := allText(l)
	if strings.Contains(got, "4") || strings.Contains(got, "5") || !strings.Contains(got, "…") || !strings.Contains(got, "3") {
		t.Fatalf("runs %q, want the text up to 3 and the ellipsis", got)
	}
}

// Content that fits greedily but not once balanced is clamped after the
// balance.
func TestLineClampBalanceCausesClamp(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;font-family:monospace;width:9.1ch;line-height:1;max-height:3lh;text-wrap:balance}span{font-size:2em}</style><div class=c>1 2 <span>3</span> <span>4</span> 5 6</div>`)
	got := allText(l)
	if strings.Contains(got, "4") || strings.Contains(got, "5") || !strings.Contains(got, "…") || !strings.Contains(got, "3") {
		t.Fatalf("runs %q, want the text up to 3 and the ellipsis", got)
	}
}

// A clamp container clips floats that hang past its limited block-end
// content edge, on the block axis only.
func TestLineClampClipsFloatsAtContentEdge(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><style>.c{line-clamp:auto;height:100px;padding-bottom:20px}aside{float:left;width:100px;height:200px;background:green}</style><div class=c><aside></aside></div>`)
	var clipped bool
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind == ItemPushClipRect || it.Kind == ItemPushClipRRect || it.Kind == ItemPushClipPath {
			clipped = true
		}
	}
	if !clipped {
		t.Fatal("no clip around the floats")
	}
}

// The end padding follows the margin edge of the last block, so a negative
// end margin that pulls it inside the border box makes no scrollbar.
func TestScrollNegativeEndMarginNoOverflow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=s style="width:100px;height:100px;box-sizing:border-box;overflow:auto;padding-bottom:10px"><div style="height:100px;margin-bottom:-10px;background:green"></div></div>`, 400, 400)
	m, ok := p.ScrollMetrics(byID(t, p, "s"))
	if !ok || m.VerticalBar || m.ScrollHeight != m.ClientHeight {
		t.Errorf("metrics %+v, want no overflow", m)
	}
}

// A box that is visibility: hidden draws no scrollbars, but its visible
// content still shows.
func TestHiddenScrollerDrawsNoScrollbars(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><div style="overflow:scroll;width:100px;height:100px;visibility:hidden"><div style="width:1000px;height:1000px;background:green;visibility:visible"></div></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var rects int
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemFillRect {
			rects++
		}
	}
	if rects != 1 {
		t.Errorf("%d filled rects, want only the content's", rects)
	}
}

// continue: discard on a multi-column container drops the content that would
// make overflow columns.
func TestContinueDiscardDropsOverflowColumns(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=m style="columns:3;gap:0;width:300px;height:40px;font:20px/20px Liberation Sans;continue:discard">a<br>b<br>c<br>d<br>e<br>f<br>g<br>h</div>`, 400, 400)
	n := 0
	stack := []*Fragment{p.Root()}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragColumn {
			n++
			continue
		}
		stack = append(stack, f.Children...)
	}
	if n != 3 {
		t.Errorf("%d columns, want 3", n)
	}
}

// A colour stop measured in lh uses the element's own line height.
func TestGradientStopInLineHeightUnits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=c style="width:100px;height:25px;font:25px Ahem;background:linear-gradient(to top, green 0, green 1lh, red 1lh)"></div>`, 400, 400)
	g := p.tree.nodes[byID(t, p, "c")].style.Paint.Layers[0].Image.Gradient
	if g == nil || len(g.Stops) != 3 || g.Stops[1].Pos.Px != 25 || g.Stops[2].Pos.Px != 25 {
		t.Errorf("gradient stops %+v, want both inner stops at 25px", g)
	}
}

// overflow-clip-margin: content-box on the last piece of a box that a column
// break cut ends at that piece's content edge, above its bottom padding and
// border (CSS Overflow 4 section 3.2).
func TestClipMarginContentBoxInLastColumn(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0;width:200px;height:50px;column-count:2;column-gap:0"><div style="height:50px;border:5px solid grey;padding:5px;overflow:clip;overflow-clip-margin:content-box"><div style="width:100px;height:50px;background:blue"></div></div>`)
	found := false
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Kind == ItemPushClipRect && it.Local.X >= 100 {
			found = true
			if it.Local.H != 25 {
				t.Errorf("clip %v in the second column, want a height of 25", it.Local)
			}
		}
	}
	if !found {
		t.Fatal("no clip in the second column")
	}
}

// Balancing a paragraph that may break inside a word still counts the lines
// the broken words make: the long word stays whole while it fits one line.
func TestBalanceKeepsWordsWhole(t *testing.T) {
	_, l := paintPage(t, `<body style="margin:0"><div style="font:20px monospace;width:15ch;overflow-wrap:break-word;text-wrap:balance">CONTROLLING YOUR BU</div>`)
	if got := allText(l); !strings.Contains(got, "CONTROLLING") {
		t.Errorf("runs %q, want CONTROLLING on one line", got)
	}
}
