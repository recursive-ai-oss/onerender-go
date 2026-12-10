package raster_test

import (
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// A paint graph written by hand, as the bytes of a COLR version 1 table.
// Children follow their parent and are named by their distance from it.
type blob struct {
	b    []byte
	kids []kid
}

type kid struct {
	pos, size int
	to        *blob
}

func node(fmtID int) *blob { return &blob{b: []byte{byte(fmtID)}} }

func (n *blob) u8(v int) *blob  { n.b = append(n.b, byte(v)); return n }
func (n *blob) u16(v int) *blob { n.b = binary.BigEndian.AppendUint16(n.b, uint16(v)); return n }
func (n *blob) f2(v float64) *blob {
	return n.u16(int(int16(v * 16384)))
}
func (n *blob) i32f(v float64) *blob {
	n.b = binary.BigEndian.AppendUint32(n.b, uint32(int32(v*65536)))
	return n
}
func (n *blob) ref(to *blob, size int) *blob {
	n.kids = append(n.kids, kid{len(n.b), size, to})
	n.b = append(n.b, make([]byte, size)...)
	return n
}

// layout appends n and its descendants to out and returns n's offset.
func layout(out *[]byte, n *blob) int {
	at := len(*out)
	*out = append(*out, n.b...)
	for _, k := range n.kids {
		off := layout(out, k.to) - at
		if k.size == 3 {
			(*out)[at+k.pos], (*out)[at+k.pos+1], (*out)[at+k.pos+2] = byte(off>>16), byte(off>>8), byte(off)
		} else {
			binary.BigEndian.PutUint32((*out)[at+k.pos:], uint32(off))
		}
	}
	return at
}

func solid(pal int) *blob { return node(2).u16(pal).f2(1) }

func colorLine(ext int, stops ...[2]float64) *blob {
	n := &blob{b: []byte{byte(ext)}}
	n.u16(len(stops))
	for _, s := range stops {
		n.f2(s[0]).u16(int(s[1])).f2(1)
	}
	return n
}

func paintGlyph(gid int, child *blob) *blob { return node(10).ref(child, 3).u16(gid) }

func paintTransform(child *blob, a, b, c, d, e, f float64) *blob {
	m := &blob{}
	m.i32f(a).i32f(b).i32f(c).i32f(d).i32f(e).i32f(f)
	return node(12).ref(child, 3).ref(m, 3)
}

func paintComposite(src *blob, mode int, backdrop *blob) *blob {
	return node(32).ref(src, 3).u8(mode).ref(backdrop, 3)
}

// colrFont returns Liberation Sans with a COLR version 1 table in which each
// glyph in roots draws its paint graph, and a palette of red, blue and green.
func colrFont(tb testing.TB, lib []byte, roots map[int]*blob) []byte {
	tb.Helper()
	gids := make([]int, 0, len(roots))
	for g := range roots {
		gids = append(gids, g)
	}
	sort.Ints(gids)
	list := binary.BigEndian.AppendUint32(nil, uint32(len(gids)))
	recs := make([]byte, 6*len(gids))
	list = append(list, recs...)
	for i, g := range gids {
		off := layout(&list, roots[g])
		binary.BigEndian.PutUint16(list[4+6*i:], uint16(g))
		binary.BigEndian.PutUint32(list[4+6*i+2:], uint32(off))
	}
	colr := make([]byte, 34)
	binary.BigEndian.PutUint16(colr[0:], 1)
	binary.BigEndian.PutUint32(colr[14:], 34)
	colr = append(colr, list...)
	cpal := make([]byte, 14)
	binary.BigEndian.PutUint16(cpal[2:], 3)
	binary.BigEndian.PutUint16(cpal[4:], 1)
	binary.BigEndian.PutUint16(cpal[6:], 3)
	binary.BigEndian.PutUint32(cpal[8:], 14)
	// BGRA records: red, blue, green.
	cpal = append(cpal, 0, 0, 255, 255, 255, 0, 0, 255, 0, 255, 0, 255)
	return withTable(tb, withTable(tb, lib, "COLR", colr), "CPAL", cpal)
}

// graphImage draws "A" at 100px in a font whose A has the given paint graph.
func graphImage(t *testing.T, roots func(gA, gI, gB int) map[int]*blob, fg string) *image.NRGBA {
	t.Helper()
	lib, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	face, err := onefont.Parse(lib)
	if err != nil {
		t.Fatal(err)
	}
	font := colrFont(t, lib, roots(int(face.GlyphIndex('A')), int(face.GlyphIndex('I')), int(face.GlyphIndex('B'))))
	f := &onerender.Fonts{}
	if err := f.AddFace(font, onerender.FaceOptions{Family: "Colr"}); err != nil {
		t.Fatal(err)
	}
	doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0;font:100px/150px Colr;color:` + fg + `">A`))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 150, Fonts: f})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	img, err := raster.Render(l, 200, 150, raster.Options{Images: p})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func near(a, b uint8, tol int) bool { return int(a)-int(b) <= tol && int(b)-int(a) <= tol }

// countNear counts opaque pixels within tol of a colour on every channel.
func countNear(img *image.NRGBA, r, g, b uint8, tol int) int {
	n := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if near(img.Pix[i], r, tol) && near(img.Pix[i+1], g, tol) && near(img.Pix[i+2], b, tol) {
			n++
		}
	}
	return n
}

// extent returns the box of the pixels near a colour; x0 is -1 for none.
func extent(img *image.NRGBA, r, g, b uint8) (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = -1, -1, -1, -1
	for y := 0; y < img.Rect.Dy(); y++ {
		for x := 0; x < img.Rect.Dx(); x++ {
			p := img.Pix[y*img.Stride+4*x:]
			if near(p[0], r, 40) && near(p[1], g, 40) && near(p[2], b, 40) {
				if x0 < 0 || x < x0 {
					x0 = x
				}
				if y0 < 0 || y < y0 {
					y0 = y
				}
				x1, y1 = max(x1, x), max(y1, y)
			}
		}
	}
	return
}

// rowMean is the mean colour of the pixels in row y that are not white.
func rowMean(img *image.NRGBA, y int) (r, g, b float64, n int) {
	for x := 0; x < img.Rect.Dx(); x++ {
		p := img.Pix[y*img.Stride+4*x:]
		if p[0] == 255 && p[1] == 255 && p[2] == 255 {
			continue
		}
		r, g, b, n = r+float64(p[0]), g+float64(p[1]), b+float64(p[2]), n+1
	}
	if n > 0 {
		r, g, b = r/float64(n), g/float64(n), b/float64(n)
	}
	return
}

func TestColrPaintGraphs(t *testing.T) {
	const upem = 2048
	one := func(root func(gI int) *blob) func(gA, gI, gB int) map[int]*blob {
		return func(gA, gI, gB int) map[int]*blob { return map[int]*blob{gA: root(gI)} }
	}
	t.Run("solid", func(t *testing.T) {
		img := graphImage(t, one(func(gI int) *blob { return paintGlyph(gI, solid(0)) }), "#000")
		if n := countNear(img, 255, 0, 0, 30); n < 500 {
			t.Errorf("%d red pixels, want the bar of an I", n)
		}
	})
	t.Run("foreground colour", func(t *testing.T) {
		img := graphImage(t, one(func(gI int) *blob { return paintGlyph(gI, solid(0xFFFF)) }), "#00f")
		if n := countNear(img, 0, 0, 255, 30); n < 500 {
			t.Errorf("%d blue pixels: palette entry 0xFFFF is the text colour", n)
		}
	})
	t.Run("transform", func(t *testing.T) {
		plain := graphImage(t, one(func(gI int) *blob { return paintGlyph(gI, solid(0)) }), "#000")
		moved := graphImage(t, one(func(gI int) *blob { return paintTransform(paintGlyph(gI, solid(0)), 1, 0, 0, 1, upem/2, 0) }), "#000")
		a, _, _, _ := extent(plain, 255, 0, 0)
		b, _, _, _ := extent(moved, 255, 0, 0)
		if d := b - a; d < 48 || d > 52 {
			t.Errorf("a half-em translation moved the bar by %d px at 100px, want 50", d)
		}
	})
	t.Run("src-in keeps the source where both draw", func(t *testing.T) {
		img := graphImage(t, one(func(gI int) *blob {
			return paintComposite(paintGlyph(gI, solid(0)), 5, paintGlyph(gI, solid(1)))
		}), "#000")
		if r, b := countNear(img, 255, 0, 0, 30), countNear(img, 0, 0, 255, 30); r < 500 || b != 0 {
			t.Errorf("red %d blue %d", r, b)
		}
	})
	t.Run("dest-out erases the backdrop", func(t *testing.T) {
		img := graphImage(t, one(func(gI int) *blob {
			return paintComposite(paintGlyph(gI, solid(0)), 8, paintGlyph(gI, solid(1)))
		}), "#000")
		if n := countNear(img, 255, 0, 0, 80) + countNear(img, 0, 0, 255, 80); n > 20 {
			t.Errorf("%d coloured pixels remain", n)
		}
	})
	t.Run("linear gradient runs along the normal of p0p2", func(t *testing.T) {
		// From the baseline (red) up to 0.7 em (blue).
		img := graphImage(t, one(func(gI int) *blob {
			g := node(4).ref(colorLine(0, [2]float64{0, 0}, [2]float64{1, 1}), 3)
			for _, v := range []int{0, 0, 0, upem * 7 / 10, upem, 0} {
				g.u16(v)
			}
			return paintGlyph(gI, g)
		}), "#000")
		lowR, _, lowB, n1 := rowMean(img, 105)
		highR, _, highB, n2 := rowMean(img, 46)
		if n1 == 0 || n2 == 0 || !(lowR > highR+100 && highB > lowB+100) {
			t.Errorf("low row red %.0f blue %.0f, high row red %.0f blue %.0f: want red below and blue above", lowR, lowB, highR, highB)
		}
	})
	t.Run("sweep gradient turns counter-clockwise from +x", func(t *testing.T) {
		img := graphImage(t, one(func(gI int) *blob {
			g := node(8).ref(colorLine(0, [2]float64{0, 0}, [2]float64{1, 1}), 3)
			g.u16(upem * 135 / 1000).u16(upem * 35 / 100).f2(0).f2(1.99)
			return paintGlyph(gI, g)
		}), "#000")
		// Above the centre the angle is 90 degrees: a quarter of the way to
		// blue; below it 270 degrees: three quarters.
		_, _, upB, n1 := rowMean(img, 46)
		_, _, dnB, n2 := rowMean(img, 105)
		if n1 == 0 || n2 == 0 || !(dnB > upB+80) {
			t.Errorf("blue above %.0f below %.0f, want more below", upB, dnB)
		}
	})
	t.Run("a base glyph can paint another", func(t *testing.T) {
		img := graphImage(t, func(gA, gI, gB int) map[int]*blob {
			return map[int]*blob{gA: node(11).u16(gB), gB: paintGlyph(gI, solid(2))}
		}, "#000")
		if n := countNear(img, 0, 255, 0, 30); n < 500 {
			t.Errorf("%d green pixels from the glyph the first one points to", n)
		}
	})
	t.Run("a cycle ends", func(t *testing.T) {
		img := graphImage(t, func(gA, gI, gB int) map[int]*blob {
			return map[int]*blob{gA: node(11).u16(gB), gB: node(11).u16(gA)}
		}, "#000")
		if n := countNear(img, 0, 0, 0, 255); n < 0 {
			t.Fatal(n)
		}
	})
}
