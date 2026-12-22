package onerender

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// sizedHost serves a picture of the size an address names, as "200x100.png".
func sizedPage(t *testing.T, html string, w, h, dpr float64) (*Page, *[]string) {
	t.Helper()
	asked := &[]string{}
	pics := map[string][]byte{}
	p := NewPage(Options{
		Width: w, Height: h, DevicePixelRatio: dpr, Fonts: loadTestFonts(t), BaseURL: "http://kit.invalid/",
		Resources: func(u string) ([]byte, bool) {
			name, _, _ := strings.Cut(strings.TrimPrefix(u, "http://kit.invalid/"), ".png")
			ws, hs, ok := strings.Cut(name, "x")
			iw, err1 := strconv.Atoi(ws)
			ih, err2 := strconv.Atoi(hs)
			if !ok || err1 != nil || err2 != nil {
				return nil, false
			}
			*asked = append(*asked, name)
			if pics[name] == nil {
				pics[name] = testPicture(t, iw, ih)
			}
			return pics[name], true
		},
	})
	if err := p.LoadDocument(parseHTML(t, `<style>body{margin:0;font-size:20px}img{display:block}</style>`+html)); err != nil {
		t.Fatal(err)
	}
	return p, asked
}

// checkPicture compares the candidate an img chose, its natural size and the
// width of its box.
func checkPicture(t *testing.T, p *Page, id, chosen string, nw, nh int, width float64) {
	t.Helper()
	s, _ := p.ImageState(byID(t, p, id))
	got, _, _ := strings.Cut(strings.TrimPrefix(s.CurrentSrc, "http://kit.invalid/"), ".png")
	r, _ := p.BoundingClientRect(byID(t, p, id))
	if got != chosen || s.NaturalWidth != nw || s.NaturalHeight != nh || math.Abs(r.W-width) > 0.02 {
		t.Errorf("%s: %q natural %dx%d width %g, want %q %dx%d %g", id, got, s.NaturalWidth, s.NaturalHeight, r.W, chosen, nw, nh, width)
	}
}

// srcsetWidths is a srcset of pictures twice as wide as high, one for each
// width.
func srcsetWidths(ws ...int) string {
	var c []string
	for _, w := range ws {
		c = append(c, strconv.Itoa(w)+"x"+strconv.Itoa(w/2)+".png "+strconv.Itoa(w)+"w")
	}
	return `srcset="` + strings.Join(c, ", ") + `"`
}

