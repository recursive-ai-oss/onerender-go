package onerender_test

import (
	"slices"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

const (
	routeBase  = "http://host.test/dir/page.html"
	routeSheet = `@font-face{font-family:F;src:url(f.woff2)}
.x{background:url(../img/c.png)}`
	routeHTML = `<link rel=stylesheet href="css/s.css">
<img src="a.png" width=4 height=4>
<div style="font-family:F;background-image:url(b.png)">text</div><p class=x>y</p>`
)

// recorder is a resolver that remembers every address it was asked for.
type recorder struct{ asked []string }

func (r *recorder) resolve(u string) ([]byte, bool) {
	r.asked = append(r.asked, u)
	if u == "http://host.test/dir/css/s.css" {
		return []byte(routeSheet), true
	}
	return nil, false
}

// Every address the document names reaches the host's resolver once, absolute
// against the base address, whichever way the document got into the page.
func TestResourcesAskedOnceAndAbsoluteFromEveryRoute(t *testing.T) {
	want := []string{
		"http://host.test/dir/a.png",
		"http://host.test/dir/b.png",
		"http://host.test/dir/css/s.css",
		"http://host.test/dir/f.woff2",
		"http://host.test/img/c.png",
	}
	// The sheet's own relative references resolve against the sheet, not the
	// page: css/f.woff2 and css/../img/c.png.
	want[3] = "http://host.test/dir/css/f.woff2"
	want[4] = "http://host.test/dir/img/c.png"
	slices.Sort(want)

	check := func(t *testing.T, r *recorder) {
		t.Helper()
		got := slices.Clone(r.asked)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("resolver was asked for\n  %q\nwant\n  %q", got, want)
		}
	}

	t.Run("NewPage and LoadDocument", func(t *testing.T) {
		var r recorder
		p := onerender.NewPage(onerender.Options{Width: 100, Height: 100, Fonts: onerender.NewRegisteredFonts(),
			BaseURL: routeBase, Resources: r.resolve})
		doc, err := onehtml.ParseBytes([]byte(routeHTML))
		if err != nil {
			t.Fatal(err)
		}
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		l := onerender.NewDisplayList()
		for range 2 {
			if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		check(t, &r)
	})

	t.Run("render.HTML", func(t *testing.T) {
		var r recorder
		if _, err := render.HTML(routeHTML, "", render.Options{Width: 100, Height: 100, BaseURL: routeBase, Resources: r.resolve}); err != nil {
			t.Fatal(err)
		}
		check(t, &r)
	})

	t.Run("render.Pages", func(t *testing.T) {
		var r recorder
		if _, err := render.Pages(routeHTML, "", render.Options{BaseURL: routeBase, Resources: r.resolve}, onerender.PagedOptions{Width: 100, Height: 100}); err != nil {
			t.Fatal(err)
		}
		check(t, &r)
	})

	t.Run("Builder", func(t *testing.T) {
		var r recorder
		b := onerender.NewBuilder(onerender.Options{Width: 100, Height: 100, Fonts: onerender.NewRegisteredFonts(),
			BaseURL: routeBase, Resources: r.resolve})
		root, _ := b.AddRoot("html")
		b.SetProperty(root, "display", "block")
		img, _ := b.AddElement(root, "img")
		b.SetProperty(img, "display", "block")
		b.SetSource(img, "a.png")
		div, _ := b.AddElement(root, "div")
		b.SetProperty(div, "display", "block")
		b.SetProperty(div, "height", "20px")
		b.SetProperty(div, "background-image", "url(b.png)")
		if _, err := b.Flush(); err != nil {
			t.Fatal(err)
		}
		b.Page().Layout()
		for range 2 {
			if err := b.Page().Paint(onerender.NewDisplayList(), onerender.PaintOptions{}); err != nil {
				t.Fatal(err)
			}
		}
		var builderWant = []string{"http://host.test/dir/a.png", "http://host.test/dir/b.png"}
		got := slices.Clone(r.asked)
		slices.Sort(got)
		if !slices.Equal(got, builderWant) {
			t.Errorf("builder: resolver was asked for %q, want %q", got, builderWant)
		}
	})
}
