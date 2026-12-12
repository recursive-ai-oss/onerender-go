package onerender_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// LoadFont reports why a file cannot be used with a status a host can act on.
func ExampleLoadFont() {
	_, err := onerender.LoadFont([]byte("<!DOCTYPE html>"), onerender.FontLimits{})
	var fe *onerender.FontLoadError
	if errors.As(err, &fe) {
		fmt.Println(fe.Status)
	}
	_, err = onerender.LoadFont(nil, onerender.FontLimits{})
	if errors.As(err, &fe) {
		fmt.Println(fe.Status)
	}
	// Output:
	// unsupported-format
	// empty
}

// AnalyzeBidi gives the resolved levels and the display order of a line.
func ExampleAnalyzeBidi() {
	r := onerender.AnalyzeBidi([]rune("ab \u05d0\u05d1"), onerender.BaseDirectionAuto)
	fmt.Println(r.ParagraphLevel, r.Levels, r.Order)
	// Output:
	// 0 [0 0 0 1 1] [0 1 2 4 3]
}

// LineBreakOpportunities lists the code point positions where a line may end.
func ExampleLineBreakOpportunities() {
	fmt.Println(onerender.LineBreakOpportunities([]rune("one two-three")))
	// Output:
	// [4 8 13]
}

// Registered packages are added to a catalog in a fixed order.
func ExampleFonts_AddPackage() {
	var f onerender.Fonts
	n, err := f.AddPackage(onerender.FontPackage{Name: "empty"})
	fmt.Println(n, err)
	// Output:
	// 0 <nil>
}

// Rounding ascent, descent and line gap up to whole pixels gives the line
// heights of WebKit on iOS: a 16px line of Arial-metric text is 20px tall
// instead of 18px.
func ExampleFonts_SetRoundLineMetricsUp() {
	fonts := exampleFonts()
	doc, _ := onehtml.ParseBytes([]byte(`<body style="margin:0;font:16px Liberation Sans"><p id=p style="margin:0">Hamburg</p>`))
	height := func() float64 {
		page := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: fonts})
		_ = page.LoadDocument(doc)
		page.Layout()
		r, _ := page.BoundingClientRect(exampleNode(page, "p"))
		return r.H
	}
	fmt.Println(height())
	fonts.SetRoundLineMetricsUp(true)
	fmt.Println(height())
	// Output:
	// 18
	// 20
}
