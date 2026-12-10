package raster_test

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
	"recursiveai.org/go/onerender/render"
)

func uiPage(rows int) string {
	var sb strings.Builder
	sb.WriteString(`<style>
body{margin:0;font:14px/20px 'Liberation Sans'}
.bar{height:40px;padding:8px 12px;background:#223}
.bar b{display:inline-block;width:120px;margin-right:8px}
.list{padding:8px}
.row{display:block;padding:4px 8px;margin-bottom:2px;border:1px solid #ccc;height:28px}
.row span{display:inline-block;width:200px}
.row .v{width:100px}
.row i{display:inline-block;width:60px;height:20px;vertical-align:top;background:#468;border-radius:4px}
</style><div class=bar><b>One</b><b>Two</b><b>Three</b></div><div class=list>`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&sb, `<div class=row><span>Item number %d</span><span class=v>%d units</span><i></i><span>note</span></div>`, i, i*7%1000)
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

// BenchmarkRenderUIPage rasterizes the 1,000-node page at 1280 by 800.
func BenchmarkRenderUIPage(b *testing.B) {
	o := render.Options{Width: 1280, Height: 800}
	// Lay out and paint once, outside the timed loop.
	img, err := render.HTML(uiPage(125), "", o)
	if err != nil || img.Rect.Dx() != 1280 {
		b.Fatalf("render: %v", err)
	}
	nonWhite := 0
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 255 || img.Pix[i+1] != 255 || img.Pix[i+2] != 255 {
			nonWhite++
		}
	}
	if nonWhite < 10000 {
		b.Fatalf("the page drew only %d non-white pixels", nonWhite)
	}
	p := pageFor(b, uiPage(125))
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := raster.Render(l, 1280, 800, raster.Options{Images: p}); err != nil {
			b.Fatal(err)
		}
	}
}

func uiList(b *testing.B) (*onerender.DisplayList, *onerender.Page) {
	b.Helper()
	p := pageFor(b, uiPage(125))
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		b.Fatal(err)
	}
	return l, p
}

// BenchmarkDraw draws the page into a reused surface.
func BenchmarkDraw(b *testing.B) {
	l, p := uiList(b)
	dst := image.NewNRGBA(image.Rect(0, 0, 1280, 800))
	if err := raster.Draw(dst, l, raster.Options{Images: p}); err != nil {
		b.Fatal(err)
	}
	drawn := 0
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] != 0 {
			drawn++
		}
	}
	if drawn < 10000 {
		b.Fatalf("the list drew only %d pixels", drawn)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := raster.Draw(dst, l, raster.Options{Images: p}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDrawRegion redraws one 200 by 100 damage rectangle.
func BenchmarkDrawRegion(b *testing.B) {
	l, p := uiList(b)
	dst := image.NewNRGBA(image.Rect(0, 0, 1280, 800))
	if err := raster.Draw(dst, l, raster.Options{Images: p}); err != nil {
		b.Fatal(err)
	}
	reg := image.Rect(100, 100, 300, 200)
	b.ReportAllocs()
	for b.Loop() {
		if err := raster.DrawRegion(dst, reg, l, raster.Options{Images: p}); err != nil {
			b.Fatal(err)
		}
	}
}

// emojiGrid is a page of 1,000 emoji glyphs in the given colour font subset.
func emojiGrid(b *testing.B, subset string) (*onerender.DisplayList, *onerender.Page) {
	b.Helper()
	var sb strings.Builder
	sb.WriteString(`<meta charset=utf-8><body style="margin:0;font:24px/28px 'Emoji';width:1280px">`)
	for i := 0; i < 1000; i++ {
		sb.WriteString([]string{"😀", "👍", "❤️", "🇺🇸"}[i%4])
	}
	p := onerender.NewPage(onerender.Options{Width: 1280, Height: 800, Fonts: emojiFonts(b, subset)})
	doc, err := onehtml.ParseBytes([]byte(sb.String()))
	if err != nil {
		b.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		b.Fatal(err)
	}
	return l, p
}

func benchEmojiFrame(b *testing.B, subset string) {
	l, p := emojiGrid(b, subset)
	dst := image.NewNRGBA(image.Rect(0, 0, 1280, 800))
	if err := raster.Draw(dst, l, raster.Options{Images: p}); err != nil {
		b.Fatal(err)
	}
	if n := colourful(dst); n < 20000 {
		b.Fatalf("the frame holds only %d colour pixels", n)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := raster.Draw(dst, l, raster.Options{Images: p}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDrawEmojiCOLR draws 1,000 COLR version 1 glyphs, the glyph cache warm.
func BenchmarkDrawEmojiCOLR(b *testing.B) { benchEmojiFrame(b, "COLRv1") }

// BenchmarkDrawEmojiBitmap draws 1,000 CBDT bitmap glyphs, the glyph cache warm.
func BenchmarkDrawEmojiBitmap(b *testing.B) { benchEmojiFrame(b, "CBDT") }
