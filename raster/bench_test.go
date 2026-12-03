package raster_test

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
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
	o := &raster.HTMLOptions{Width: 1280, Height: 800}
	// Lay out and paint once, outside the timed loop.
	img, err := raster.RenderHTML(uiPage(125), "", o)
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
		if _, err := raster.Render(l, 1280, 800, &raster.Options{Images: p}); err != nil {
			b.Fatal(err)
		}
	}
}
