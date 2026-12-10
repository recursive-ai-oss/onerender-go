package onerender

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"recursiveai.org/go/oneimage"
)

// animGIF encodes solid 4x4 frames with the given delays and play count.
func animGIF(t testing.TB, loops int, delays ...time.Duration) []byte {
	t.Helper()
	cols := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 0, 255}}
	var fr []oneimage.Frame
	for i, d := range delays {
		m := image.NewNRGBA(image.Rect(0, 0, 4, 4))
		for j := 0; j < 16; j++ {
			m.SetNRGBA(j%4, j/4, cols[i%len(cols)])
		}
		fr = append(fr, oneimage.Frame{Image: m, Delay: d})
	}
	img, err := oneimage.NewAnimation(loops, fr...)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := oneimage.EncodeGIF(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gifPage(t testing.TB, data []byte, style string) *Page {
	t.Helper()
	p := NewPage(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), Resources: func(u string) ([]byte, bool) {
		if u == "a.gif" {
			return data, true
		}
		return nil, false
	}})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><div style="height:300px"></div><img id=i src="a.gif" style="`+style+`">`)); err != nil {
		t.Fatal(err)
	}
	return p
}

// shownFrame paints and returns the red channel pattern of the image shown:
// 0 red, 1 green, 2 blue, 3 yellow, -1 none.
func shownFrame(t testing.TB, p *Page, l *DisplayList) int {
	t.Helper()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind != ItemImage {
			continue
		}
		_, _, px, ok := p.ImagePixels(l.ImageOf(i).Image)
		if !ok {
			t.Fatal("no pixels")
		}
		switch [3]byte{px[0], px[1], px[2]} {
		case [3]byte{255, 0, 0}:
			return 0
		case [3]byte{0, 255, 0}:
			return 1
		case [3]byte{0, 0, 255}:
			return 2
		case [3]byte{255, 255, 0}:
			return 3
		}
	}
	return -1
}

func TestAnimatedImagePlaysWithHostTime(t *testing.T) {
	// 10 ms shows for 100 ms; 50 ms as written; two plays in all.
	p := gifPage(t, animGIF(t, 2, 10*time.Millisecond, 50*time.Millisecond, 200*time.Millisecond), "")
	p.SetScroll(0, 300)
	l := NewDisplayList()
	if got := shownFrame(t, p, l); got != 0 {
		t.Fatalf("first paint shows frame %d", got)
	}
	steps := []struct {
		at   float64
		want int
	}{{99, 0}, {100, 1}, {149, 1}, {150, 2}, {349, 2}, {350, 0}, {450, 1}, {500, 2}, {700, 2}, {5000, 2}}
	layouts := p.layouts
	for _, s := range steps {
		p.SetTime(s.at)
		if got := shownFrame(t, p, l); got != s.want {
			t.Fatalf("at %v ms frame %d, want %d", s.at, got, s.want)
		}
	}
	if p.layouts != layouts {
		t.Fatal("a frame change laid the page out again")
	}
	if p.ImagesAnimating() {
		t.Fatal("a finished animation is still animating")
	}
}

func TestAnimatedImageWaitsOffScreen(t *testing.T) {
	p := gifPage(t, animGIF(t, 0, 100*time.Millisecond, 100*time.Millisecond), "")
	l := NewDisplayList()
	// The image is below the 100 px viewport: time passes without effect.
	shownFrame(t, p, l)
	if p.ImagesAnimating() {
		t.Fatal("an image outside the viewport is animating")
	}
	p.SetTime(150)
	p.SetScroll(0, 300)
	shownFrame(t, p, l)
	if !p.ImagesAnimating() {
		t.Fatal("not animating on screen")
	}
	// It resumes from frame 0 without catching up.
	p.SetTime(240)
	if got := shownFrame(t, p, l); got != 0 {
		t.Fatalf("frame %d, want 0", got)
	}
	if next := p.NextImageFrameTime(); math.Abs(next-250) > 1e-9 {
		t.Fatalf("next frame at %v, want 250", next)
	}
	p.SetTime(250)
	if got := shownFrame(t, p, l); got != 1 {
		t.Fatalf("frame %d, want 1", got)
	}
	p.SetAnimationsPaused(true)
	p.SetTime(900)
	if got := shownFrame(t, p, l); got != 1 || p.ImagesAnimating() {
		t.Fatalf("paused page moved to frame %d", got)
	}
	p.SetAnimationsPaused(false)
	p.SetTime(950)
	if got := shownFrame(t, p, l); got != 1 {
		t.Fatalf("resumed page caught up to frame %d", got)
	}
	p.SetTime(1000)
	if got := shownFrame(t, p, l); got != 0 {
		t.Fatalf("resumed page at frame %d, want 0", got)
	}
}

func TestAdvanceReportsFrameChangesOnly(t *testing.T) {
	p := gifPage(t, animGIF(t, 0, 100*time.Millisecond, 100*time.Millisecond), "")
	p.SetScroll(0, 300)
	l := NewDisplayList()
	shownFrame(t, p, l)
	if c := p.Advance(50); c != ChangeNone {
		t.Fatalf("no frame changed, got %v", c)
	}
	if c := p.Advance(60); c != ChangeRepaint {
		t.Fatalf("frame changed, got %v", c)
	}
}

// Playing in steps of any size shows what one jump to the same time shows.
func TestAnimatedImageStepsEqualJump(t *testing.T) {
	data := animGIF(t, 3, 30*time.Millisecond, 120*time.Millisecond, 500*time.Millisecond, 100*time.Millisecond)
	for _, step := range []float64{33, 101, 250} {
		a := gifPage(t, data, "")
		a.SetScroll(0, 300)
		la := NewDisplayList()
		shownFrame(t, a, la)
		for now := step; now <= 3000; now += step {
			a.SetTime(now)
			got := shownFrame(t, a, la)
			b := gifPage(t, data, "")
			b.SetScroll(0, 300)
			lb := NewDisplayList()
			shownFrame(t, b, lb)
			b.SetTime(now)
			if want := shownFrame(t, b, lb); got != want {
				t.Fatalf("step %v at %v: stepped %d, jumped %d", step, now, got, want)
			}
		}
	}
}

func TestAnimatedImageLimits(t *testing.T) {
	if a := initAnim([]byte("not an image")); a != nil {
		t.Fatal("garbage played")
	}
	if a := initAnim(animGIF(t, 0, time.Second)); a != nil {
		t.Fatal("one frame is a still image")
	}
}