// The sizes attribute as Chrome 156 reads it in an 800 px wide viewport.
func TestSizesAttribute(t *testing.T) {
	all := srcsetWidths(100, 200, 300, 400, 500, 600, 700, 800, 1000, 1200, 1600, 2000)
	cases := []struct {
		sizes, chosen string
		nw, nh        int
		width         float64
	}{
		{"-", "800x400", 800, 400, 800}, {"", "800x400", 800, 400, 800}, {"150px", "200x100", 150, 75, 150}, {"50vw", "400x200", 400, 200, 400},
		{"calc(50vw - 100px)", "300x150", 300, 150, 300}, {"10em", "200x100", 160, 80, 160}, {"10rem", "200x100", 160, 80, 160},
		{"(max-width: 900px) 120px, 700px", "200x100", 120, 60, 120}, {"(min-width: 900px) 120px, 700px", "700x350", 700, 350, 700},
		{"(min-width: 900px) 120px", "800x400", 800, 400, 800}, {"200px, 600px", "200x100", 200, 100, 200}, {"junk, 200px", "200x100", 200, 100, 200},
		{"-5px, 200px", "200x100", 200, 100, 200}, {"50%, 200px", "200x100", 200, 100, 200}, {"0", "100x50", 0, 0, 0}, {"0px", "100x50", 0, 0, 0},
		{"300, 200px", "200x100", 200, 100, 200}, {"(bogus) 100px, 200px", "200x100", 200, 100, 200},
		{"not (max-width: 900px) 100px, 300px", "300x150", 300, 150, 300}, {"(min-width: 1px) and (max-width: 900px) 100px, 300px", "100x50", 100, 50, 100},
		{"screen and (min-width: 1px) 100px, 300px", "300x150", 300, 150, 300}, {"print 100px, 300px", "300x150", 300, 150, 300},
		{"min(100px, 50vw)", "100x50", 100, 50, 100}, {"clamp(100px, 50vw, 200px)", "200x100", 200, 100, 200}, {"100px,", "100x50", 100, 50, 100},
		{"100px 200px", "800x400", 800, 400, 800}, {"calc(10px - 100px)", "100x50", 0, 0, 0},
		{"(orientation: landscape) 100px, 300px", "100x50", 100, 50, 100}, {"(min-resolution: 2dppx) 100px, 300px", "300x150", 300, 150, 300},
		{"/* a */ 100px /* b */", "100x50", 100, 50, 100}, {"(MAX-WIDTH: 900PX) 120PX, 700px", "200x100", 120, 60, 120},
		{"(width < 900px) 120px, 700px", "200x100", 120, 60, 120},
		// Without loading=lazy auto is the viewport's width, and the box is the
		// 300 by 150 of the user agent style sheet.
		{"auto", "800x400", 800, 400, 300}, {"auto, 100px", "800x400", 800, 400, 300},
	}
	html := ""
	for i, c := range cases {
		attr := ` sizes="` + c.sizes + `"`
		if c.sizes == "-" {
			attr = ""
		}
		html += `<img id=i` + strconv.Itoa(i) + ` ` + all + attr + `>`
	}
	p, _ := sizedPage(t, html, 800, 600, 1)
	for i, c := range cases {
		if t.Failed() {
			t.Logf("sizes before %q: %q", c.sizes, cases[max(i-1, 0)].sizes)
		}
		checkPicture(t, p, "i"+strconv.Itoa(i), c.chosen, c.nw, c.nh, c.width)
	}
}

// Which candidates are read, and the whole pixels of a natural size.
func TestSrcsetWidthDescriptors(t *testing.T) {
	for _, c := range []struct {
		attrs, chosen string
		nw, nh        int
		width         float64
	}{
		{srcsetWidths(200, 400) + ` sizes=100px src=1000x500.png`, "200x100", 100, 50, 100},
		{`srcset="10x10.png 1x, 300x10.png 300w" sizes=100px`, "10x10", 10, 10, 10},
		{`srcset="10x10.png 100w 1x, 200x10.png 200w" sizes=100px`, "200x10", 100, 5, 100},
		{`srcset="100x10.png 100w 10h, 200x10.png 200w" sizes=100px`, "100x10", 100, 10, 100},
		{`srcset="10x10.png 10h, 20x10.png" sizes=100px`, "20x10", 20, 10, 20},
		{`srcset="10x10.png 0w, 200x10.png 200w" sizes=100px`, "200x10", 100, 5, 100},
		{`srcset="10x10.png 1.5w, 200x10.png 200w" sizes=100px`, "200x10", 100, 5, 100},
		{`srcset="100x10.png 200w, 200x20.png 200w" sizes=100px`, "100x10", 50, 5, 50},
		{srcsetWidths(800, 200, 400) + ` sizes=300px`, "400x200", 300, 150, 300},
		{`srcset="50x50.png 400w" sizes=200px`, "50x50", 25, 25, 25},
		{`srcset="101x33.png 300w" sizes=100px`, "101x33", 33, 11, 33.667},
		{srcsetWidths(200, 400, 800) + ` sizes=100px width=350`, "200x100", 100, 50, 350},
		{srcsetWidths(200, 400) + ` sizes=180px`, "200x100", 180, 90, 180},
		{srcsetWidths(200, 400) + ` sizes=210px`, "400x200", 209, 104, 210},
		{srcsetWidths(100, 300, 900) + ` sizes=520px`, "900x450", 519, 259, 520},
	} {
		p, _ := sizedPage(t, `<img id=a `+c.attrs+`>`, 800, 600, 1)
		checkPicture(t, p, "a", c.chosen, c.nw, c.nh, c.width)
	}
}

