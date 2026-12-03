package onerender_test

import (
	"errors"
	"fmt"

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
