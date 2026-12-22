package onerender

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"math"
	"testing"
)

// apngFrame is one frame of a test APNG: a rectangle of one colour with its
// delay in ms and its operations (dispose: 0 none, 1 background, 2 previous;
// blend: 0 source, 1 over).
type apngFrame struct {
	x, y, w, h     int
	rgba           [4]byte
	ms             int
	dispose, blend byte
}

// apng writes a 4x4 APNG chunk by chunk. still, when not nil, is a default
// image that is no frame of the animation.
func apng(t testing.TB, plays int, still *[4]byte, frames ...apngFrame) []byte {
	t.Helper()
	out := []byte("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data ...[]byte) {
		body := append([]byte(kind), bytes.Join(data, nil)...)
		out = binary.BigEndian.AppendUint32(out, uint32(len(body)-4))
		out = append(out, body...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(body))
	}
	u32 := func(v ...int) []byte {
		var b []byte
		for _, x := range v {
			b = binary.BigEndian.AppendUint32(b, uint32(x))
		}
		return b
	}
	pixels := func(w, h int, c [4]byte) []byte {
		var b bytes.Buffer
		z := zlib.NewWriter(&b)
		for range h {
			row := []byte{0}
			for range w {
				row = append(row, c[:]...)
			}
			z.Write(row)
		}
		z.Close()
		return b.Bytes()
	}
	chunk("IHDR", u32(4, 4), []byte{8, 6, 0, 0, 0})
	chunk("acTL", u32(len(frames), plays))
	if still != nil {
		chunk("IDAT", pixels(4, 4, *still))
	}
	seq := 0
	for i, f := range frames {
		delay := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(nil, uint16(f.ms)), 1000)
		chunk("fcTL", u32(seq, f.w, f.h, f.x, f.y), delay, []byte{f.dispose, f.blend})
		seq++
		if i == 0 && still == nil {
			chunk("IDAT", pixels(f.w, f.h, f.rgba))
			continue
		}
		chunk("fdAT", u32(seq), pixels(f.w, f.h, f.rgba))
		seq++
	}
	chunk("IEND")
	return out
}

// shownPixels paints and returns the image shown as one letter a pixel: red,
// green, blue, yellow or '.' for transparent.
func shownPixels(t testing.TB, p *Page, l *DisplayList) string {
	t.Helper()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := range l.Len() {
		if l.Item(i).Kind != ItemImage {
			continue
		}
		_, _, px, ok := p.ImagePixels(l.ImageOf(i).Image)
		if !ok {
			t.Fatal("no pixels")
		}
		names := map[[4]byte]byte{{255, 0, 0, 255}: 'r', {0, 255, 0, 255}: 'g', {0, 0, 255, 255}: 'b', {255, 255, 0, 255}: 'y', {}: '.'}
		var s []byte
		for j := 0; j < len(px); j += 4 {
			c := [4]byte(px[j : j+4])
			if c[3] == 0 {
				c = [4]byte{}
			}
			s = append(s, names[c])
		}
		return string(s)
	}
	return ""
}

func TestAnimatedPNGPlays(t *testing.T) {
	red, green, blue, yellow := [4]byte{255, 0, 0, 255}, [4]byte{0, 255, 0, 255}, [4]byte{0, 0, 255, 255}, [4]byte{255, 255, 0, 255}
	clearPx := [4]byte{}
	data := apng(t, 2, &yellow,
		apngFrame{0, 0, 4, 4, red, 3000, 0, 0},
		// Restored to what was there before once it has shown.
		apngFrame{0, 0, 2, 2, green, 50, 2, 0},
		// Cleared to transparent once it has shown.
		apngFrame{2, 2, 2, 2, blue, 10, 1, 0},
		// Transparent pixels over the canvas change nothing.
		apngFrame{0, 0, 2, 2, clearPx, 100, 0, 1},
		// Transparent pixels as the source replace it.
		apngFrame{0, 0, 2, 1, clearPx, 100, 0, 0},
	)
	p := gifPage(t, data, "")
	p.SetScroll(0, 300)
	l := NewDisplayList()
	frames := []string{
		"rrrrrrrrrrrrrrrr",
		"ggrrggrrrrrrrrrr",
		"rrrrrrrrrrbbrrbb",
		"rrrrrrrrrr..rr..",
		"..rrrrrrrr..rr..",
	}
	// Two plays of 3000, 50, 100 (10 ms is too short to be taken as written),
	// 100 and 100 ms.
	steps := []struct {
		at   float64
		want int
	}{{0, 0}, {2999, 0}, {3000, 1}, {3049, 1}, {3050, 2}, {3149, 2}, {3150, 3}, {3250, 4}, {3349, 4}, {3350, 0}, {6350, 1}, {6700, 4}, {99999, 4}}
	layouts := 0
	for i, s := range steps {
		p.SetTime(s.at)
		if got := shownPixels(t, p, l); got != frames[s.want] {
			t.Fatalf("at %v ms %s, want %s", s.at, got, frames[s.want])
		}
		if i == 0 {
			layouts = p.layouts
		}
	}
	if p.layouts != layouts {
		t.Fatal("a frame change laid the page out again")
	}
	if p.ImagesAnimating() || !math.IsInf(p.NextImageFrameTime(), 1) {
		t.Fatal("a finished animation asks for more frames")
	}
}

// An image below the viewport waits, and an ordinary PNG is a still image.
func TestAnimatedPNGWaitsOffScreen(t *testing.T) {
	data := apng(t, 0, nil, apngFrame{0, 0, 4, 4, [4]byte{255, 0, 0, 255}, 100, 0, 0}, apngFrame{0, 0, 4, 4, [4]byte{0, 0, 255, 255}, 100, 0, 0})
	p := gifPage(t, data, "")
	l := NewDisplayList()
	shownPixels(t, p, l)
	if p.ImagesAnimating() {
		t.Fatal("an image outside the viewport is animating")
	}
	p.SetTime(150)
	p.SetScroll(0, 300)
	shownPixels(t, p, l)
	if next := p.NextImageFrameTime(); next != 250 {
		t.Fatalf("next frame at %v, want 250", next)
	}
	if a := initAnim(testPicture(t, 4, 4)); a != nil {
		t.Fatal("a still PNG plays")
	}
}
