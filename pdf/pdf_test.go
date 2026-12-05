package pdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onepdf/tag"
	pdftext "recursiveai.org/go/onepdf/text"
	"recursiveai.org/go/onerender"
)

const sample = `<!doctype html><html lang="en"><head><title>Report</title><style>body{margin:0;font:16px "Liberation Sans"}</style></head>
<body><h1>Title</h1><p>First <a href="https://example.com/a">link</a> and <a href="#end">jump</a>.</p>
<ul><li>one</li><li>two</li></ul>
<table><tr><th scope="col">A</th><th scope="row">B</th></tr><tr><td>1</td><td>2</td></tr></table>
<div style="height:400px"></div><h2 id="end">End</h2></body></html>`

func render(t *testing.T, html string, o Options) (*onepdf.Document, []byte, Result) {
	t.Helper()
	b, res, err := Bytes(html, "", o)
	if err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatalf("the file does not open: %v", err)
	}
	return d, b, res
}

func structTypes(d *onepdf.Document) []string {
	var out []string
	if st := tag.Structure(d); st != nil {
		for e := range st.Elements() {
			out = append(out, e.Type)
		}
	}
	return out
}

func TestHTMLTaggedFile(t *testing.T) {
	d, b, res := render(t, sample, Options{Page: PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}, Outline: true})
	if res.Pages < 2 || d.PageCount() != res.Pages {
		t.Fatalf("pages: result %d, file %d", res.Pages, d.PageCount())
	}
	if res.Bytes != int64(len(b)) {
		t.Errorf("Result.Bytes %d, file %d", res.Bytes, len(b))
	}
	p, _ := d.Page(0)
	if mb := p.MediaBox(); mb.X1-mb.X0 != 360 || mb.Y1-mb.Y0 != 216 {
		t.Errorf("media box %v, want 360 by 216", mb)
	}
	got := strings.Join(structTypes(d), " ")
	for _, want := range []string{"H1", "P", "Link", "L", "LI", "Lbl", "LBody", "Table", "TR", "TH", "TD", "H2"} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("structure lacks %s: %s", want, got)
		}
	}
	if !d.IsTagged() || d.Language() != "en" {
		t.Errorf("tagged %v, language %q", d.IsTagged(), d.Language())
	}
	// The external link and the in-document one.
	var uris, gotos int
	for pg := range d.Pages() {
		for _, a := range pg.Links() {
			act := d.ReadAction(a.Dict.Dict("A"))
			switch {
			case act != nil && act.Type == "URI":
				uris++
			case act != nil:
				gotos++
			}
		}
	}
	if uris != 1 || gotos != 1 {
		t.Errorf("links: %d external, %d internal", uris, gotos)
	}
	if _, ok := d.NamedDestination("end"); !ok {
		t.Error("no destination for #end")
	}
	if items := d.Outline(); len(items) != 1 || items[0].Title != "Title" {
		t.Errorf("outline %v", items)
	}
}

func TestDeterministic(t *testing.T) {
	o := Options{Metadata: Metadata{Created: time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)}}
	a, _, err := Bytes(sample, "", o)
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := Bytes(sample, "", o)
	if !bytes.Equal(a, b) {
		t.Error("two renders of one input differ")
	}
	// The info dictionary may sit in an object stream, so it is read through
	// the parser rather than searched for in the bytes.
	creation := func(b []byte) (string, bool) {
		d, err := onepdf.OpenBytes(b)
		if err != nil {
			t.Fatal(err)
		}
		info := d.Trailer().Dict("Info")
		if info == nil {
			return "", false
		}
		s, ok := info.Text("CreationDate")
		return string(s), ok
	}
	if got, ok := creation(a); !ok || got != "D:20261027120000Z" {
		t.Errorf("the creation date is %q (present %v)", got, ok)
	}
	c, _, _ := Bytes(sample, "", Options{})
	if _, ok := creation(c); ok {
		t.Error("a date was written without one being given")
	}
}

