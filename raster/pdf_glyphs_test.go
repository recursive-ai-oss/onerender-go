package raster_test

import (
	"bytes"
	"os"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

func pdfOf(t *testing.T, font []byte, css string) []byte {
	t.Helper()
	res := func(u string) ([]byte, bool) { return font, u == "/c.ttf" }
	out, _, err := render.PDFBytes(`<style>@font-face{font-family:C;src:url(/c.ttf)}`+css+`body{margin:0;font:60px C}</style><body><p style="margin:0">H</p>`, "",
		render.Options{Resources: res, Fonts: &onerender.Fonts{}},
		render.PDFOptions{File: pdf.Options{Uncompressed: true, Untagged: true}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The PDF holds the embedded font file's default design, so colour glyphs
// and variation instances are written as outlines: layers in their palette
// colours, the instance's own shapes.
func TestPDFDrawsColourLayersAndInstances(t *testing.T) {
	colour := colorFont(t)
	plain := pdfOf(t, colour, "p{font-palette:--none}")
	if !bytes.Contains(plain, []byte("1 0 0 rg")) || bytes.Contains(plain, []byte("TJ")) {
		t.Errorf("colour glyph: red fill %v, text operator %v", bytes.Contains(plain, []byte("1 0 0 rg")), bytes.Contains(plain, []byte("TJ")))
	}
	dark := pdfOf(t, colour, "p{font-palette:dark}")
	if !bytes.Contains(dark, []byte("0 1 0 rg")) || bytes.Contains(dark, []byte("1 0 0 rg")) {
		t.Error("font-palette: dark did not reach the PDF")
	}
	src, err := os.ReadFile("../defaultfonts/LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	inst := variableFont(t, src)
	w400 := pdfOf(t, inst, "p{font-weight:400}")
	w900 := pdfOf(t, inst, "p{font-weight:900}")
	if bytes.Equal(content(w400), content(w900)) {
		t.Error("weight 900 draws the same shapes as weight 400")
	}
	if bytes.Contains(content(w900), []byte("TJ")) {
		t.Error("a variation instance was written as text in the default design")
	}
	if !bytes.Contains(content(w900), []byte("/ActualText")) {
		t.Error("the outlines lost the run's text")
	}
}

// content returns the page content: the file between the first stream and the
// end of the last one (uncompressed).
func content(b []byte) []byte {
	i := bytes.Index(b, []byte("stream\n"))
	j := bytes.LastIndex(b, []byte("endstream"))
	if i < 0 || j < i {
		return b
	}
	return b[i:j]
}
