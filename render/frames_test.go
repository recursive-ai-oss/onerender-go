package render

import (
	"image"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
)

func px(img *image.NRGBA, x, y int) [3]uint8 {
	c := img.NRGBAAt(x, y)
	return [3]uint8{c.R, c.G, c.B}
}

func renderOpts(t *testing.T, html string, o Options) *image.NRGBA {
	t.Helper()
	img, err := HTML(html, "", o)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

const frameBody = `<body style="margin:0">`

func TestIframeSrcdocShowsItsDocument(t *testing.T) {
	// The nested page has the content box as its viewport: its body fills the
	// frame and nothing leaks outside the clip.
	img := renderOpts(t, frameBody+`<iframe srcdoc="<body style='margin:0;background:red'>" style="position:absolute;left:20px;top:10px;width:50px;height:40px;border:0"></iframe>`, Options{Width: 200, Height: 100})
	red := [3]uint8{255, 0, 0}
	for _, c := range []struct {
		x, y int
		want [3]uint8
	}{{20, 10, red}, {69, 49, red}, {19, 10, [3]uint8{255, 255, 255}}, {70, 30, [3]uint8{255, 255, 255}}, {40, 50, [3]uint8{255, 255, 255}}} {
		if got := px(img, c.x, c.y); got != c.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

func TestIframeMediaQueryUsesFrameSize(t *testing.T) {
	// The nested document's media queries see the frame's content box.
	doc := `<style>body{margin:0;background:red}@media (width:50px){body{background:lime}}</style>`
	img := renderOpts(t, frameBody+`<iframe srcdoc="`+strings.ReplaceAll(doc, `"`, "&quot;")+`" style="display:block;width:50px;height:40px;border:0"></iframe>`, Options{Width: 200, Height: 100})
	if got := px(img, 10, 10); got != [3]uint8{0, 255, 0} {
		t.Errorf("pixel = %v, want lime", got)
	}
}

func TestIframeSrcFromResolverAndSrcdocWins(t *testing.T) {
	asked := ""
	o := Options{Width: 120, Height: 80, BaseURL: "https://example.test/dir/page.html",
		Documents: func(a string) (string, bool) {
			asked = a
			return `<body style="margin:0;background:blue">`, true
		}}
	frame := `<iframe src="inner.html#frag" style="display:block;width:30px;height:30px;border:0"></iframe>`
	img := renderOpts(t, frameBody+frame, o)
	if asked != "https://example.test/dir/inner.html" {
		t.Errorf("resolver asked for %q", asked)
	}
	if got := px(img, 5, 5); got != [3]uint8{0, 0, 255} {
		t.Errorf("pixel = %v, want blue", got)
	}
	asked = ""
	both := `<iframe srcdoc="<body style='margin:0;background:red'>" src="inner.html" style="display:block;width:30px;height:30px;border:0"></iframe>`
	img = renderOpts(t, frameBody+both, o)
	if got := px(img, 5, 5); got != [3]uint8{255, 0, 0} || asked != "" {
		t.Errorf("srcdoc must win over src: pixel %v, asked %q", got, asked)
	}
}

func TestFrameShowsNothingForAboutEmptyAndDataImages(t *testing.T) {
	o := Options{Width: 80, Height: 40, Documents: func(string) (string, bool) { return `<body style="background:red">`, true }}
	for _, src := range []string{"", "about:blank", "about:srcdoc", "data:text/plain,<body style='background:red'>"} {
		html := frameBody + `<iframe src="` + src + `" style="display:block;width:30px;height:30px;border:0"></iframe>`
		if got := px(renderOpts(t, html, o), 5, 5); got != [3]uint8{255, 255, 255} {
			t.Errorf("src %q: pixel = %v, want white", src, got)
		}
	}
	// data: text/html shows a document, with no resolver at all.
	html := frameBody + `<iframe src="data:text/html,%3Cbody%20style%3D%22margin%3A0%3Bbackground%3Ared%22%3E" style="display:block;width:30px;height:30px;border:0"></iframe>`
	if got := px(renderOpts(t, html, Options{Width: 80, Height: 40}), 5, 5); got != [3]uint8{255, 0, 0} {
		t.Errorf("data:text/html pixel = %v, want red", got)
	}
}

func TestObjectAndEmbedShowDocuments(t *testing.T) {
	o := Options{Width: 120, Height: 80, BaseURL: "https://example.test/a.html",
		Documents: func(string) (string, bool) { return `<body style="margin:0;background:red">`, true }}
	for _, el := range []string{
		`<object data="x.html" style="display:block;width:30px;height:30px"></object>`,
		`<embed src="x.html" style="display:block;width:30px;height:30px">`,
	} {
		if got := px(renderOpts(t, frameBody+el, o), 5, 5); got != [3]uint8{255, 0, 0} {
			t.Errorf("%s: pixel = %v, want red", el, got)
		}
	}
}

func TestFrameBorderAndDefaultSize(t *testing.T) {
	// The inset border of the user agent sheet goes with frameborder=0; the
	// frame is 300 by 150 without a size of its own.
	o := Options{Width: 400, Height: 200}
	plain := renderOpts(t, frameBody+`<iframe srcdoc="<body style='margin:0;background:red'>" style="display:block"></iframe>`, o)
	if got := px(plain, 1, 1); got == [3]uint8{255, 0, 0} {
		t.Errorf("the default frame has a border: pixel (1,1) = %v", got)
	}
	if got := px(plain, 150, 75); got != [3]uint8{255, 0, 0} {
		t.Errorf("centre = %v, want red", got)
	}
	bare := renderOpts(t, frameBody+`<iframe frameborder="0" srcdoc="<body style='margin:0;background:red'>" style="display:block"></iframe>`, o)
	if got := px(bare, 0, 0); got != [3]uint8{255, 0, 0} {
		t.Errorf("frameborder=0 pixel (0,0) = %v, want red", got)
	}
	if got := px(bare, 299, 149); got != [3]uint8{255, 0, 0} || px(bare, 300, 150) != [3]uint8{255, 255, 255} {
		t.Errorf("the frame should be 300 by 150")
	}
}

func TestSelfEmbeddingStopsAtDepthAndFrameLimit(t *testing.T) {
	calls := 0
	self := `<body style="margin:0"><iframe src="self.html" style="display:block;width:100px;height:100px;border:0"></iframe><div style="height:5px;background:red"></div>`
	o := Options{Width: 200, Height: 200, BaseURL: "https://example.test/", Documents: func(string) (string, bool) {
		calls++
		return self, true
	}}
	var diags []onerender.Diagnostic
	o.Diagnose = func(d onerender.Diagnostic) { diags = append(diags, d) }
	renderOpts(t, self, o)
	// The top page asks once, each nested level once more; the fifth level is not made.
	if calls > 8 {
		t.Errorf("resolver was asked %d times for a self-embedding page", calls)
	}
	// A thousand frames: at most 64 documents are made.
	var b strings.Builder
	b.WriteString(frameBody)
	for i := 0; i < 1000; i++ {
		b.WriteString(`<iframe srcdoc="<p>x" style="width:4px;height:4px;border:0"></iframe>`)
	}
	made := 0
	o2 := Options{Width: 400, Height: 400, Documents: nil}
	o2.Diagnose = func(d onerender.Diagnostic) {
		if d.Kind == onerender.DiagLimitExceeded {
			made++
		}
	}
	renderOpts(t, b.String(), o2)
	if made == 0 {
		t.Errorf("1000 frames should hit the frame limit")
	}
}

func TestResponsiveFrameTakesContentHeight(t *testing.T) {
	doc := `<meta name="responsive-embedded-sizing" content="allow-origins=*"><style>*{margin:0}</style><div style="width:100px;height:60px;background:red"></div>`
	o := Options{Width: 400, Height: 300, BaseURL: "https://a.test/p.html",
		Documents: func(string) (string, bool) { return doc, true }}
	html := frameBody + `<iframe frameborder=0 src="f.html" style="display:block;frame-sizing:content-height;width:100px"></iframe><div style="height:5px;background:blue"></div>`
	img := renderOpts(t, html, o)
	if got := px(img, 5, 59); got != [3]uint8{255, 0, 0} {
		t.Errorf("last row of the frame content = %v, want red", got)
	}
	if got := px(img, 5, 61); got != [3]uint8{0, 0, 255} {
		t.Errorf("the row after the frame = %v, want blue", got)
	}
	// Without the meta the frame keeps 150 px.
	o.Documents = func(string) (string, bool) { return `<style>*{margin:0}</style><div style="height:60px"></div>`, true }
	img = renderOpts(t, html, o)
	if got := px(img, 5, 152); got != [3]uint8{0, 0, 255} {
		t.Errorf("frame without the meta: pixel below 150 px = %v, want blue", got)
	}
}

func TestMetaColorSchemeSetsTheNestedScheme(t *testing.T) {
	// The embedding document's meta color-scheme decides the nested
	// document's scheme when the frame's own color-scheme is normal.
	doc := `<style>body{margin:0;color-scheme:dark light}@media (prefers-color-scheme:dark){div{background:blue}}@media (prefers-color-scheme:light){div{background:red}}</style><div style="height:30px"></div>`
	html := `<meta name="color-scheme" content="dark">` + frameBody + `<iframe srcdoc="` + strings.ReplaceAll(doc, `"`, "&quot;") + `" style="display:block;border:0;width:30px;height:30px"></iframe>`
	img := renderOpts(t, html, Options{Width: 100, Height: 60})
	if got := px(img, 5, 5); got != [3]uint8{0, 0, 255} {
		t.Errorf("nested pixel = %v, want blue (dark)", got)
	}
}

func TestObjectWithoutDataShowsFallbackAndContentsUnboxes(t *testing.T) {
	img := renderOpts(t, frameBody+`<object style="display:block;background:red;width:20px">x</object>`, Options{Width: 60, Height: 40})
	// Fallback content makes a block of the text's height, not a 300 by 150 box.
	if got := px(img, 5, 1); got != [3]uint8{255, 0, 0} {
		t.Errorf("fallback block pixel = %v, want red", got)
	}
	if got := px(img, 5, 30); got != [3]uint8{255, 255, 255} {
		t.Errorf("below the fallback = %v, want white", got)
	}
	// display: contents takes the elements out with their content.
	img = renderOpts(t, frameBody+`<div style="color:red"><object style="display:contents">FAIL</object><iframe style="display:contents" srcdoc="x"></iframe></div>`, Options{Width: 60, Height: 40})
	for y := 0; y < 40; y++ {
		for x := 0; x < 60; x++ {
			if got := px(img, x, y); got != [3]uint8{255, 255, 255} {
				t.Fatalf("ink at (%d,%d) = %v; display: contents must show nothing", x, y, got)
			}
		}
	}
}

func TestNestedDarkCanvasIsTransparentWhenSchemesMatch(t *testing.T) {
	// CSS Color Adjust 1 section 2.2: a nested document with the scheme of its
	// embedding element has a transparent canvas; another scheme makes it
	// opaque in its own.
	dark := `<style>html{color-scheme:dark}</style>`
	frame := func(scheme string) string {
		return `<body style="margin:0;background:#c00"><iframe style="display:block;border:0;width:20px;height:20px;color-scheme:` + scheme + `" srcdoc="` + strings.ReplaceAll(dark, `"`, "&quot;") + `"></iframe>`
	}
	if got := px(renderOpts(t, frame("dark"), Options{Width: 40, Height: 40}), 5, 5); got != [3]uint8{204, 0, 0} {
		t.Errorf("matching schemes: pixel = %v, want the embedder's red showing through", got)
	}
	if got := px(renderOpts(t, frame("light"), Options{Width: 40, Height: 40}), 5, 5); got != [3]uint8{18, 18, 18} {
		t.Errorf("different schemes: pixel = %v, want the opaque dark canvas", got)
	}
}

func TestFrameAddressFragmentScrollsNestedDocument(t *testing.T) {
	doc := `<style>body{margin:0}div{height:40px}#t{background:#0a0}</style><div></div><div></div><div id=t></div><div></div>`
	o := Options{Width: 60, Height: 60, BaseURL: "https://a.test/p.html", Documents: func(string) (string, bool) { return doc, true }}
	img := renderOpts(t, frameBody+`<iframe src="f.html#t" scrolling=no style="display:block;border:0;width:50px;height:50px"></iframe>`, o)
	if got := px(img, 5, 5); got != [3]uint8{0, 170, 0} {
		t.Errorf("pixel = %v, want the target element scrolled to the top", got)
	}
}

func TestEmptyObjectKeepsDefaultSize(t *testing.T) {
	img := renderOpts(t, frameBody+`<object style="display:block;background:red"></object>`, Options{Width: 320, Height: 160})
	if got := px(img, 299, 149); got != [3]uint8{255, 0, 0} || px(img, 300, 150) != [3]uint8{255, 255, 255} {
		t.Errorf("an object with no data and no fallback should be 300 by 150")
	}
}