func TestErrors(t *testing.T) {
	for name, o := range map[string]Options{
		"width":    {Page: PageSetup{Width: 3, Height: 100}},
		"margins":  {Page: PageSetup{Width: 100, Height: 100, Margin: [4]float64{0, 50, 0, 50}}},
		"dpi":      {RasterDPI: 10},
		"maxpages": {MaxPages: -1},
		"profile":  {Profile: 64},
	} {
		if _, _, err := Bytes("<p>x", "", o); !errors.Is(err, onerender.ErrInvalidArgument) {
			t.Errorf("%s: error %v, want ErrInvalidArgument", name, err)
		}
	}
	_, _, err := Bytes(`<p>a</p><p style="break-before:page">b</p><p style="break-before:page">c</p>`, "", Options{MaxPages: 2})
	if !errors.Is(err, ErrMaxPages) || !errors.Is(err, ErrRender) {
		t.Errorf("page cap: %v", err)
	}
	_, _, err = Bytes("<title>T</title><p>x", "", Options{Profile: PDFUA1})
	if !errors.Is(err, ErrProfile) {
		t.Errorf("no language under PDF/UA-1: %v", err)
	}
	_, _, err = Bytes("<html lang=en><p>x", "", Options{Profile: PDFUA1})
	if !errors.Is(err, ErrProfile) {
		t.Errorf("no title under PDF/UA-1: %v", err)
	}
	_, _, err = Bytes("<html lang=en><title>t</title><p>x", "", Options{Profile: PDFUA1, Untagged: true})
	if !errors.Is(err, ErrProfile) {
		t.Errorf("untagged under PDF/UA-1: %v", err)
	}
}

func TestProfileMetadata(t *testing.T) {
	_, b, _ := render(t, `<html lang=en><title>T</title><h1>x</h1><p>y`, Options{Profile: PDFUA1 | PDFA2a})
	for _, want := range []string{"<pdfuaid:part>1<", "<pdfaid:part>2<", "<pdfaid:conformance>A<", "GTS_PDFA1", "DisplayDocTitle"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("file lacks %s", want)
		}
	}
}

func TestUntaggedAndUncompressed(t *testing.T) {
	d, b, _ := render(t, "<h1>x</h1><p>y", Options{Untagged: true, Uncompressed: true})
	if d.IsTagged() || tag.Structure(d) != nil {
		t.Error("untagged output has structure")
	}
	if !bytes.Contains(b, []byte("BT\n")) || bytes.Contains(b, []byte("MCID")) {
		t.Error("expected plain unmarked content")
	}
}

