package raster_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// longScrollerDoc is a page with a long list in a scroller, a long textarea,
// and a long list in the page itself.
func longScrollerDoc() string {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><div id=box style="height:200px;width:300px;overflow:auto;border:2px solid #369"><ul style="margin:0;padding:0 0 0 20px">`)
	for i := range 1500 {
		fmt.Fprintf(&sb, `<li style="padding:2px">Row %d <b>bold</b> <span style="border:1px solid red;padding:0 2px">tag %d</span></li>`, i, i)
	}
	sb.WriteString(`</ul></div><textarea id=ta style="width:300px;height:100px">`)
	for i := range 2000 {
		fmt.Fprintf(&sb, "line %d of the text area\n", i)
	}
	sb.WriteString(`</textarea>`)
	for i := range 800 {
		fmt.Fprintf(&sb, `<p style="margin:3px 8px;box-shadow:0 0 4px #888">Paragraph %d with <i>some</i> words that run on and on and on and on until the line wraps around.</p>`, i)
	}
	return sb.String()
}

func cullPage(t testing.TB, src string, w, h float64) *onerender.Page {
	t.Helper()
	p := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: onerender.NewRegisteredFonts()})
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	return p
}

func nodeByID(t testing.TB, p *onerender.Page, id string) onerender.NodeID {
	t.Helper()
	tr := p.Tree()
	for n := onerender.NodeID(1); int(n) < tr.Len(); n++ {
		if v, ok := tr.Attr(n, "id"); ok && v == id {
			return n
		}
	}
	t.Fatalf("no element %q", id)
	return 0
}

// rasterOf paints the page into l and returns its pixels.
func rasterOf(t testing.TB, p *onerender.Page, l *onerender.DisplayList, opts onerender.PaintOptions, w, h int) []byte {
	t.Helper()
	if err := p.Paint(l, opts); err != nil {
		t.Fatal(err)
	}
	img, err := raster.Render(l, w, h, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return img.Pix
}

// A paint that leaves out what lies far outside the clip of a long scroller
// draws the pixels of one that leaves nothing out (a paint with tags never
// does), at every scroll position, and holds far fewer items.
func TestCulledPaintEqualsFullPaint(t *testing.T) {
	const w, h = 400, 300
	p := cullPage(t, longScrollerDoc(), w, h)
	box, ta := nodeByID(t, p, "box"), nodeByID(t, p, "ta")
	root := p.Root().Node
	rng := rand.New(rand.NewSource(7))
	lc, lf := onerender.NewDisplayList(), onerender.NewDisplayList()
	minRatio := 1.0
	for i := range 40 {
		switch rng.Intn(3) {
		case 0:
			p.ScrollTo(box, 0, float64(rng.Intn(40000)))
		case 1:
			p.ScrollTo(ta, 0, float64(rng.Intn(40000)))
		default:
			p.ScrollTo(root, 0, float64(rng.Intn(40000)))
		}
		a := rasterOf(t, p, lc, onerender.PaintOptions{}, w, h)
		b := rasterOf(t, p, lf, onerender.PaintOptions{Tags: true}, w, h)
		if !bytes.Equal(a, b) {
			t.Fatalf("step %d: culled paint differs from the full paint", i)
		}
		if r := float64(lc.Len()) / float64(lf.Len()); r < minRatio {
			minRatio = r
		}
	}
	if minRatio > 0.2 {
		t.Fatalf("the culled list held %.0f%% of the items of the full one at best", minRatio*100)
	}
}

// A list painted for scroll patching follows a scroll inside the margin by
// moving a matrix and asks for a new paint beyond it; either way the pixels
// are those of a full paint.
func TestCulledScrollPatch(t *testing.T) {
	const w, h = 400, 300
	p := cullPage(t, longScrollerDoc(), w, h)
	box := nodeByID(t, p, "box")
	l, lf := onerender.NewDisplayList(), onerender.NewDisplayList()
	opts := onerender.PaintOptions{ScrollPatch: true}
	p.ScrollTo(box, 0, 3000)
	rasterOf(t, p, l, opts, w, h)
	var d onerender.DamageRegion
	p.ScrollTo(box, 0, 3100)
	if p.PatchAnimations(l, &d) {
		t.Fatal("a scroll of 100 px inside the margin asked for a paint")
	}
	img, err := raster.Render(l, w, h, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(img.Pix, rasterOf(t, p, lf, onerender.PaintOptions{Tags: true}, w, h)) {
		t.Fatal("patched list differs from a full paint after a small scroll")
	}
	p.ScrollTo(box, 0, 3000+5000)
	if !p.PatchAnimations(l, &d) {
		t.Fatal("a scroll far past the margin did not ask for a paint")
	}
	if !bytes.Equal(rasterOf(t, p, l, opts, w, h), rasterOf(t, p, lf, onerender.PaintOptions{Tags: true}, w, h)) {
		t.Fatal("repainted list differs from a full paint after a large scroll")
	}
}

func BenchmarkPaintLongList(b *testing.B) {
	src := longScrollerDoc()
	for _, tags := range []bool{false, true} {
		name := "culled"
		if tags {
			name = "full"
		}
		b.Run(name, func(b *testing.B) {
			p := cullPage(b, src, 400, 300)
			p.ScrollTo(p.Root().Node, 0, 4000)
			l := onerender.NewDisplayList()
			if err := p.Paint(l, onerender.PaintOptions{Tags: tags}); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			y := 4000.0
			for b.Loop() {
				y += 7
				p.ScrollTo(p.Root().Node, 0, y)
				if err := p.Paint(l, onerender.PaintOptions{Tags: tags}); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(l.Len()), "items")
		})
	}
}
