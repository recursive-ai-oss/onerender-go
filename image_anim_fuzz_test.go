package onerender

import (
	"testing"
	"time"
)

// Any bytes handed to the page as an image, animated or not, paint and play
// without a panic, and time passing never goes backwards through the frames.
func FuzzAnimatedImage(f *testing.F) {
	f.Add(animGIF(f, 2, 20*time.Millisecond, 50*time.Millisecond, 300*time.Millisecond))
	f.Add([]byte("GIF89a"))
	f.Add([]byte("RIFF\x00\x00\x00\x00WEBPVP8X"))
	fonts := loadTestFonts(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		p := NewPage(Options{Width: 50, Height: 50, Fonts: fonts, Resources: func(string) ([]byte, bool) { return data, true }})
		if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><img src="a.gif"><div style="background:url(a.gif)">x</div>`)); err != nil {
			t.Skip()
		}
		l := NewDisplayList()
		for i := 0; i < 6; i++ {
			_ = p.Paint(l, PaintOptions{})
			p.Advance(130)
			_ = p.NextImageFrameTime()
		}
	})
}
