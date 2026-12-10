package pdf_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

// A glyph drawn from a COLR version 1 paint graph or a bitmap strike reaches
// the file as a picture, with its text kept as ActualText for extraction.
func TestColorGlyphsArePicturesWithText(t *testing.T) {
	for _, subset := range []string{"COLRv1", "CBDT"} {
		f := &onerender.Fonts{}
		for _, n := range []string{"LiberationSans-Regular.ttf", "NotoColorEmoji-" + subset + "-subset.ttf"} {
			d, err := os.ReadFile(filepath.Join("..", "testdata", "fonts", n))
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AddFace(d, onerender.FaceOptions{Family: map[bool]string{true: "Liberation Sans", false: "Emoji"}[n[0] == 'L']}); err != nil {
				t.Fatal(err)
			}
		}
		html := `<meta charset=utf-8><body style="margin:0;font:32px Emoji">a<span style="font-family:Emoji">😀</span>`
		b, res, err := render.PDFBytes(html, "", render.Options{Fonts: f}, render.PDFOptions{File: pdf.Options{Uncompressed: true}})
		if err != nil {
			t.Fatal(subset, err)
		}
		if !bytes.Contains(b, []byte("/Subtype /Image")) && !bytes.Contains(b, []byte("/Subtype/Image")) {
			t.Errorf("%s: no picture in the file (%d diagnostics)", subset, len(res.Diagnostics))
		}
		if !bytes.Contains(b, []byte("/ActualText <FEFFD83DDE00>")) {
			t.Errorf("%s: the emoji's text is not kept as ActualText", subset)
		}
	}
}
