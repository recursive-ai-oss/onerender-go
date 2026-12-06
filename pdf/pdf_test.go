package pdf

import (
	"bytes"
	"errors"
	"testing"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
)

func TestWriterRegions(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 384, Height: 192, Fonts: onerender.NewRegisteredFonts()})
	doc := parse(t, `<p>First</p><div style="height:400px"></div><p id="b">Second</p>`)
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{Tags: true}); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(Options{Page: PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}, Pixels: p})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := w.AddRegion(l, onerender.Rect{X: 0, Y: float64(i) * 192, W: 384, H: 192}, PageSetup{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.AddDestination("later", 2, 10); err != nil {
		t.Fatal(err)
	}
	if err := w.AddBookmark("Start", 1, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := w.AddBookmark("Deep", 3, 2, 0); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	res, err := w.Finish(&out)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 3 || res.Bytes != int64(out.Len()) {
		t.Fatalf("result %+v", res)
	}
	d, err := onepdf.OpenBytes(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	dest, ok := d.NamedDestination("later")
	if !ok || dest.Page != 2 {
		t.Errorf("destination %+v", dest)
	}
	items := d.Outline()
	if len(items) != 1 || len(items[0].Children) != 1 || items[0].Children[0].Title != "Deep" {
		t.Errorf("a bookmark that skips a level must nest one step below the entry before it: %+v", items)
	}
	if _, err := w.Finish(&out); !errors.Is(err, ErrFinished) {
		t.Errorf("second Finish: %v", err)
	}
	if err := w.AddPage(l, 100, 100); !errors.Is(err, ErrFinished) {
		t.Errorf("AddPage after Finish: %v", err)
	}
}

func TestWriterRefusals(t *testing.T) {
	if _, err := NewWriter(Options{Page: PageSetup{Width: 0, Height: 10}}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("page setup: %v", err)
	}
	w, _ := NewWriter(Options{})
	l := onerender.NewDisplayList()
	_ = l.PushClipRect(1, onerender.Rect{W: 1, H: 1})
	if err := w.AddPage(l, 100, 100); err == nil {
		t.Error("a list with an open scope was accepted")
	}
	_ = l.CloseScopes()
	if err := w.AddRegion(l, onerender.Rect{}, PageSetup{}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("empty region: %v", err)
	}
	if err := w.AddDestination("x", 3, 0); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("destination on a page that does not exist: %v", err)
	}
	if err := w.AddBookmark("x", 0, 0, 0); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("bookmark level 0: %v", err)
	}
	w2, _ := NewWriter(Options{MaxPages: 1})
	_ = w2.AddPage(l, 100, 100)
	if err := w2.AddPage(l, 100, 100); !errors.Is(err, ErrMaxPages) {
		t.Errorf("page cap: %v", err)
	}
}

func TestSFNTRoundTrip(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: onerender.NewRegisteredFonts()})
	if err := p.LoadDocument(parse(t, "<p>x")); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	_ = p.Paint(l, onerender.PaintOptions{})
	var f *onefont.Face
	for i, it := range l.Items() {
		if it.Kind == onerender.ItemGlyphRun {
			f = l.RunOf(i).Face.Face
		}
	}
	if f == nil {
		t.Fatal("no glyph run")
	}
	g, err := onefont.Parse(sfntBytes(f))
	if err != nil {
		t.Fatalf("the rebuilt font does not parse: %v", err)
	}
	if g.NumGlyphs() != f.NumGlyphs() || g.Family() != f.Family() {
		t.Error("the rebuilt font differs")
	}
}

func TestContentStreamNumbers(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 1: "1", -1.5: "-1.5", 0.00004: "0", 12.34567: "12.3457", 100: "100", -0.00006: "-0.0001"} {
		if got := string(appendNum(nil, in)); got != want {
			t.Errorf("appendNum(%v) = %q, want %q", in, got, want)
		}
	}
}

func parse(t *testing.T, html string) *onehtml.Document {
	t.Helper()
	d, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	return d
}
