package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// dumpFull renders every item of a list with its payload, scope links and
// index entry, so two lists compare equal only when a reader of either sees the
// same thing.
func dumpFull(l *DisplayList) string {
	var sb strings.Builder
	for i := range l.items {
		it := l.items[i]
		it.aux = 0
		fmt.Fprintf(&sb, "%d: %+v\n", i, it)
		switch it.Kind {
		case ItemGlyphRun:
			r := l.RunOf(i)
			ids, x, y, c := l.GlyphsOf(i)
			fmt.Fprintf(&sb, "   run face=%x size=%v origin=%v color=%v text=%q rtl=%v blur=%v bold=%v slant=%v shadow=%v\n   %v %v %v %v\n",
				FaceKey(r.Face), r.Size, r.Origin, r.Color, r.Text, r.RTL, r.Blur, r.SynthBold, r.SynthSlant, r.Shadow, ids, x, y, c)
		case ItemBorder:
			fmt.Fprintf(&sb, "   border %+v\n", *l.BorderOf(i))
		case ItemBoxShadow:
			fmt.Fprintf(&sb, "   shadow %+v\n", *l.ShadowOf(i))
		case ItemFillPath, ItemPushClipPath:
			fmt.Fprintf(&sb, "   path %+v\n", l.PathOf(i))
		case ItemImage:
			fmt.Fprintf(&sb, "   image %+v\n", *l.ImageOf(i))
		}
		if it.Paint.Kind != PaintSolid {
			g, st := l.GradientOf(it.Paint.Gradient)
			fmt.Fprintf(&sb, "   gradient %+v %+v\n", *g, st)
		}
		if it.ID != 0 {
			if j := l.Find(it.ID); j != i {
				fmt.Fprintf(&sb, "   id %x found at %d\n", uint64(it.ID), j)
			}
		}
	}
	fmt.Fprintf(&sb, "ids %d items %d\n", len(l.ids), len(l.items))
	return sb.String()
}

// samePaint fails the test when the retained list differs from a paint of the
// same page into a fresh list, naming the first difference.
func samePaint(tb testing.TB, p *Page, kept *DisplayList, what string) {
	tb.Helper()
	fresh := NewDisplayList()
	if err := p.Paint(fresh, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	a, b := dumpFull(kept), dumpFull(fresh)
	if a != b {
		tb.Fatalf("%s: the patched list differs from a fresh paint\n%s", what, firstDiff(a, b))
	}
}

// patchedPaint paints into the retained list and reports whether it was made
// without a full paint.
func patchedPaint(tb testing.TB, p *Page, kept *DisplayList) (patched bool) {
	tb.Helper()
	before := p.fullPaints
	if err := p.Paint(kept, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	return p.fullPaints == before
}

// A box whose colours change leaves the page where it was, and the retained
// list is patched over the items of that box alone: the result is the list a
// fresh paint makes, including when a background or an outline appears or goes.
func TestHoverRecolourPatchesList(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>
.r{height:24px;margin:0} .r:hover{background:#cde}
.b{background:#fafafa} .b:hover{background:#fed}
.s:hover{box-shadow:0 0 4px #888}
.d{padding:0}.d:hover{text-decoration-color:red}
.k:hover p{color:green}
</style>`)
	for i := 0; i < 60; i++ {
		cls := []string{"r", "r b", "r s", "r d", "r k"}[i%5]
		fmt.Fprintf(&sb, `<div class="%s">row %d <em>emphasis</em> text <span>span %d</span><p style="margin:0">inner</p></div>`, cls, i, i)
	}
	p := newTestPage(t, sb.String(), 400, 300)
	l := NewDisplayList()
	patchedPaint(t, p, l)
	patched := 0
	for step, y := range []float64{10, 30, 70, 100, 130, 12, 300, 50, 90, 10, 30, 300} {
		p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: y})
		p.Layout()
		if patchedPaint(t, p, l) {
			patched++
		}
		samePaint(t, p, l, fmt.Sprintf("step %d (y=%v)", step, y))
	}
	if patched < 6 {
		t.Errorf("only %d of 12 moves were patched", patched)
	}
}
