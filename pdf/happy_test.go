package pdf_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onepdf/tag"
	pdftext "recursiveai.org/go/onepdf/text"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

const sample = `<!doctype html><html lang="en"><head><title>Report</title><style>body{margin:0;font:16px "Liberation Sans"}</style></head>
<body><h1>Title</h1><p>First <a href="https://example.com/a">link</a> and <a href="#end">jump</a>.</p>
<ul><li>one</li><li>two</li></ul>
<table><tr><th scope="col">A</th><th scope="row">B</th></tr><tr><td>1</td><td>2</td></tr></table>
<div style="height:400px"></div><h2 id="end">End</h2></body></html>`

func build(t *testing.T, html string, o pdf.Options) (*onepdf.Document, []byte, pdf.Result) {
	t.Helper()
	return buildWith(t, html, render.Options{}, render.PDFOptions{File: o})
}

func buildWith(t *testing.T, html string, ro render.Options, po render.PDFOptions) (*onepdf.Document, []byte, pdf.Result) {
	t.Helper()
	b, res, err := render.PDFBytes(html, "", ro, po)
	if err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatalf("the file does not open: %v", err)
	}
	return d, b, res
}

func bytesOf(html, css string, o pdf.Options) ([]byte, pdf.Result, error) {
	return render.PDFBytes(html, css, render.Options{}, render.PDFOptions{File: o})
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
	d, b, res := buildWith(t, sample, render.Options{}, render.PDFOptions{File: pdf.Options{Page: pdf.PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}}, Outline: &render.OutlineOptions{}})
	if res.Pages < 2 || d.PageCount() != res.Pages {
		t.Fatalf("pages: result %d, file %d", res.Pages, d.PageCount())
	}
	if res.Bytes != int64(len(b)) {
		t.Errorf("pdf.Result.Bytes %d, file %d", res.Bytes, len(b))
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
	o := pdf.Options{Metadata: pdf.Metadata{Created: time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)}}
	a, _, err := bytesOf(sample, "", o)
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := bytesOf(sample, "", o)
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
	c, _, _ := bytesOf(sample, "", pdf.Options{})
	if _, ok := creation(c); ok {
		t.Error("a date was written without one being given")
	}
}

func TestErrors(t *testing.T) {
	for name, o := range map[string]pdf.Options{
		"width":    {Page: pdf.PageSetup{Width: 3, Height: 100}},
		"margins":  {Page: pdf.PageSetup{Width: 100, Height: 100, Margin: [4]float64{0, 50, 0, 50}}},
		"dpi":      {RasterDPI: 10},
		"maxpages": {MaxPages: -1},
		"profile":  {Profile: 64},
	} {
		if _, _, err := bytesOf("<p>x", "", o); !errors.Is(err, onerender.ErrInvalidArgument) {
			t.Errorf("%s: error %v, want ErrInvalidArgument", name, err)
		}
	}
	_, _, err := bytesOf(`<p>a</p><p style="break-before:page">b</p><p style="break-before:page">c</p>`, "", pdf.Options{MaxPages: 2})
	if !errors.Is(err, pdf.ErrMaxPages) || !errors.Is(err, pdf.ErrRender) || !errors.Is(err, onerender.ErrLimit) {
		t.Errorf("page cap: %v", err)
	}
	_, _, err = bytesOf("<title>T</title><p>x", "", pdf.Options{Profile: pdf.PDFUA1})
	if !errors.Is(err, pdf.ErrProfile) {
		t.Errorf("no language under PDF/UA-1: %v", err)
	}
	_, _, err = bytesOf("<html lang=en><p>x", "", pdf.Options{Profile: pdf.PDFUA1})
	if !errors.Is(err, pdf.ErrProfile) {
		t.Errorf("no title under PDF/UA-1: %v", err)
	}
	_, _, err = bytesOf("<html lang=en><title>t</title><p>x", "", pdf.Options{Profile: pdf.PDFUA1, Untagged: true})
	if !errors.Is(err, pdf.ErrProfile) {
		t.Errorf("untagged under PDF/UA-1: %v", err)
	}
}

