package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/onehtml/encoding"
)

// newSuite makes a small checkout with the given files; fonts/Ahem.ttf is a
// stand-in font copied from the library's default fonts.
func newSuite(t *testing.T, files map[string]string) *renderer {
	t.Helper()
	root := t.TempDir()
	font, err := os.ReadFile("../../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	files["fonts/Ahem.ttf"] = string(font)
	for name, body := range files {
		f := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := newRenderer(config{wpt: root, out: t.TempDir(), timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func readPNG(t *testing.T, file string) (w, h int, at func(x, y int) [3]uint8) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	bd := img.Bounds()
	return bd.Dx(), bd.Dy(), func(x, y int) [3]uint8 {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	}
}

func TestSubSubstitution(t *testing.T) {
	r := newSuite(t, map[string]string{
		"t/a.sub.html": `<!DOCTYPE html><style>body{margin:0}</style><div style="height:20px;width:calc({{ports[http][0]}}px / 40);background:rgb(0,0,255)"></div>`,
	})
	if !r.draw("t/a.sub.html", false) {
		t.Fatal(readFile(r.base("t/a.sub.html.err")))
	}
	w, h, at := readPNG(t, r.base("t/a.sub.html.png"))
	if w != 800 || h != 600 {
		t.Fatalf("size %dx%d", w, h)
	}
	if got := at(100, 10); got != [3]uint8{0, 0, 255} {
		t.Errorf("pixel = %v, want blue", got)
	}
	if got := at(300, 10); got != [3]uint8{255, 255, 255} {
		t.Errorf("pixel right of 200 px = %v, want white (the port was not substituted)", got)
	}
}

func readFile(f string) string { b, _ := os.ReadFile(f); return string(b) }

func TestSubstituteVariables(t *testing.T) {
	got := string(substitute([]byte("{{host}}|{{hosts[alt][]}}|{{hosts[alt][www]}}|{{domains[www]}}|{{ports[https][0]}}|{{location[pathname]}}|{{nope}}"), "/p/q.html", ""))
	want := "document.invalid|localhost|www.localhost|www.document.invalid|8000|/p/q.html|"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHeadersCharset(t *testing.T) {
	// The header says UTF-8; the <meta> in the bytes says Latin-1 and must lose.
	src := "<meta charset=iso-8859-1><p>\u00e9"
	r := newSuite(t, map[string]string{
		"t/h.html":         src,
		"t/h.html.headers": "Content-Type: text/html; charset=utf-8\n",
	})
	data, h, ok := r.env.serve("/t/h.html", "")
	if !ok {
		t.Fatal("not served")
	}
	text, _ := decodeDocument(data, h, false)
	if !strings.Contains(text, "<p>\u00e9") || strings.Contains(text, "\u00c3") {
		t.Errorf("document decoded as %q", text)
	}
	// Without the header the <meta> decides.
	text, _ = decodeDocument(data, nil, false)
	if !strings.Contains(text, "\u00c3\u00a9") {
		t.Errorf("meta charset ignored: %q", text)
	}
	// Content-Language becomes the pragma.
	text, _ = decodeDocument([]byte("<html><head><title>x</title>"), headers{"content-language": "fr"}, false)
	if !strings.Contains(text, `http-equiv="content-language" content="fr"`) {
		t.Errorf("no language pragma: %q", text)
	}
}

func TestSheetCharset(t *testing.T) {
	latin := []byte("a{content:\"\xe9\"}")
	got := sheetBytes(latin, headers{"content-type": "text/css; charset=iso-8859-1"}, encoding.UTF8)
	if !bytes.Equal(got, append([]byte{0xEF, 0xBB, 0xBF}, "a{content:\"\u00e9\"}"...)) {
		t.Errorf("header charset: %q", got)
	}
	if got := sheetBytes(latin, headers{"content-type": "text/css; charset=bogus"}, encoding.UTF8); !bytes.Equal(got, latin) {
		t.Errorf("bogus charset changed the sheet: %q", got)
	}
	if got := sheetBytes([]byte("@charset \"x\";"), nil, encoding.Windows1252); string(got) != "@charset \"x\";" {
		t.Errorf("@charset rule overridden: %q", got)
	}
}

func TestPrintPages(t *testing.T) {
	page := func(n string) string {
		return `<!DOCTYPE html><link rel=match href="x-print-ref.html"><style>div{height:100px;background:rgb(255,0,0);break-after:page}</style>` + n
	}
	r := newSuite(t, map[string]string{
		"t/x-print.html":     page(`<div></div><div></div><div></div>`),
		"t/x-print-ref.html": `<!DOCTYPE html><p>ref`,
		"t/y.html":           `<!DOCTYPE html><p>screen`,
	})
	set := printDocuments(r.wpt, []string{"t/x-print.html", "t/y.html"})
	if !set["t/x-print.html"] || !set["t/x-print-ref.html"] || set["t/y.html"] {
		t.Fatalf("print set = %v", set)
	}
	if !r.draw("t/x-print.html", true) {
		t.Fatal(readFile(r.base("t/x-print.html.err")))
	}
	if exists(r.base("t/x-print.html.png")) {
		t.Error("a print test must not leave a single image")
	}
	for _, n := range []string{"p1", "p2", "p3"} {
		w, h, at := readPNG(t, r.base("t/x-print.html."+n+".png"))
		if w != 480 || h != 288 {
			t.Fatalf("%s is %dx%d", n, w, h)
		}
		if at(100, 60) != [3]uint8{255, 0, 0} || at(100, 20) != [3]uint8{255, 255, 255} {
			t.Errorf("%s: content is not inside the 48 px margin (%v above, %v inside)", n, at(100, 20), at(100, 60))
		}
	}
	// A reference that print tests use is also drawn as a screen page, since
	// screen tests match against it too; a print test itself is not.
	if !r.draw("t/x-print-ref.html", true) {
		t.Fatal(readFile(r.base("t/x-print-ref.html.err")))
	}
	if !exists(r.base("t/x-print-ref.html.png")) || !exists(r.base("t/x-print-ref.html.p1.png")) {
		t.Error("a shared reference needs both its screen image and its pages")
	}
	if r.done("t/x-print-ref.html", true) != true || r.done("t/y.html", false) {
		t.Error("done() disagrees with what was drawn")
	}
	if exists(r.base("t/x-print.html.p4.png")) {
		t.Error("too many pages")
	}
	if !r.done("t/x-print.html", true) {
		t.Error("a drawn print test is not reported done")
	}
}

func TestIsPrintTest(t *testing.T) {
	for p, want := range map[string]bool{
		"css/a/bar-print.html": true, "css/a/bar-print.tentative.html": true, "css/a/bar-print-001.html": false,
		"css/print/foo.html": true, "css/a/foo.html": false, "css/a/foo-print.xht": true,
	} {
		if got := isPrintTest(p); got != want {
			t.Errorf("isPrintTest(%q) = %v", p, got)
		}
	}
}

func TestXHTML(t *testing.T) {
	got := xhtmlToHTML(`<?xml version="1.0"?><html><style><![CDATA[a > b {x:y}]]></style><div/><br/><p><![CDATA[a<b]]></p></html>`)
	want := `<!DOCTYPE html><html><style>a > b {x:y}</style><div></div><br/><p>a&lt;b</p></html>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestErrFile(t *testing.T) {
	r := newSuite(t, map[string]string{})
	if r.draw("t/missing.html", false) {
		t.Fatal("a missing file drew")
	}
	if got := readFile(r.base("t/missing.html.err")); !strings.Contains(got, "not found") {
		t.Errorf("err = %q", got)
	}
}

func TestSubresourceEscape(t *testing.T) {
	r := newSuite(t, map[string]string{})
	if _, _, ok := r.env.serve("/../../etc/passwd", ""); ok {
		t.Error("served a file outside the checkout")
	}
}

func TestExtraFontsAreSystemFontsByFamilyName(t *testing.T) {
	font, err := os.ReadFile("../../defaultfonts/Carlito-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	// The file name says nothing; the name table names the family.
	r := newSuite(t, map[string]string{"fonts/CSSTest/unrelated.TTF": string(font)})
	r.config.extraFonts = false
	r2, err := newRenderer(config{wpt: r.wpt, out: r.out, extraFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := (sysFonts{r2}).Family("Carlito"); len(got) != 1 {
		t.Errorf("Carlito: %d files", len(got))
	}
	if got := (sysFonts{r}).Family("Carlito"); got != nil {
		t.Errorf("installed with -extra-fonts=false: %d files", len(got))
	}
	if got := (sysFonts{r2}).Family("AHEM"); len(got) != 1 {
		t.Errorf("Ahem: %d files", len(got))
	}
}

func TestAboutBlankIsAnEmptyPage(t *testing.T) {
	r := newSuite(t, map[string]string{"common/blank.html": "<!doctype html>"})
	for _, p := range []string{"about:blank", "common/blank.html"} {
		if !r.draw(p, false) {
			t.Fatal(readFile(r.base(p + ".err")))
		}
		w, h, at := readPNG(t, r.base(p+".png"))
		if w != 800 || h != 600 || at(400, 300) != [3]uint8{255, 255, 255} {
			t.Errorf("%s: %dx%d, centre %v", p, w, h, at(400, 300))
		}
	}
}

func TestXHTMLIsNoQuirksAndXMLLangIsLang(t *testing.T) {
	got := xhtmlToHTML(`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "x.dtd"><html><div xml:lang="es">a</div><p lang="fr" xml:lang="de">b</p></html>`)
	want := `<!DOCTYPE html><html><div xml:lang="es" lang="es">a</div><p lang="fr" xml:lang="de">b</p></html>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := xhtmlToHTML(`<html/>`); !strings.HasPrefix(got, "<!DOCTYPE html>") {
		t.Errorf("no doctype added: %s", got)
	}
}

func TestLinkCharsetIsTheSheetEnvironment(t *testing.T) {
	sjis, _ := encoding.Lookup("shift_jis")
	m := linkCharsetMap(`<link rel="stylesheet" href="support/a.css" charset="shift-JIS" /><link rel=stylesheet href=/b.css charset=bogus><link rel=help href=c.css charset=utf-8>`, "/t")
	if len(m) != 1 || m["/t/support/a.css"] != sjis {
		t.Errorf("map = %v", m)
	}
	// Shift_JIS bytes of a class name decode with the link's encoding.
	got := sheetBytes([]byte("div.\x95\xbd\x98\x61{color:green}"), nil, sjis)
	if !bytes.Contains(got, []byte("div.\u5e73\u548c{")) {
		t.Errorf("sheet decoded as %q", got)
	}
}

func TestXHTMLStyleEntitiesAndPreLineBreak(t *testing.T) {
	got := xhtmlToHTML("<html><style>body &gt; div{x:y}</style><pre>\nabc</pre><p>a&gt;b</p></html>")
	want := "<!DOCTYPE html><html><style>body > div{x:y}</style><pre>\n\nabc</pre><p>a&gt;b</p></html>"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestXHTMLStyleCommentIsNotCSSText(t *testing.T) {
	got := xhtmlToHTML("<html><style>a{x:y}<!-- c { d: e } -->b{x:y}</style><!-- kept --><p/></html>")
	want := "<!DOCTYPE html><html><style>a{x:y}b{x:y}</style><!-- kept --><p></p></html>"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
