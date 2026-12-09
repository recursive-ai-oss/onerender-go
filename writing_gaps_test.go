package onerender

import "testing"

// The inline content around a block child of a bidi-override block is still
// overridden: the anonymous block that holds it takes the override.
func TestBidiOverrideReachesAnonymousBlocks(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div style="direction:rtl;unicode-bidi:bidi-override;width:200px">x<span id=a>A</span><span id=b>B</span><div>c</div>y</div></body>`, 400, 300)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if !(b.X < a.X) {
		t.Fatalf("B at %v, A at %v: the override left the text in logical order", b.X, a.X)
	}
}

// A block of another writing mode than its parent's is a formatting context
// of its own even when the blocks stack the same way, so it clears floats
// instead of running beside them.
func TestSidewaysBlockBesideFloatsIsContained(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>html{writing-mode:vertical-rl}div{block-size:100px}
#a{float:left;inline-size:50%}#b{clear:left;float:left;inline-size:25%}#c{inline-size:75%;writing-mode:sideways-rl}</style><body style="margin:0"><div id=a>&nbsp;</div><div id=b>&nbsp;</div><div id=c>&nbsp;</div>`, 800, 600)
	b, c := rectOf(t, p, "b"), rectOf(t, p, "c")
	if c.Y < b.Y+b.H-0.01 {
		t.Fatalf("c at y=%v overlaps the float above it (ends at %v)", c.Y, b.Y+b.H)
	}
}

func composeMatrix(m, n Matrix) Matrix {
	// m applied after n.
	return Matrix{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

// glyphOrigins returns the page position of each glyph run's origin, by the
// colour of the run.
func glyphOrigins(t *testing.T, p *Page) map[Color][2]float64 {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	out := map[Color][2]float64{}
	stack := []Matrix{{1, 0, 0, 1, 0, 0}}
	for i, it := range l.Items() {
		switch it.Kind {
		case ItemPushTransform:
			stack = append(stack, composeMatrix(stack[len(stack)-1], it.Matrix))
		case ItemPopTransform:
			stack = stack[:len(stack)-1]
		case ItemGlyphRun:
			m := stack[len(stack)-1]
			r := l.RunOf(i)
			o := r.Origin
			out[r.Color] = [2]float64{m[0]*o[0] + m[2]*o[1] + m[4], m[1]*o[0] + m[3]*o[1] + m[5]}
		}
	}
	return out
}

// Text shadow offsets are physical: in a vertical line the shadow of the
// turned text still lies right and down.
func TestTextShadowOffsetIsPhysicalInVerticalLines(t *testing.T) {
	for _, orient := range []string{"mixed", "upright"} {
		p := newTestPage(t, `<body style="margin:0"><div style="writing-mode:vertical-rl;text-orientation:`+orient+`;font:50px/1 Ahem;color:#000;text-shadow:4px 10px 0 #f00">XX</div></body>`, 400, 300)
		o := glyphOrigins(t, p)
		red, black := o[Color{R: 1, A: 1}], o[Color{A: 1}]
		if dx, dy := red[0]-black[0], red[1]-black[1]; dx < 3.99 || dx > 4.01 || dy < 9.99 || dy > 10.01 {
			t.Errorf("%s: shadow is offset by (%v, %v), want (4, 10)", orient, dx, dy)
		}
	}
}

// A cell whose writing mode runs along the other axis aligns its lines within
// the row's height by its own text-align, even when its vertical-align is the
// default.
func TestOrthogonalCellTextAlign(t *testing.T) {
	p := newTestPage(t, `<style>table{font:20px/1 Ahem;border-spacing:0}td{padding:0;writing-mode:vertical-rl}</style><body style="margin:0"><table><tr><td>XXXXX</td><td style="text-align:center">X</td><td style="text-align:right">X</td></tr></table>`, 800, 600)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var f []float64
	for _, it := range l.Items() {
		if it.Kind == ItemPushTransform {
			f = append(f, it.Matrix[5])
		}
	}
	if len(f) != 3 || f[0] != 0 || f[1] != 40 || f[2] != 80 {
		t.Fatalf("line offsets along the cells %v, want [0 40 80]", f)
	}
}

// A combined cell that holds only collapsible white space still takes its em,
// and a preserved line break inside a combined cell does not end the line.
func TestCombinedCellKeepsSpaceAndBreak(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>.v{writing-mode:vertical-rl}.v span{text-combine-upright:all}</style><body style="margin:0;font:16px/1 Ahem"><div class=v><div id=a style="display:inline-block">XX<span> </span></div></div><div class=v><div id=b style="display:inline-block">XX<span style="display:inline-block;height:1em"></span></div></div><div class=v style="white-space:pre"><div id=c style="display:inline-block">XX<span>X
X</span>XX</div></div>`, 800, 600)
	a, b, c := rectOf(t, p, "a"), rectOf(t, p, "b"), rectOf(t, p, "c")
	if a.H != b.H {
		t.Errorf("space cell column is %v long, an em-high box makes %v", a.H, b.H)
	}
	if c.W != a.W {
		t.Errorf("preserved break inside a combined cell made %v columns' width, want one line (%v)", c.W, a.W)
	}
}

// With classic scrollbars a vertical-rl scroller keeps its vertical bar on the
// right and its content starts at the edge of the scrollport, beside the bar.
func TestVerticalRlScrollerBarRoom(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><body style="margin:0"><div id=c style="width:300px;height:200px;writing-mode:vertical-rl;overflow:scroll"><div id=t style="width:500px"><br></div></div></body>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	m, _ := p.ScrollMetrics(byID(t, p, "c"))
	if m.ClientWidth != 285 || m.ClientHeight != 185 {
		t.Fatalf("scrollport %vx%v, want 285x185", m.ClientWidth, m.ClientHeight)
	}
	if r := rectOf(t, p, "t"); r.X+r.W != 285 {
		t.Fatalf("content ends at %v, want the scrollport's right edge 285", r.X+r.W)
	}
}
