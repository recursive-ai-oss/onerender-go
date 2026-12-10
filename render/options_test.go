package render_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/onepdf"
	pdftext "recursiveai.org/go/onepdf/text"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

func pdfText(t *testing.T, html string, o render.Options) string {
	t.Helper()
	b, _, err := render.PDFBytes(html, "", o, render.PDFOptions{})
	if err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := pdftext.Page(pg)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(tx.Text())
}

// A caller holding bytes in another encoding names it; the label is certain,
// as a transport charset is.
func TestCharsetReadsTheCallersEncoding(t *testing.T) {
	const html = "<p>caf\xe9 na\xefve"
	if got := pdfText(t, html, render.Options{Charset: "windows-1252"}); got != "café naïve" {
		t.Errorf("windows-1252: %q", got)
	}
	if got := pdfText(t, html, render.Options{}); strings.Contains(got, "café") {
		t.Errorf("default UTF-8 read the bytes as windows-1252: %q", got)
	}
}

// The language option stands in for a Content-Language header: it applies
// where the root has no lang attribute and never replaces one.
func TestLanguageOptionDecidesLangMatching(t *testing.T) {
	const css = `html,body{margin:0}p{margin:0}p:lang(fr){width:40px;height:40px;background:#f00}`
	red := func(html string, o render.Options) bool {
		o.Width, o.Height = 100, 100
		img, err := render.HTML(html, css, o)
		if err != nil {
			t.Fatal(err)
		}
		c := img.NRGBAAt(10, 10)
		return c.R == 255 && c.G == 0 && c.B == 0
	}
	if !red("<p>x", render.Options{Language: "fr"}) {
		t.Error("Language did not reach :lang()")
	}
	if red("<p>x", render.Options{}) {
		t.Error("no language matched :lang(fr)")
	}
	if red(`<html lang=en><p>x`, render.Options{Language: "fr"}) {
		t.Error("Language replaced the root's lang attribute")
	}
}

// A render cancelled while its resources load stops asking the resolver.
func TestCancelWhileResourcesLoad(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	asked := 0
	o := render.Options{Resources: func(url string) ([]byte, bool) {
		asked++
		if asked == 2 {
			cancel()
		}
		return []byte(`p{color:red}`), true
	}}
	var html strings.Builder
	for i := 0; i < 50; i++ {
		html.WriteString(`<link rel=stylesheet href="/s` + string(rune('a'+i%26)) + string(rune('a'+i/26)) + `.css">`)
	}
	html.WriteString("<p>x")
	o.BaseURL = "http://h/"
	_, err := render.HTMLContext(ctx, html.String(), "", o)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v, want context.Canceled", err)
	}
	if asked != 2 {
		t.Errorf("the resolver was asked %d times; want it left alone after the cancel at the second", asked)
	}
}

// Pages ends on the last page it may make and says so.
func TestPagesReportsTruncation(t *testing.T) {
	var got []onerender.Diagnostic
	o := render.Options{Diagnose: func(d onerender.Diagnostic) { got = append(got, d) }}
	html := strings.Repeat(`<div style="height:100px;break-after:page">x</div>`, 6)
	imgs, err := render.Pages(html, "", o, onerender.PagedOptions{Width: 100, Height: 100, MaxPages: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 3 {
		t.Fatalf("%d pages", len(imgs))
	}
	n := 0
	for _, d := range got {
		if d.Kind == onerender.DiagLimitExceeded && strings.Contains(d.Message, "3 pages") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want one page-limit diagnostic, got %v", got)
	}
	got = nil
	if _, err := render.Pages(html, "", o, onerender.PagedOptions{Width: 100, Height: 100}); err != nil || len(got) != 0 {
		t.Errorf("a complete document reported %v (%v)", got, err)
	}
}
