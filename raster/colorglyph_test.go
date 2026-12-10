package raster_test

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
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

// emojiFonts holds Liberation Sans and one of the Noto Color Emoji subsets
// under the family name "Emoji".
func emojiFonts(tb testing.TB, subset string) *onerender.Fonts {
	tb.Helper()
	f := &onerender.Fonts{}
	for _, n := range []string{"LiberationSans-Regular"} {
		d, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", n+".ttf"))
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := f.Add(d); err != nil {
			tb.Fatal(err)
		}
	}
	d, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", "NotoColorEmoji-"+subset+"-subset.ttf"))
	if err != nil {
		tb.Fatal(err)
	}
	if err := f.AddFace(d, onerender.FaceOptions{Family: "Emoji"}); err != nil {
		tb.Fatal(err)
	}
	return f
}

// renderEmoji lays out and rasterizes html with the emoji font.
func renderEmoji(tb testing.TB, subset, html string, w, h int, dpr float64) (*image.NRGBA, *onerender.Page) {
	tb.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		tb.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: float64(w), Height: float64(h), Fonts: emojiFonts(tb, subset)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	img, err := raster.Render(l, int(float64(w)*dpr), int(float64(h)*dpr), raster.Options{Images: p, DevicePixelRatio: dpr})
	if err != nil {
		tb.Fatal(err)
	}
	return img, p
}

// colourful counts pixels that are neither grey nor transparent.
func colourful(img *image.NRGBA) int {
	n := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		r, g, b := int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
		if max(r, g, b)-min(r, g, b) > 40 {
			n++
		}
	}
	return n
}

// The face of U+1F600 is yellow in both builds of the font: COLR version 1
// paint graphs and CBDT bitmaps are drawn, at any device scale, and the text
// colour's transparency and the element's opacity fade the whole glyph.
func TestNotoColorGlyphs(t *testing.T) {
	const page = `<meta charset=utf-8><body style="margin:0;font:64px/80px Emoji%s">😀`
	yellow := func(img *image.NRGBA) int { return countNear(img, 255, 200, 20, 60) }
	for _, subset := range []string{"COLRv1", "CBDT"} {
		t.Run(subset, func(t *testing.T) {
			img, _ := renderEmoji(t, subset, fmt.Sprintf(page, ""), 100, 80, 1)
			full := yellow(img)
			if full < 1500 {
				t.Fatalf("%d yellow pixels, want a face about 55px across", full)
			}
			if colourful(img) < full {
				t.Error("the face is not coloured")
			}
			img2, _ := renderEmoji(t, subset, fmt.Sprintf(page, ""), 100, 80, 2)
			if got := yellow(img2); got < full*3 || got > full*5 {
				t.Errorf("at 2x the face has %d yellow pixels, want about 4 x %d", got, full)
			}
			faded, _ := renderEmoji(t, subset, fmt.Sprintf(page, ";color:rgba(0,0,0,.4)"), 100, 80, 1)
			if got := yellow(faded); got > full/10 {
				t.Errorf("a translucent text colour left %d fully yellow pixels (was %d)", got, full)
			}
			if colourful(faded) < full/2 {
				t.Error("a translucent text colour hid the glyph")
			}
			again, _ := renderEmoji(t, subset, fmt.Sprintf(page, ""), 100, 80, 1)
			if !bytes.Equal(again.Pix, img.Pix) {
				t.Error("the second render of the same page differs from the first")
			}
		})
	}
}

