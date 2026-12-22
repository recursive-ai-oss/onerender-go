package onerender

import (
	"image"
	"image/color"
	"testing"
)

func TestImageSourceHandleOnly(t *testing.T) {
	var asked []string
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t), ImageSource: func(a string) (ImageInfo, bool) {
		asked = append(asked, a)
		if a == "host://pic" {
			return ImageInfo{Width: 40, Height: 20, Handle: 77}, true
		}
		return ImageInfo{}, false
	}, BaseURL: ""})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><img id=i src="host://pic"><img id=j src="host://none" width=5 height=5>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	r, _ := p.BoundingClientRect(byID(t, p, "i"))
	if r.W != 40 || r.H != 20 {
		t.Fatalf("image box %v, want the host's 40x20", r)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemImage {
			d := l.ImageOf(i)
			if d.Host != 77 {
				t.Fatalf("image item carries host handle %d, want 77", d.Host)
			}
			if h, ok := p.HostImage(d.Image); !ok || h != 77 {
				t.Fatalf("HostImage = %d, %v", h, ok)
			}
			if _, _, _, ok := p.ImagePixels(d.Image); ok {
				t.Fatal("a handle-only image has no pixels")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no image item")
	}
	// the source is asked once per address while it answers
	n := 0
	for _, a := range asked {
		if a == "host://pic" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("source asked %d times for one address", n)
	}
}

func TestImageSourcePixelsServeTheBackend(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < 4; i++ {
		img.SetNRGBA(i%2, i/2, color.NRGBA{R: 255, A: 255})
	}
	p := NewPage(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), ImageSource: func(a string) (ImageInfo, bool) {
		return ImageInfo{Pixels: img}, true // the size is the pixels' size
	}})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><div id=d style="width:30px;height:30px;background:url(x.png)"></div><img id=i src=y.png>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if r, _ := p.BoundingClientRect(byID(t, p, "i")); r.W != 2 || r.H != 2 {
		t.Fatalf("img box %v", r)
	}
	l := NewDisplayList()
	_ = p.Paint(l, PaintOptions{})
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind != ItemImage {
			continue
		}
		w, h, px, ok := p.ImagePixels(l.ImageOf(i).Image)
		if !ok || w != 2 || h != 2 || px[0] != 255 || px[3] != 255 {
			t.Fatalf("pixels %d x %d %v ok=%v", w, h, px, ok)
		}
	}
}

func TestImageMapBeatsImageSource(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	p := NewPage(Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), Images: map[string]image.Image{"a.png": img},
		ImageSource: func(string) (ImageInfo, bool) { return ImageInfo{Width: 9, Height: 9, Handle: 1}, true }})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><img id=i src=a.png>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if r, _ := p.BoundingClientRect(byID(t, p, "i")); r.W != 3 {
		t.Fatalf("width %v: Options.Images answers first", r.W)
	}
}

// The source is asked before the page decodes a data: URL, for elements and
// for style values alike; a URL it declines the page decodes, and Pending is
// never asked about one.
func TestImageSourceIsAskedForDataURLs(t *testing.T) {
	const taken = "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='8' height='8'/>"
	const left = "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='6' height='4'/>"
	const bg = "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='3' height='3'/>"
	asked := map[string]int{}
	p := NewPage(Options{Width: 200, Height: 100, Fonts: loadTestFonts(t),
		Pending: func(a string) bool { t.Errorf("Pending asked about %q", a); return false },
		ImageSource: func(a string) (ImageInfo, bool) {
			asked[a]++
			if a == left {
				return ImageInfo{}, false
			}
			return ImageInfo{Width: 40, Height: 20, Handle: 7}, true
		}})
	src := `<body style="margin:0"><img id=i src="` + taken + `"><img id=j src="` + left + `">` +
		`<div style="width:10px;height:10px;background-image:url(&quot;` + bg + `&quot;)"></div>`
	if err := p.LoadDocument(parseHTML(t, src)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	for id, want := range map[string]Rect{"i": {W: 40, H: 20}, "j": {W: 6, H: 4}} {
		if r, _ := p.BoundingClientRect(byID(t, p, id)); r.W != want.W || r.H != want.H {
			t.Errorf("#%s is %gx%g, want %gx%g", id, r.W, r.H, want.W, want.H)
		}
	}
	if err := p.Paint(NewDisplayList(), PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{taken, left, bg} {
		if asked[a] == 0 {
			t.Errorf("source not asked about %q; asked %v", a, asked)
		}
	}
}
