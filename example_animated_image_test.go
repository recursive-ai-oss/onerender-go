package onerender_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"time"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
)

// An animated GIF or WebP plays with the page clock: each frame has an image
// handle of its own, so a frame change is a repaint and never a layout.
func ExamplePage_ImagesAnimating() {
	var frames []oneimage.Frame
	for _, c := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}} {
		m := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		for i := 0; i < 16; i++ {
			m.SetNRGBA(i%4, i/4, c)
		}
		frames = append(frames, oneimage.Frame{Image: m, Delay: 200 * time.Millisecond})
	}
	anim, _ := oneimage.NewAnimation(0, frames...) // 0: play for ever
	var gif bytes.Buffer
	_ = oneimage.EncodeGIF(&gif, anim, nil)

	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0"><img src="a.gif">`))
	page := onerender.NewPage(onerender.Options{Width: 50, Height: 50, Resources: func(string) ([]byte, bool) {
		return gif.Bytes(), true
	}})
	_ = page.LoadDocument(doc)

	list := onerender.NewDisplayList()
	shown := func() string {
		_ = page.Paint(list, onerender.PaintOptions{})
		for i := range list.Len() {
			if list.Item(i).Kind == onerender.ItemImage {
				_, _, px, _ := page.ImagePixels(list.ImageOf(i).Image)
				if px[0] == 255 {
					return "red"
				}
				return "green"
			}
		}
		return "none"
	}
	fmt.Println(shown(), page.ImagesAnimating())
	for _, ms := range []float64{150, 100, 200} {
		change := page.Advance(ms) // the clock is now 150, 250, 450
		fmt.Println(shown(), change, page.NextImageFrameTime())
	}
	// Output:
	// red true
	// red none 200
	// green repaint 400
	// red repaint 600
}
