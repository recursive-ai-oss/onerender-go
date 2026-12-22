package onerender

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"testing"
)

const canvasPage = `<!DOCTYPE html><style>body{margin:0}canvas{display:block}
#fit{width:100px;height:100px;object-fit:contain;border:2px solid black;border-radius:6px}
#half{width:40px}</style>
<canvas id=plain>fallback words</canvas><canvas id=fit width=10 height=10></canvas><canvas id=half></canvas><p id=after>after</p>`

func solidRGBA(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// imageItems returns the image items of a fresh paint of the page.
func imageItems(t *testing.T, p *Page) (rects []Rect, data []ImageData) {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i, it := range l.Items() {
		if it.Kind == ItemImage {
			rects, data = append(rects, it.Rect), append(data, *l.ImageOf(i))
		}
	}
	return rects, data
}

// A bitmap is the canvas's natural size, and a page that gets it after a
// layout equals one that had it before the first.
func TestCanvasImageSizeAndFit(t *testing.T) {
	for _, scripting := range []bool{false, true} {
		load := func() *Page {
			p := NewPage(Options{Width: 500, Height: 600, Fonts: loadTestFonts(t), Scripting: scripting})
			if err := p.LoadDocument(parseHTML(t, canvasPage)); err != nil {
				t.Fatal(err)
			}
			return p
		}
		set := func(p *Page) {
			for _, id := range []string{"plain", "fit", "half"} {
				if !p.SetCanvasImage(byID(t, p, id), ImageInfo{Pixels: solidRGBA(80, 40, color.RGBA{255, 0, 0, 255})}) {
					t.Fatal("not set")
				}
			}
		}
		fresh := load()
		set(fresh)
		late := load()
		late.Layout()
		before, beforeList := dumpGeometry(late), dumpList(late)
		set(late)
		if g, w := dumpGeometry(late), dumpGeometry(fresh); g != w {
			t.Fatalf("scripting %v: geometry\nwant %s\ngot %s", scripting, w, g)
		}
		if g, w := dumpList(late), dumpList(fresh); g != w {
			t.Fatalf("scripting %v: list\nwant %s\ngot %s", scripting, w, g)
		}
		if r := rectOf(t, late, "plain"); r.W != 80 || r.H != 40 {
			t.Errorf("plain is %v, want 80x40", r)
		}
		if r := rectOf(t, late, "half"); r.W != 40 || r.H != 20 {
			t.Errorf("half is %v, want 40x20", r)
		}
		rects, data := imageItems(t, late)
		if len(rects) != 3 || rects[1] != (Rect{2, 40 + 2 + 25, 100, 50}) || data[1].Src != (Rect{0, 0, 80, 40}) {
			t.Fatalf("contain: rects %v data %v", rects, data)
		}
		for _, id := range []string{"plain", "fit", "half"} {
			if !late.ClearCanvasImage(byID(t, late, id)) {
				t.Fatal("not cleared")
			}
		}
		if g := dumpGeometry(late); g != before {
			t.Fatalf("scripting %v: cleared geometry\nwant %s\ngot %s", scripting, before, g)
		}
		if g := dumpList(late); g != beforeList {
			t.Fatalf("scripting %v: cleared list\nwant %s\ngot %s", scripting, beforeList, g)
		}
	}
}

func TestCanvasImageHosts(t *testing.T) {
	p := newScriptPage(t, `<canvas id=c></canvas><p id=p>x</p>`, 500, 400)
	c := byID(t, p, "c")
	pix := image.NewRGBA(image.Rect(0, 0, 3, 1))
	pix.SetRGBA(0, 0, color.RGBA{10, 20, 30, 255})
	pix.SetRGBA(1, 0, color.RGBA{64, 32, 0, 128})
	if !p.SetCanvasImage(c, ImageInfo{Pixels: pix}) {
		t.Fatal("not set")
	}
	_, data := imageItems(t, p)
	w, h, rgba, ok := p.ImagePixels(data[0].Image)
	var want []byte
	for x := range 3 {
		n := color.NRGBAModel.Convert(pix.At(x, 0)).(color.NRGBA)
		want = append(want, n.R, n.G, n.B, n.A)
	}
	if !ok || w != 3 || h != 1 || !slices.Equal(rgba, want) {
		t.Fatalf("pixels %d %d %v %v, want %v", w, h, rgba, ok, want)
	}
	// Changed in place.
	pix.SetRGBA(0, 0, color.RGBA{0, 255, 0, 255})
	if !p.InvalidateCanvas(c) {
		t.Fatal("not invalidated")
	}
	if _, _, rgba, _ = p.ImagePixels(data[0].Image); rgba[1] != 255 {
		t.Errorf("pixels after invalidation %v", rgba)
	}
	// A host that draws with its own handle.
	if !p.SetCanvasImage(c, ImageInfo{Width: 120, Height: 60, Handle: 42}) {
		t.Fatal("not set")
	}
	_, data = imageItems(t, p)
	if len(data) != 1 || data[0].Host != 42 || data[0].Version == 0 {
		t.Fatalf("data %+v", data)
	}
	if h, ok := p.HostImage(data[0].Image); !ok || h != 42 {
		t.Errorf("HostImage %v %v", h, ok)
	}
	if r := rectOf(t, p, "c"); r.W != 120 || r.H != 60 {
		t.Errorf("canvas is %v", r)
	}
	for _, info := range []ImageInfo{{}, {Width: -1, Height: 4}, {Width: 1e30, Height: 1}} {
		if p.SetCanvasImage(c, info) {
			t.Errorf("set %+v", info)
		}
	}
	if p.SetCanvasImage(byID(t, p, "p"), ImageInfo{Width: 1, Height: 1}) || p.SetCanvasImage(NoNode, ImageInfo{Width: 1, Height: 1}) ||
		p.ClearCanvasImage(byID(t, p, "p")) || p.InvalidateCanvas(NodeID(1<<20)) {
		t.Error("accepted a node that is no canvas")
	}
}

// New pixels of the same size paint the canvas again and nothing else, with
// no layout.
func TestCanvasImageSameSizeDamagesOnlyTheCanvas(t *testing.T) {
	p := newScriptPage(t, `<style>body{margin:0}canvas{display:block;margin:30px}</style><p>above</p><canvas id=c width=50 height=20></canvas><p>below</p>`, 500, 400)
	c := byID(t, p, "c")
	r := NewRetainedList()
	frame := func() []Rect {
		t.Helper()
		r.ClearDamage()
		if err := p.Paint(r.Begin(), PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := r.Commit(); err != nil {
			t.Fatal(err)
		}
		return r.Damage().Rects()
	}
	frame()
	box := rectOf(t, p, "c")
	step := func(name string, change func() bool) {
		t.Helper()
		layouts := p.LayoutCount()
		m := p.markFrame()
		if !change() {
			t.Fatal(name, "refused")
		}
		if got := p.changeSince(m); got != ChangeRepaint {
			t.Errorf("%s: change %v, want a repaint", name, got)
		}
		if got := frame(); len(got) != 1 || got[0] != box {
			t.Errorf("%s: damage %v, want %v", name, got, box)
		}
		if p.LayoutCount() != layouts {
			t.Errorf("%s: laid out again", name)
		}
	}
	img := solidRGBA(50, 20, color.RGBA{0, 0, 255, 255})
	// The first bitmap of the blank canvas's own size moves nothing either.
	step("first", func() bool { return p.SetCanvasImage(c, ImageInfo{Pixels: img}) })
	step("replaced", func() bool { return p.SetCanvasImage(c, ImageInfo{Pixels: img}) })
	step("invalidated", func() bool { return p.InvalidateCanvas(c) })
	if got := frame(); len(got) != 0 {
		t.Errorf("unchanged frame damages %v", got)
	}
	step("cleared", func() bool { return p.ClearCanvasImage(c) })
}

// A canvas keeps its bitmap through edits of the document, loses it when it
// is gone, and the table entries of gone canvases are used again.
func TestCanvasImageLifetime(t *testing.T) {
	p := NewPage(Options{Width: 300, Height: 300, Fonts: loadTestFonts(t), Scripting: true})
	doc := parseHTML(t, `<div id=box><canvas id=c></canvas></div>`)
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	c := byID(t, p, "c")
	if !p.SetCanvasImage(c, ImageInfo{Width: 30, Height: 10, Handle: 7}) {
		t.Fatal("not set")
	}
	ed := doc.Edit()
	if err := ed.SetAttribute(doc.ElementByID("box"), "title", "x"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	if _, data := imageItems(t, p); len(data) != 1 || data[0].Host != 7 {
		t.Fatalf("after an edit: %+v", data)
	}
	// Out of the tree and back.
	tree := p.Tree()
	parent := byID(t, p, "box")
	tree.Remove(c)
	if _, data := imageItems(t, p); len(data) != 0 {
		t.Fatalf("removed canvas painted: %+v", data)
	}
	tree.AppendChild(parent, c)
	if _, data := imageItems(t, p); len(data) != 1 || data[0].Host != 7 {
		t.Fatalf("inserted again: %+v", data)
	}
	// Far more canvases than the table holds, one at a time, then held at once.
	for i := range maxPageImages + 10 {
		n := tree.NewElement("canvas", nil)
		tree.AppendChild(parent, n)
		if !p.SetCanvasImage(n, ImageInfo{Width: 1, Height: 1, Handle: uint64(i)}) {
			t.Fatalf("canvas %d refused", i)
		}
		tree.Remove(n)
		tree.Free(n)
	}
	refused := 0
	for i := range maxPageImages + 10 {
		n := tree.NewElement("canvas", nil)
		tree.SetAttr(n, "id", "m"+strconv.Itoa(i))
		tree.AppendChild(parent, n)
		if !p.SetCanvasImage(n, ImageInfo{Width: 1, Height: 1}) {
			refused++
		}
	}
	// The first canvas still holds one.
	if refused != 11 {
		t.Errorf("%d refused past the limit of %d", refused, maxPageImages)
	}
	if err := p.LoadDocument(parseHTML(t, `<canvas id=c></canvas>`)); err != nil {
		t.Fatal(err)
	}
	if _, data := imageItems(t, p); len(data) != 0 {
		t.Fatalf("a new document shows %+v", data)
	}
	if !p.SetCanvasImage(byID(t, p, "c"), ImageInfo{Width: 1, Height: 1}) {
		t.Error("the table stays full after a load")
	}
}

// A canvas of a nested document repaints the page that shows it.
func TestCanvasImageInFrame(t *testing.T) {
	p := newScriptPage(t, `<body style="margin:0"><iframe id=fr style="border:0" srcdoc="<body style='margin:0'><canvas id=c></canvas>"></iframe>`, 400, 300)
	fd := p.FrameDocument(byID(t, p, "fr"))
	if fd == nil {
		t.Fatal("no frame")
	}
	before := dumpList(p)
	m := p.markFrame()
	if !fd.SetCanvasImage(byID(t, fd, "c"), ImageInfo{Width: 60, Height: 40, Handle: 3}) {
		t.Fatal("not set")
	}
	if got := p.changeSince(m); got == ChangeNone {
		t.Error("the embedder saw no change")
	}
	_, data := imageItems(t, p)
	if len(data) != 1 || dumpList(p) == before {
		t.Fatalf("the frame's canvas is not painted: %v", data)
	}
	if h, ok := p.HostImage(data[0].Image); !ok || h != 3 {
		t.Errorf("HostImage %v %v", h, ok)
	}
}
