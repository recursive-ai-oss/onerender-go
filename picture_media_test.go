package onerender

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
)

// A source element applies when its media attribute matches the environment,
// and the picture is chosen again when the environment changes.
func TestPictureSourceMedia(t *testing.T) {
	data := func(w, h int) string {
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(testPicture(t, w, h))
	}
	// Each picture has a width of its own, which names the source chosen.
	html := strings.NewReplacer("NARROW", data(10, 8), "DARK", data(20, 8), "DENSE", data(60, 8), "WIDE", data(30, 8), "TOUCH", data(50, 8), "PLAIN", data(40, 8)).Replace(
		`<body style="margin:0"><picture>` +
			`<source media="(max-width: 500px)" srcset="NARROW">` +
			`<source media="(prefers-color-scheme: dark)" srcset="DARK">` +
			`<source media="(min-resolution: 2dppx)" srcset="DENSE 1x">` +
			`<source media="(pointer: coarse)" srcset="TOUCH">` +
			`<source media="bad (" srcset="PLAIN">` +
			`<source media="print, screen and (min-width: 700px)" srcset="WIDE">` +
			`<img id=a src="PLAIN"></picture><p id=after>after</p>`)
	fonts := loadTestFonts(t)
	fresh := func(w, dpr float64, m MediaFeatures) *Page {
		p := NewPage(Options{Width: w, Height: 400, DevicePixelRatio: dpr, Media: &m, Fonts: fonts})
		if err := p.LoadDocument(parseHTML(t, html)); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		return p
	}
	inc := fresh(600, 1, MediaFeatures{})
	var log []string
	imageLog(t, inc, &log)
	wantLog(t, "first", inc, &log, "load a true 40x8")
	kept := NewDisplayList()
	if err := inc.Paint(kept, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	dark := MediaFeatures{DarkScheme: true}
	coarse := MediaFeatures{Pointer: PointerCoarse}
	for _, s := range []struct {
		name   string
		change func(p *Page)
		w, dpr float64
		media  MediaFeatures
		want   float64
	}{
		{"wide", func(p *Page) { p.SetViewport(800, 400) }, 800, 1, MediaFeatures{}, 30},
		{"narrow", func(p *Page) { p.Resize(400, 400, 1) }, 400, 1, MediaFeatures{}, 10},
		{"middle", func(p *Page) { p.SetViewport(600, 400) }, 600, 1, MediaFeatures{}, 40},
		{"dark", func(p *Page) { p.SetMedia(dark) }, 600, 1, dark, 20},
		{"light", func(p *Page) { p.SetMedia(MediaFeatures{}) }, 600, 1, MediaFeatures{}, 40},
		{"ratio", func(p *Page) { p.Resize(600, 400, 2) }, 600, 2, MediaFeatures{}, 60},
		{"ratio back", func(p *Page) { p.Resize(600, 400, 1) }, 600, 1, MediaFeatures{}, 40},
		{"pointer", func(p *Page) { p.SetMedia(coarse) }, 600, 1, coarse, 50},
	} {
		s.change(inc)
		inc.Layout()
		if w := rectOf(t, inc, "a").W; w != s.want {
			t.Fatalf("%s: img is %v wide, want %v", s.name, w, s.want)
		}
		full := fresh(s.w, s.dpr, s.media)
		if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
			t.Fatalf("%s: geometry differs from a fresh page\n%s", s.name, firstDiff(a, b))
		}
		if err := inc.Paint(kept, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		samePaint(t, inc, kept, s.name)
		wantLog(t, s.name, inc, &log, "load a true "+strconv.Itoa(int(s.want))+"x8")
	}
}

// The media attribute may change too, and a document can be asked about its
// picture before it is ever laid out.
func TestPictureSourceMediaEdit(t *testing.T) {
	h := &imageHost{}
	p, log := h.page(t, `<picture><source id=s media="(min-width: 700px)" srcset=ok1.png><img id=a src=ok2.png></picture>`)
	wantLog(t, "first", p, log, "load a true 40x30")
	src := func() string {
		s, _ := p.ImageState(byID(t, p, "a"))
		return strings.TrimPrefix(s.CurrentSrc, "http://kit.invalid/")
	}
	if got := src(); got != "ok2.png" {
		t.Fatalf("currentSrc %q", got)
	}
	p.Tree().SetAttr(byID(t, p, "s"), "media", "(min-width: 100px)")
	wantLog(t, "media edit", p, log, "load a true 40x30")
	if got := src(); got != "ok1.png" {
		t.Fatalf("currentSrc %q", got)
	}
	// Another size that leaves the answer as it was reports nothing.
	p.SetViewport(500, 400)
	wantLog(t, "same answer", p, log)
}
