package pdf_test

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

const headed = `<!doctype html><html lang="en"><head><title>Doc</title><style>body{margin:0;font:16px "Liberation Sans"}h1,h2,h3,h4{margin:0;font-size:16px}</style></head><body><h1>A</h1><h2>B</h2><h3>C</h3><h4>D</h4><h2>E</h2><h1>F</h1></body></html>`

func outlineTitles(items []*onepdf.OutlineItem) string {
	var sb strings.Builder
	for _, it := range items {
		sb.WriteString(it.Title)
		if len(it.Children) > 0 {
			sb.WriteString("(" + outlineTitles(it.Children) + ")")
		}
		sb.WriteByte(' ')
	}
	return strings.TrimSpace(sb.String())
}

func TestOutlineLevelsAndEntries(t *testing.T) {
	file := pdf.Options{Page: pdf.PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}}
	for _, c := range []struct {
		name string
		po   render.PDFOptions
		want string
	}{
		{"all", render.PDFOptions{File: file, Outline: true}, "A(B(C(D)) E) F"},
		{"levels 2 to 3", render.PDFOptions{File: file, Outline: true, OutlineOptions: render.OutlineOptions{MinLevel: 2, MaxLevel: 3}}, "B(C) E"},
		{"two entries", render.PDFOptions{File: file, Outline: true, OutlineOptions: render.OutlineOptions{MaxEntries: 2}}, "A(B)"},
		{"none without Outline", render.PDFOptions{File: file}, ""},
	} {
		d, _, _ := buildWith(t, headed, render.Options{}, c.po)
		if got := outlineTitles(d.Outline()); got != c.want {
			t.Errorf("%s: outline %q, want %q", c.name, got, c.want)
		}
	}
	_, _, err := render.PDFBytes(headed, "", render.Options{}, render.PDFOptions{File: file, Outline: true, OutlineOptions: render.OutlineOptions{MinLevel: 4, MaxLevel: 2}})
	if !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("min above max: %v", err)
	}
}
