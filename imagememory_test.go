package onerender

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"
)

// imagePage is a page of n host images of 100 by 100 pixels, 40000 bytes each,
// with room for max bytes of them, and the handles of its painted list.
func imagePage(t *testing.T, n, max int) (*Page, []ImageHandle) {
	t.Helper()
	var src strings.Builder
	for i := range n {
		fmt.Fprintf(&src, `<img src="i%d">`, i)
	}
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Limits: Limits{MaxImageBytes: max},
		ImageSource: func(string) (ImageInfo, bool) {
			return ImageInfo{Pixels: image.NewNRGBA(image.Rect(0, 0, 100, 100))}, true
		}})
	if err := p.LoadDocument(parseHTML(t, src.String())); err != nil {
		t.Fatal(err)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var hs []ImageHandle
	for i := range l.Len() {
		if l.Item(i).Kind == ItemImage {
			hs = append(hs, l.ImageOf(i).Image)
		}
	}
	if len(hs) != n {
		t.Fatalf("%d image items, want %d", len(hs), n)
	}
	return p, hs
}

func keptBytes(p *Page) int {
	n := 0
	for e := p.images.kept.Front(); e != nil; e = e.Next() {
		n += len(e.Value.(*imagePixels).px)
	}
	return n
}

func limitNoted(p *Page) bool {
	for _, d := range p.Diagnostics() {
		if d.Kind == DiagLimitExceeded && strings.Contains(d.Message, "image memory") {
			return true
		}
	}
	return false
}

// Past the limit the page drops pixels and decodes them again when they are
// asked for, so every image still draws.
func TestImageMemoryLimit(t *testing.T) {
	p, hs := imagePage(t, 10, 100_000)
	for round := range 3 {
		for _, h := range hs {
			w, hgt, px, ok := p.ImagePixels(h)
			if !ok || w != 100 || hgt != 100 || len(px) != 40000 {
				t.Fatalf("round %d: ImagePixels(%d) = %d, %d, %d bytes, %v", round, h, w, hgt, len(px), ok)
			}
			if k := keptBytes(p); k > 100_000 || k != p.images.used {
				t.Fatalf("%d bytes kept (counted %d), limit 100000", k, p.images.used)
			}
		}
	}
	if !limitNoted(p) {
		t.Error("no diagnostic")
	}
	if n := testing.AllocsPerRun(20, func() { p.ImagePixels(hs[9]) }); n != 0 {
		t.Errorf("a kept image allocates %v times", n)
	}
}

// An image that does not fit the limit by itself is not decoded.
func TestImageLargerThanImageMemory(t *testing.T) {
	p, hs := imagePage(t, 1, 39_999)
	if _, _, _, ok := p.ImagePixels(hs[0]); ok {
		t.Error("decoded an image larger than the limit")
	}
	if !limitNoted(p) || keptBytes(p) != 0 {
		t.Errorf("diagnostic %v, %d bytes kept", limitNoted(p), keptBytes(p))
	}
}

// The frames of an animation take at most half of the limit; past that the
// image is a still one.
func TestImageMemoryLimitAnimation(t *testing.T) {
	gif := animGIF(t, 0, time.Second, time.Second)
	for _, c := range []struct {
		max      int
		animated bool
	}{{1 << 20, true}, {40, false}} {
		p := NewPage(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), Limits: Limits{MaxImageBytes: c.max},
			Resources: func(string) ([]byte, bool) { return gif, true }})
		if err := p.LoadDocument(parseHTML(t, `<img src="a.gif">`)); err != nil {
			t.Fatal(err)
		}
		if err := p.Paint(NewDisplayList(), PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if got := len(p.ia.list) == 1; got != c.animated {
			t.Errorf("limit %d: animated %v, want %v", c.max, got, c.animated)
		}
	}
}

// A host short of memory lowers what decoded images may take.
func ExampleLimits_images() {
	p := NewPage(Options{Limits: Limits{MaxImageBytes: 64 << 20}})
	_ = p
	fmt.Println(DefaultLimits().MaxImageBytes >> 20)
	// Output: 512
}