func TestIslandsAndVector(t *testing.T) {
	_, b, res := render(t, `<div style="width:100px;height:50px;background:#c00;filter:grayscale(1)"></div>`, Options{RasterDPI: 96})
	if !bytes.Contains(b, []byte("/Width 100")) && !bytes.Contains(b, []byte("/Width 101")) {
		t.Error("the filtered box was not rasterized at 96 dpi")
	}
	noted := false
	for _, d := range res.Diagnostics {
		noted = noted || strings.Contains(d.Message, "rasterized")
	}
	if !noted {
		t.Error("an island raised no diagnostic")
	}
	_, b, _ = render(t, `<div style="width:100px;height:50px;background:linear-gradient(red,blue);border:3px dashed #000;border-radius:8px;box-shadow:4px 4px #888;opacity:.5"></div>`, Options{Uncompressed: true})
	if bytes.Contains(b, []byte("/Subtype /Image")) {
		t.Error("vector content was rasterized")
	}
	if !bytes.Contains(b, []byte("/ShadingType 2")) {
		t.Error("the gradient is not a shading")
	}
}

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
	w, err := NewWriter(Options{Page: PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}, Images: p})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Declare("later"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := w.AddRegion(l, onerender.Rect{X: 0, Y: float64(i) * 192, W: 384, H: 192}); err != nil {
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
	if err := w.AddRegion(l, onerender.Rect{}); !errors.Is(err, onerender.ErrInvalidArgument) {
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

// Deeply nested boxes, a table of many rows and many links stay within the
// limits and never panic.
func TestHostileDocuments(t *testing.T) {
	deep := strings.Repeat("<div>", 3000) + "x" + strings.Repeat("</div>", 3000)
	if _, _, err := Bytes(deep, "", Options{}); err != nil && !errors.Is(err, onerender.ErrLimit) {
		t.Errorf("deep nesting: %v", err)
	}
	links := strings.Repeat(`<a href="#nope">x</a> <a href="javascript:alert(1)">y</a> `, 500)
	d, _, _ := render(t, links, Options{})
	for pg := range d.Pages() {
		if n := len(pg.Links()); n != 0 {
			t.Errorf("%d annotations for links without a usable target", n)
		}
	}
	rows := "<table>" + strings.Repeat("<tr><th>h</th><td>c</td></tr>", 2000) + "</table>"
	if _, res, err := Bytes(rows, "", Options{}); err != nil || res.Pages < 2 {
		t.Errorf("table: %v %+v", err, res)
	}
}

func TestLinkPolicy(t *testing.T) {
	html := `<a href="https://a.example/">a</a> <a href="mailto:x@y.z">m</a> <a href="ftp://h/f">f</a> <a href="#t">i</a><p id="t">t</p>`
	for pol, want := range map[LinkPolicy]int{LinksAll: 4, LinksWeb: 3, LinksInternalOnly: 1, LinksNone: 0} {
		d, _, _ := render(t, html, Options{Links: pol})
		n := 0
		for pg := range d.Pages() {
			n += len(pg.Links())
		}
		if n != want {
			t.Errorf("policy %d: %d links, want %d", pol, n, want)
		}
	}
}

func TestPresetsAndPageSize(t *testing.T) {
	d, _, _ := render(t, "<p>x", Options{Page: A4})
	p, _ := d.Page(0)
	if mb := p.MediaBox(); mb.X1 < 595.2 || mb.X1 > 595.3 || mb.Y1 < 841.8 || mb.Y1 > 841.9 {
		t.Errorf("A4 is %v", mb)
	}
	d, _, _ = render(t, "<p>x", Options{Page: Letter})
	p, _ = d.Page(0)
	if mb := p.MediaBox(); mb.X1 != 612 || mb.Y1 != 792 {
		t.Errorf("Letter is %v", mb)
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

// Hostile shapes that could plausibly go quadratic must stay fast: very deep
// nesting, many link and bookmark targets, and many filtered or clipped boxes.
func TestHostileShapesStayBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("timing-sensitive")
	}
	deep := strings.Repeat("<div>", 3000) + "x" + strings.Repeat("</div>", 3000)
	links := strings.Repeat(`<h2 id=a>t</h2><a href="#a">l</a>`, 3000)
	fx := strings.Repeat(`<div style="opacity:.5;filter:blur(1px);border-radius:4px;overflow:hidden;box-shadow:1px 1px 2px red">x</div>`, 600)
	for name, doc := range map[string]string{"deep": deep, "links": links, "effects": fx} {
		t0 := time.Now()
		Bytes(doc, "", Options{Page: PageSetup{Width: 300, Height: 200}, MaxPages: 50, Outline: true})
		if d := time.Since(t0); d > 5*time.Second {
			t.Errorf("%s took %v", name, d)
		} else {
			t.Logf("%s %v", name, d)
		}
	}
}

// A long table's file stays small: its structure elements go into object
// streams, and plain text carries no ActualText beside the font's own map.
// The bound is on the file's size, which is the same on every platform.
func TestLongTableFileStaysSmall(t *testing.T) {
	b, res, err := Bytes(benchDoc(2000), "", Options{Page: Letter})
	if err != nil {
		t.Fatal(err)
	}
	if per := len(b) / 2000; per > 200 {
		t.Errorf("%d pages, %d bytes: %d bytes per row", res.Pages, len(b), per)
	}
}

func TestActualTextOnlyWhereTheFontMapFallsShort(t *testing.T) {
	plain, _, err := Bytes(`<p>Plain text here</p>`, "", Options{Uncompressed: true})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte("ActualText")) {
		t.Error("plain text got an ActualText span")
	}
	// A bidirectional run reads in a different order than it is drawn.
	rtl, _, err := Bytes(`<p dir=rtl>abc אבג</p>`, "", Options{Uncompressed: true})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rtl, []byte("ActualText")) {
		t.Error("a run in the other direction lost its ActualText")
	}
}

// fontPrograms counts the font descriptors that carry a TrueType program. The
// descriptors may sit in object streams, so the file is read through the
// parser rather than searched.
func fontPrograms(t *testing.T, file []byte) int {
	t.Helper()
	d, err := onepdf.OpenBytes(file)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for i := 1; i <= d.ObjectCount(); i++ {
		if o, err := d.Object(i); err == nil {
			if dict, ok := o.(*onepdf.Dict); ok && dict.Get("FontFile2") != nil {
				n++
			}
		}
	}
	return n
}

// The font programs are in the file, cut down to the glyphs shown, and the
// text still extracts as written.
func TestFontsAreEmbedded(t *testing.T) {
	d, b, res := render(t, `<p>Hello, <b>world</b> fi</p>`, Options{})
	if fontPrograms(t, b) == 0 {
		t.Error("no embedded TrueType program")
	}
	if len(res.Diagnostics) != 0 {
		t.Errorf("diagnostics: %v", res.Diagnostics)
	}
	pg, _ := d.Page(0)
	tx, _ := pdftext.Page(pg)
	if got := strings.TrimSpace(tx.Text()); got != "Hello, world fi" {
		t.Errorf("extracted %q", got)
	}
	// A subset of two faces is far smaller than the whole files.
	if len(b) > 100_000 {
		t.Errorf("the file is %d bytes: fonts are not subset", len(b))
	}
}

// A face whose OS/2 fsType restricts embedding is embedded anyway and the
// document says so.
func TestRestrictedFontIsEmbeddedWithDiagnostic(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: onerender.NewRegisteredFonts()})
	if err := p.LoadDocument(parse(t, "<p>x")); err != nil {
		t.Fatal(err)
	}
	l := onerender.NewDisplayList()
	_ = p.Paint(l, onerender.PaintOptions{})
	var face *onefont.Face
	for i, it := range l.Items() {
		if it.Kind == onerender.ItemGlyphRun {
			face = l.RunOf(i).Face.Face
		}
	}
	data := sfntBytes(face)
	n := int(binary.BigEndian.Uint16(data[4:]))
	for i := 0; i < n; i++ {
		e := data[12+16*i:]
		if string(e[:4]) == "OS/2" {
			off := int(binary.BigEndian.Uint32(e[8:]))
			binary.BigEndian.PutUint16(data[off+8:], 0x0002)
		}
	}
	fonts := onerender.NewFonts()
	if _, err := fonts.Add(data); err != nil {
		t.Fatal(err)
	}
	b, res, err := Bytes(`<p style="font-family:`+face.Family()+`">Restricted</p>`, "", Options{Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}
	if fontPrograms(t, b) == 0 {
		t.Error("the restricted font was not embedded")
	}
	found := false
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "restricts embedding") {
			found = true
		}
	}
	if !found {
		t.Errorf("no diagnostic: %v", res.Diagnostics)
	}
}