// withTable returns the sfnt with one more table.
func withTable(tb testing.TB, font []byte, tag string, table []byte) []byte {
	tb.Helper()
	n := int(binary.BigEndian.Uint16(font[4:]))
	type ent struct {
		tag  string
		data []byte
	}
	var ents []ent
	for i := 0; i < n; i++ {
		e := font[12+16*i:]
		off, ln := int(binary.BigEndian.Uint32(e[8:])), int(binary.BigEndian.Uint32(e[12:]))
		ents = append(ents, ent{string(e[:4]), font[off : off+ln]})
	}
	ents = append(ents, ent{tag, table})
	sort.Slice(ents, func(i, j int) bool { return ents[i].tag < ents[j].tag })
	out := make([]byte, 12+16*len(ents))
	copy(out, font[:4])
	binary.BigEndian.PutUint16(out[4:], uint16(len(ents)))
	for i, e := range ents {
		d := out[12+16*i:]
		copy(d, e.tag)
		binary.BigEndian.PutUint32(d[8:], uint32(len(out)))
		binary.BigEndian.PutUint32(d[12:], uint32(len(e.data)))
		out = append(out, e.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}

// svgTable builds an SVG table with one document for glyph range first..last.
func svgTable(first, last int, doc []byte) []byte {
	t := make([]byte, 10+2+12)
	binary.BigEndian.PutUint32(t[2:], 10)
	binary.BigEndian.PutUint16(t[10:], 1)
	binary.BigEndian.PutUint16(t[12:], uint16(first))
	binary.BigEndian.PutUint16(t[14:], uint16(last))
	binary.BigEndian.PutUint32(t[16:], 14)
	binary.BigEndian.PutUint32(t[20:], uint32(len(doc)))
	return append(t, doc...)
}

func gzipBytes(b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(b)
	zw.Close()
	return buf.Bytes()
}

// A glyph drawn from the SVG table of its font is drawn from the element
// with its own id only, in font units with y down from the pen; the other
// glyphs of the document are left out. Plain and gzip documents draw alike.
func TestSVGGlyphFromFont(t *testing.T) {
	lib, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	face, err := onefont.Parse(lib)
	if err != nil {
		t.Fatal(err)
	}
	gA, gB := int(face.GlyphIndex('A')), int(face.GlyphIndex('B'))
	upem := float64(face.UnitsPerEm())
	doc := fmt.Sprintf(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"><defs><style>.k{fill:#00f}</style></defs>`+
		`<g id="glyph%d"><rect x="0" y="-%d" width="%d" height="%d" fill="#f00"/></g>`+
		`<g id="glyph%d"><rect x="0" y="-%d" width="%d" height="%d" class="k"/></g></svg>`,
		gA, int(upem), int(upem/2), int(upem), gB, int(upem), int(upem), int(upem))
	var results [][]byte
	for _, d := range [][]byte{[]byte(doc), gzipBytes([]byte(doc))} {
		font := withTable(t, lib, "SVG ", svgTable(min(gA, gB), max(gA, gB), d))
		f := &onerender.Fonts{}
		if err := f.AddFace(font, onerender.FaceOptions{Family: "Svg"}); err != nil {
			t.Fatal(err)
		}
		doc, err := onehtml.ParseBytes([]byte(`<body style="margin:0;font:100px/150px Svg">AB`))
		if err != nil {
			t.Fatal(err)
		}
		p := onerender.NewPage(onerender.Options{Width: 300, Height: 150, Fonts: f})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		l := onerender.NewDisplayList()
		if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		img, err := raster.Render(l, 300, 150, raster.Options{Images: p})
		if err != nil {
			t.Fatal(err)
		}
		red, blue := 0, 0
		for i := 0; i+3 < len(img.Pix); i += 4 {
			switch {
			case img.Pix[i] > 200 && img.Pix[i+1] < 60 && img.Pix[i+2] < 60:
				red++
			case img.Pix[i+2] > 200 && img.Pix[i] < 60 && img.Pix[i+1] < 60:
				blue++
			}
		}
		// A is half an em wide and one em high: about 50 by 100 px.
		if red < 4000 || red > 5400 {
			t.Errorf("%d red pixels, want about 5000 (a half-em by one-em square at 100px)", red)
		}
		if blue < 8000 {
			t.Errorf("%d blue pixels for the second glyph, want a full em square", blue)
		}
		results = append(results, img.Pix)
	}
	if len(results) == 2 && !bytes.Equal(results[0], results[1]) {
		t.Error("the gzip document drew differently from the plain one")
	}
}

// A text shadow of a colour glyph is its silhouette in the shadow colour,
// blurred or not, never the glyph's own colours.
func TestColorGlyphShadowIsSilhouette(t *testing.T) {
	const page = `<meta charset=utf-8><body style="margin:0;font:48px/60px Emoji;text-shadow:%s">😀`
	for _, sub := range []string{"COLRv1", "CBDT"} {
		img, _ := renderEmoji(t, sub, fmt.Sprintf(page, "30px 0 0 #00f"), 160, 60, 1)
		if n := countNear(img, 0, 0, 255, 10); n < 1000 {
			t.Errorf("%s: %d shadow-coloured pixels, want a face-sized silhouette", sub, n)
		}
		blur, _ := renderEmoji(t, sub, fmt.Sprintf(page, "0 0 6px #00f"), 160, 60, 1)
		if colourful(blur) < 1000 {
			t.Errorf("%s: blurred shadow missing", sub)
		}
	}
}