func TestProfileMetadata(t *testing.T) {
	_, b, _ := build(t, `<html lang=en><title>T</title><h1>x</h1><p>y`, pdf.Options{Profile: pdf.PDFUA1 | pdf.PDFA2a})
	for _, want := range []string{"<pdfuaid:part>1<", "<pdfaid:part>2<", "<pdfaid:conformance>A<", "GTS_PDFA1", "DisplayDocTitle"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("file lacks %s", want)
		}
	}
}

func TestUntaggedAndUncompressed(t *testing.T) {
	d, b, _ := build(t, "<h1>x</h1><p>y", pdf.Options{Untagged: true, Uncompressed: true})
	if d.IsTagged() || tag.Structure(d) != nil {
		t.Error("untagged output has structure")
	}
	if !bytes.Contains(b, []byte("BT\n")) || bytes.Contains(b, []byte("MCID")) {
		t.Error("expected plain unmarked content")
	}
}

func TestIslandsAndVector(t *testing.T) {
	_, b, res := build(t, `<div style="width:100px;height:50px;background:#c00;filter:grayscale(1)"></div>`, pdf.Options{RasterDPI: 96})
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
	_, b, _ = build(t, `<div style="width:100px;height:50px;background:linear-gradient(red,blue);border:3px dashed #000;border-radius:8px;box-shadow:4px 4px #888;opacity:.5"></div>`, pdf.Options{Uncompressed: true})
	if bytes.Contains(b, []byte("/Subtype /Image")) {
		t.Error("vector content was rasterized")
	}
	if !bytes.Contains(b, []byte("/ShadingType 2")) {
		t.Error("the gradient is not a shading")
	}
}

// Deeply nested boxes, a table of many rows and many links stay within the
// limits and never panic.
func TestHostileDocuments(t *testing.T) {
	deep := strings.Repeat("<div>", 3000) + "x" + strings.Repeat("</div>", 3000)
	if _, _, err := bytesOf(deep, "", pdf.Options{}); err != nil && !errors.Is(err, onerender.ErrLimit) {
		t.Errorf("deep nesting: %v", err)
	}
	links := strings.Repeat(`<a href="#nope">x</a> <a href="javascript:alert(1)">y</a> `, 500)
	d, _, _ := build(t, links, pdf.Options{})
	for pg := range d.Pages() {
		if n := len(pg.Links()); n != 0 {
			t.Errorf("%d annotations for links without a usable target", n)
		}
	}
	rows := "<table>" + strings.Repeat("<tr><th>h</th><td>c</td></tr>", 2000) + "</table>"
	if _, res, err := bytesOf(rows, "", pdf.Options{}); err != nil || res.Pages < 2 {
		t.Errorf("table: %v %+v", err, res)
	}
}