// Subsetting a face with composite glyphs keeps components numbered above
// every glyph shown; the file must still be written (Carlito and Caladea
// have such glyphs).
func TestSubsetKeepsHighComponentGlyphs(t *testing.T) {
	html := `<html lang="en"><body style="font:16px 'Liberation Sans'"><p style="font-family:Carlito">Calibri look</p><p style="font-family:Caladea">Cambria look</p><p style="font-family:monospace">Mono</p>`
	_, b, _ := render(t, html, Options{Profile: PDFA2a, Metadata: Metadata{Title: "P"}})
	if n := fontPrograms(t, b); n != 3 {
		t.Errorf("%d embedded programs, want 3", n)
	}
}

// A face standing in for bold is filled and stroked, and one standing in for
// italic leans through the text matrix; a family with the real faces is
// written plainly.
func TestSyntheticStylesInContent(t *testing.T) {
	font, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	res := func(u string) ([]byte, bool) { return font, u == "/only.ttf" }
	page := func(css string) string {
		_, b, _ := render(t, `<style>@font-face{font-family:Only;src:url(/only.ttf)}body{font:20px Only}</style><p style="`+css+`">Hi`, Options{Uncompressed: true, Resources: res})
		return string(b)
	}
	if !strings.Contains(page("font-weight:bold"), "\n2 Tr\n") {
		t.Error("synthetic bold is not stroked")
	}
	if strings.Contains(page("font-weight:bold;font-synthesis:none"), " Tr\n") {
		t.Error("font-synthesis: none still stroked the text")
	}
	if !strings.Contains(page("font-style:italic"), "1 0 0.25 -1 ") {
		t.Error("synthetic italic does not lean the text matrix")
	}
}