// sizes=auto on a lazy image fills the box it is laid out in: nothing is asked
// for before the box is measured, and a new width chooses again.
func TestSizesAutoLazy(t *testing.T) {
	all := srcsetWidths(100, 200, 300, 400, 500, 600, 700, 800)
	for _, c := range []struct {
		attrs, chosen string
		nw, nh        int
		width         float64
	}{
		{`sizes=auto width=250 height=50`, "300x150", 250, 125, 250},
		{`sizes="auto, 700px" style="width:350px;height:50px"`, "400x200", 349, 174, 350},
		{`sizes=auto`, "300x150", 300, 150, 300},
		{`sizes=auto style=height:50px`, "300x150", 300, 150, 300},
		{`width=250 height=50`, "800x400", 800, 400, 250},
		{`sizes="AUTO" width=450 height=50`, "500x250", 450, 225, 450},
	} {
		p, asked := sizedPage(t, `<img id=a loading=lazy `+all+` `+c.attrs+`>`, 800, 600, 1)
		p.Frame()
		checkPicture(t, p, "a", c.chosen, c.nw, c.nh, c.width)
		if len(*asked) == 0 || strings.Join(*asked, " ") != strings.TrimSpace(strings.Repeat(c.chosen+" ", len(*asked))) {
			t.Errorf("%s: asked for %v, want only %s", c.attrs, *asked, c.chosen)
		}
	}

	p, _ := sizedPage(t, `<div id=d style=width:150px><img id=a loading=lazy sizes=auto style=width:100% `+all+`></div>`, 800, 600, 1)
	var log []string
	imageLog(t, p, &log)
	p.Frame()
	checkPicture(t, p, "a", "200x100", 150, 75, 150)
	p.Tree().SetStyle(byID(t, p, "d"), widthStyle(p, byID(t, p, "d"), 450))
	p.Frame()
	checkPicture(t, p, "a", "500x250", 450, 225, 450)
	if len(log) != 2 {
		t.Errorf("events %q, want a load for each picture", log)
	}
	// Losing loading=lazy goes back to the viewport's width.
	p.Tree().RemoveAttr(byID(t, p, "a"), "loading")
	p.Frame()
	checkPicture(t, p, "a", "800x400", 800, 400, 450)
}

func widthStyle(p *Page, id NodeID, w float64) *Style {
	st := *p.Tree().Style(id)
	st.Width = PxLength(w)
	return &st
}

// A new viewport or pixel ratio chooses again, for a source's sizes as for the
// img's, and ends as a page loaded that way does.
func TestSizesReselect(t *testing.T) {
	all := srcsetWidths(100, 200, 400, 800, 1600)
	html := `<img id=a ` + all + ` sizes="(min-width: 500px) 200px, 50vw">` +
		`<img id=b ` + all + `>` +
		`<picture><source ` + all + ` sizes=100px media="(min-width: 500px)"><img id=c ` + all + ` sizes=400px></picture>`
	type view struct{ w, dpr float64 }
	p, _ := sizedPage(t, html, 800, 600, 1)
	var log []string
	imageLog(t, p, &log)
	p.Frame()
	// A new candidate reports a load of its own.
	log = nil
	p.Resize(400, 600, 1)
	p.Frame()
	if len(log) != 2 {
		t.Errorf("events %q, want a load for b and c, whose candidate changed", log)
	}
	for _, v := range []view{{800, 1}, {400, 1}, {400, 2}, {800, 2}, {800, 1}} {
		p.Resize(v.w, 600, v.dpr)
		p.Frame()
		fresh, _ := sizedPage(t, html, v.w, 600, v.dpr)
		for _, id := range []string{"a", "b", "c"} {
			got, _ := p.ImageState(byID(t, p, id))
			want, _ := fresh.ImageState(byID(t, fresh, id))
			gr, _ := p.BoundingClientRect(byID(t, p, id))
			wr, _ := fresh.BoundingClientRect(byID(t, fresh, id))
			if got != want || gr != wr {
				t.Errorf("%v %s: %+v %v, fresh %+v %v", v, id, got, gr, want, wr)
			}
		}
	}
	log = nil
	p.SetViewport(400, 600)
	p.Frame()
	if len(log) != 2 {
		t.Errorf("viewport: events %q, want a load for b and c, whose candidate changed", log)
	}
	checkPicture(t, p, "a", "200x100", 200, 100, 200)
	checkPicture(t, p, "b", "400x200", 400, 200, 400)
	checkPicture(t, p, "c", "400x200", 400, 200, 400)
}