func TestLinkPolicy(t *testing.T) {
	html := `<a href="https://a.example/">a</a> <a href="mailto:x@y.z">m</a> <a href="ftp://h/f">f</a> <a href="#t">i</a><p id="t">t</p>`
	for pol, want := range map[pdf.LinkPolicy]int{pdf.LinksAll: 4, pdf.LinksWeb: 3, pdf.LinksInternalOnly: 1, pdf.LinksNone: 0} {
		d, _, _ := build(t, html, pdf.Options{Links: pol})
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
	d, _, _ := build(t, "<p>x", pdf.Options{Page: pdf.A4})
	p, _ := d.Page(0)
	if mb := p.MediaBox(); mb.X1 < 595.2 || mb.X1 > 595.3 || mb.Y1 < 841.8 || mb.Y1 > 841.9 {
		t.Errorf("pdf.A4 is %v", mb)
	}
	d, _, _ = build(t, "<p>x", pdf.Options{Page: pdf.Letter})
	p, _ = d.Page(0)
	if mb := p.MediaBox(); mb.X1 != 612 || mb.Y1 != 792 {
		t.Errorf("pdf.Letter is %v", mb)
	}
}

// Hostile shapes that could plausibly go quadratic must scale linearly: very
// deep nesting, many link and bookmark targets, and many filtered or clipped
// boxes. Doubling the input may at most triple the allocations (linear work
// gives two, quadratic work four), and the file stays small. Counting
// allocations gives the same answer on every machine, which a clock does not.
func TestHostileShapesStayBounded(t *testing.T) {
	if testing.Short() {
		t.Skip("renders large documents")
	}
	shapes := map[string]func(n int) string{
		"deep":  func(n int) string { return strings.Repeat("<div>", n) + "x" + strings.Repeat("</div>", n) },
		"links": func(n int) string { return strings.Repeat(`<h2 id=a>t</h2><a href="#a">l</a>`, n) },
		"effects": func(n int) string {
			return strings.Repeat(`<div style="opacity:.5;filter:blur(1px);border-radius:4px;overflow:hidden;box-shadow:1px 1px 2px red">x</div>`, n)
		},
	}
	base := map[string]int{"deep": 1500, "links": 1500, "effects": 150}
	mallocs := func(doc string) (uint64, int) {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		out, _, _ := render.PDFBytes(doc, "", render.Options{}, render.PDFOptions{File: pdf.Options{Page: pdf.PageSetup{Width: 300, Height: 200}, MaxPages: 50}, Outline: &render.OutlineOptions{}})
		runtime.ReadMemStats(&after)
		return after.Mallocs - before.Mallocs, len(out)
	}
	for _, name := range []string{"deep", "links", "effects"} {
		n := base[name]
		m1, size1 := mallocs(shapes[name](n))
		m2, size2 := mallocs(shapes[name](2 * n))
		if m1 == 0 || m2 > 3*m1 {
			t.Errorf("%s: %d allocations for n=%d, %d for n=%d: more than linear", name, m1, n, m2, 2*n)
		}
		if size1 > 8<<20 || size2 > 8<<20 {
			t.Errorf("%s: file of %d and %d bytes", name, size1, size2)
		}
		t.Logf("%s: %d -> %d allocations, %d -> %d bytes", name, m1, m2, size1, size2)
	}
}

// A long table's file stays small: its structure elements go into object
// streams, and plain text carries no ActualText beside the font's own map.
// The bound is on the file's size, which is the same on every platform.
func TestLongTableFileStaysSmall(t *testing.T) {
	b, res, err := bytesOf(benchDoc(2000), "", pdf.Options{Page: pdf.Letter})
	if err != nil {
		t.Fatal(err)
	}
	if per := len(b) / 2000; per > 200 {
		t.Errorf("%d pages, %d bytes: %d bytes per row", res.Pages, len(b), per)
	}
}

func TestActualTextOnlyWhereTheFontMapFallsShort(t *testing.T) {
	plain, _, err := bytesOf(`<p>Plain text here</p>`, "", pdf.Options{Uncompressed: true})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte("ActualText")) {
		t.Error("plain text got an ActualText span")
	}
	// A bidirectional run reads in a different order than it is drawn.
	rtl, _, err := bytesOf(`<p dir=rtl>abc אבג</p>`, "", pdf.Options{Uncompressed: true})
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
	d, b, res := build(t, `<p>Hello, <b>world</b> fi</p>`, pdf.Options{})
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
	data := pdf.SFNTBytes(face)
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
	b, res, err := render.PDFBytes(`<p style="font-family:`+face.Family()+`">Restricted</p>`, "", render.Options{Fonts: fonts}, render.PDFOptions{})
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
	_, b, _ := build(t, html, pdf.Options{Profile: pdf.PDFA2a, Metadata: pdf.Metadata{Title: "P"}})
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
		_, b, _ := buildWith(t, `<style>@font-face{font-family:Only;src:url(/only.ttf)}body{font:20px Only}</style><p style="`+css+`">Hi`, render.Options{Resources: res}, render.PDFOptions{File: pdf.Options{Uncompressed: true}})
		return string(b)
	}
	if !strings.Contains(page("font-weight:bold"), "\n2 Tr\n") {
		t.Error("synthetic bold is not stroked")
	}
	if strings.Contains(page("font-weight:bold;font-synthesis:none"), " Tr\n") {
		t.Error("font-synthesis: none still stroked the text")
	}
	if !strings.Contains(page("font-style:italic"), "1 0 0.2493 -1 ") {
		t.Error("synthetic italic does not lean the text matrix")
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
