package raster_test

import (
	"bytes"
	"fmt"
	"image"
	"sync"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Pages that share one set of fonts may be loaded, laid out, edited and drawn
// at the same time, one goroutine each, and give the pixels they give alone.
// The page uses what pages share behind the scenes: shaped faces, the cache of
// drawn colour glyphs, the built-in counter styles, and the scratch pools of
// text and scrolling layout.
//
// Tests that start goroutines are named TestConcurrent..., so that
// go test -race -run '^TestConcurrent' ./... runs all of them.
func TestConcurrentPagesShareFonts(t *testing.T) {
	const src = `<meta charset=utf-8><body style="margin:4px;font:16px/20px 'Liberation Sans','Emoji'">
<ol style="list-style:upper-roman"><li>first line of text that wraps<li>second</ol>
<p style="font:24px/28px 'Emoji'">😀👍😀</p>
<div style="overflow:auto;height:40px;width:120px">a scroller whose text is taller than it is</div>
<input value=typed><textarea>some lines</textarea>`
	for _, subset := range []string{"COLRv1", "CBDT"} {
		draw := func(fonts *onerender.Fonts) ([]byte, error) {
			doc, err := onehtml.ParseBytes([]byte(src))
			if err != nil {
				return nil, err
			}
			p := onerender.NewPage(onerender.Options{Width: 200, Height: 260, Fonts: fonts})
			if err := p.LoadDocument(doc); err != nil {
				return nil, err
			}
			p.Layout()
			p.Resize(180, 260, 1)
			l := onerender.NewDisplayList()
			if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
				return nil, err
			}
			img := image.NewNRGBA(image.Rect(0, 0, 180, 260))
			if err := raster.Draw(img, l, raster.Options{Images: p}); err != nil {
				return nil, err
			}
			return img.Pix, nil
		}
		want, err := draw(emojiFonts(t, subset))
		if err != nil {
			t.Fatal(err)
		}
		// A second set, so that the pages also fill its caches together.
		shared := emojiFonts(t, subset)
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got, err := draw(shared)
				if err == nil && !bytes.Equal(got, want) {
					err = fmt.Errorf("%s: a page drawn beside others differs from one drawn alone", subset)
				}
				if err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
	}
}