// Edits of sizes, loading and the box's width through change sets end as
// loading the edited document does.
func TestSizesUpdate(t *testing.T) {
	all := srcsetWidths(100, 200, 400, 800)
	page := func(sizes, style string) string {
		return `<img id=a loading=lazy ` + all + ` sizes="` + sizes + `" style="` + style + `">`
	}
	p, _ := sizedPage(t, page("100px", ""), 800, 600, 1)
	if s, _ := p.ImageState(byID(t, p, "a")); s.NaturalWidth != 100 {
		t.Fatalf("%+v", s)
	}
	for _, c := range []struct{ sizes, style string }{
		{"auto", ""}, {"auto", "width:150px"}, {"auto", "width:700px"}, {"200px", "width:700px"}, {"auto", "width:90px;display:inline"},
	} {
		e := p.doc.Edit()
		img, _ := p.doc.SelectFirst("img")
		if err := e.SetAttribute(img, "sizes", c.sizes); err != nil {
			t.Fatal(err)
		}
		if err := e.SetAttribute(img, "style", c.style); err != nil {
			t.Fatal(err)
		}
		cs := e.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		p.Frame()
		fresh, _ := sizedPage(t, page(c.sizes, c.style), 800, 600, 1)
		fresh.Frame()
		got, _ := p.ImageState(byID(t, p, "a"))
		want, _ := fresh.ImageState(byID(t, fresh, "a"))
		gr, _ := p.BoundingClientRect(byID(t, p, "a"))
		wr, _ := fresh.BoundingClientRect(byID(t, fresh, "a"))
		if got != want || gr != wr || !got.Complete {
			t.Errorf("%v: %+v %v, fresh %+v %v", c, got, gr, want, wr)
		}
	}

	// An image that is no longer shown keeps its picture; one never shown
	// waits and asks for nothing.
	p.Tree().SetAttr(byID(t, p, "a"), "sizes", "auto")
	p.Frame()
	shown, _ := p.ImageState(byID(t, p, "a"))
	st := *p.Tree().Style(byID(t, p, "a"))
	st.Display = DisplayNone
	p.Tree().SetStyle(byID(t, p, "a"), &st)
	p.Frame()
	if s, _ := p.ImageState(byID(t, p, "a")); s != shown {
		t.Errorf("hidden: %+v, was %+v", s, shown)
	}
	hidden, asked := sizedPage(t, page("auto", "display:none"), 800, 600, 1)
	hidden.Frame()
	if s, _ := hidden.ImageState(byID(t, hidden, "a")); s.Complete || len(*asked) != 0 {
		t.Errorf("never shown: %+v, asked for %v", s, *asked)
	}
}

func FuzzSrcsetSizes(f *testing.F) {
	f.Add("a.png 100w, b.png 2x, c.png 1w 2h, d.png (,) 3x", "(max-width: 900px) calc(50vw - 1px), 10em")
	f.Add("a,,, b 1e9x, c 99999999999999999999w", "not (x) min(1px, 2px), auto, /* c")
	p := NewPage(Options{Width: 800, Height: 600})
	if err := p.LoadDocument(parseHTML(f, "<p>x")); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, srcset, sizes string) {
		if len(srcset) > 1<<14 || len(sizes) > 1<<14 {
			return
		}
		c := parseSrcset(srcset)
		if len(c) > maxSrcsetCands {
			t.Fatalf("%d candidates", len(c))
		}
		for _, x := range c {
			if x.url == "" || x.width < 0 || (x.width == 0) != (x.density > 0) {
				t.Fatalf("candidate %+v", x)
			}
		}
		w := p.sizesWidth(sizes)
		if !(w >= 0 && w <= 1e7) {
			t.Fatalf("width %v", w)
		}
		clear(p.sizes.widths)
		if again := p.sizesWidth(sizes); again != w {
			t.Fatalf("%v then %v", w, again)
		}
	})
}
