package onerender

import "testing"

const svg100x50 = `data:image/svg+xml,%3Csvg%20xmlns%3D%27http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%27%20width%3D%27100%27%20height%3D%2750%27%3E%3C%2Fsvg%3E`

// A srcset density scales the natural size of an img: 100x50 image pixels at
// 0.5x are 200x100 CSS px (HTML Standard section 4.8.4.3.1).
func TestSrcsetDensitySizesImage(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><img id=a srcset="`+svg100x50+` 0.5x"><img id=b srcset="`+svg100x50+` 2x" src="`+svg100x50+`"></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 200, 100)
	// At a device ratio of 1 the lowest density that is at least 1 wins: the
	// 2x candidate over nothing else but src at 1x, which is lower.
	r := rectOf(t, p, "b")
	if r.W != 100 || r.H != 50 {
		t.Fatalf("b = %vx%v, want src at 1x (100x50)", r.W, r.H)
	}
}

func TestImageSetOptions(t *testing.T) {
	cur := Color{}
	for _, c := range []struct {
		in   string
		dpr  float64
		url  string
		dens float64
	}{
		{`image-set(url(a.png) 1x, url(b.png) 2x)`, 1, "a.png", 0},
		{`image-set(url(a.png) 1x, url(b.png) 2x)`, 2, "b.png", 2},
		{`image-set(url(a.png) 1x, url(b.png) 2x)`, 1.5, "b.png", 2},
		{`image-set(url(a.png) 1x, url(b.png) 2x)`, 3, "b.png", 2},
		{`image-set("a.png" 96dpi, "b.png" 192dpi)`, 2, "b.png", 2},
		{`image-set(url(a.xyz) type("image/x-nothing"), url(b.png) type("image/png"))`, 1, "b.png", 0},
		{`image-set(url(a.png) 0.5x)`, 1, "a.png", 0.5},
		{`image-set(url(a.png) -1x, url(b.png) 2x)`, 1, "", 0},
		{`image-set(url(a.png) 0x)`, 1, "", 0},
	} {
		got := parseImageValueDPR(c.in, cur, c.dpr)
		if got.URL != c.url || got.Density != c.dens {
			t.Errorf("%s at %v: got %q %v, want %q %v", c.in, c.dpr, got.URL, got.Density, c.url, c.dens)
		}
	}
}

func TestParseSrcset(t *testing.T) {
	got := parseSrcset("a.png, b.png 2x,c.png 1.5x , d.png 100w")
	want := []srcsetCand{{"a.png", 1, 0}, {"b.png", 2, 0}, {"c.png", 1.5, 0}, {"d.png", 0, 100}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

// An element whose content is an image is a replaced element of that image's
// size, scaled by an image-set() resolution (CSS Generated Content 3
// section 2, CSS Images 4 section 2.4). Other content leaves it alone.
func TestContentImageReplacesElement(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="content:image-set(url(`+svg100x50+`) 0.5x)"></div><div id=b style="content:url(`+svg100x50+`)"></div><div id=c style="content:'x'"></div></body>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 200, 100)
	wantRect(t, p, "b", 0, 100, 100, 50)
	if r := rectOf(t, p, "c"); r.H > 30 || r.W != 800 {
		t.Fatalf("c = %v, want an ordinary block", r)
	}
}
