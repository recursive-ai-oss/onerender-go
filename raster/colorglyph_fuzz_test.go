package raster_test

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// FuzzColorFontThroughPage damages a colour emoji font (a flipped byte run
// and a truncation), then lays out, paints and draws a page of emoji with it,
// twice: nothing panics or hangs, and both draws are identical.
func FuzzColorFontThroughPage(f *testing.F) {
	f.Add(false, uint32(0), []byte{0}, uint32(0))
	f.Add(true, uint32(0), []byte{0}, uint32(0))
	f.Add(false, uint32(300), []byte{0xff, 0xff, 0xff, 0xff}, uint32(0))
	f.Add(true, uint32(600), []byte{0x7f, 0, 0, 0, 0x80}, uint32(0))
	f.Add(false, uint32(0), []byte{}, uint32(5000))
	f.Add(true, uint32(40), []byte{1, 2, 3}, uint32(20000))
	fonts := map[bool][]byte{}
	for sub, name := range map[bool]string{false: "COLRv1", true: "CBDT"} {
		d, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", "NotoColorEmoji-"+name+"-subset.ttf"))
		if err != nil {
			f.Fatal(err)
		}
		fonts[sub] = d
	}
	sans, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", "LiberationSans-Regular.ttf"))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, bitmap bool, off uint32, patch []byte, cut uint32) {
		font := bytes.Clone(fonts[bitmap])
		if len(patch) > 64 {
			patch = patch[:64]
		}
		o := int(off % uint32(len(font)))
		copy(font[o:], patch)
		if cut != 0 && int(cut) < len(font) {
			font = font[:cut]
		}
		draw := func() *image.NRGBA {
			fs := &onerender.Fonts{}
			if _, err := fs.Add(sans); err != nil {
				t.Fatal(err)
			}
			if err := fs.AddFace(font, onerender.FaceOptions{Family: "Emoji"}); err != nil {
				return nil // a damaged font may be refused
			}
			doc, err := onehtml.ParseBytes([]byte(`<meta charset=utf-8><body style="margin:0;font:24px 'Emoji'">😀👍🏽❤️🇺🇸1️⃣👨‍👩‍👧<p style="opacity:.5;text-shadow:2px 2px red">😀 a</p>`))
			if err != nil {
				t.Fatal(err)
			}
			p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: fs})
			if err := p.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			p.Layout()
			l := onerender.NewDisplayList()
			if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
			if err := raster.Draw(img, l, raster.Options{Images: p}); err != nil {
				return nil
			}
			return img
		}
		a, b := draw(), draw()
		if (a == nil) != (b == nil) || (a != nil && !bytes.Equal(a.Pix, b.Pix)) {
			t.Fatal("two draws of the same damaged font differ")
		}
	})
}
