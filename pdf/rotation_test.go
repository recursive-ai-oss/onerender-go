package pdf_test

import (
	"errors"
	"fmt"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/render"
)

// Options.Rotation is written as /Rotate on every page, paged or not, and
// only the multiples of 90 up to 270 are accepted (ISO 32000-1 7.7.3.3).
func TestPageRotation(t *testing.T) {
	for _, rot := range []int{0, 90, 180, 270} {
		d, _, res := buildWith(t, `<p>one</p><p style="break-before:page">two</p>`, render.Options{},
			render.PDFOptions{File: pdf.Options{Rotation: pdf.Rotation(rot), Page: pdf.PageSetup{Width: 480, Height: 288, Margin: [4]float64{48, 48, 48, 48}}}})
		if res.Pages != 2 {
			t.Fatalf("rotation %d: %d pages, want 2", rot, res.Pages)
		}
		for i := range res.Pages {
			p, _ := d.Page(i)
			if got := p.Rotate(); got != rot {
				t.Errorf("rotation %d: page %d has /Rotate %d", rot, i, got)
			}
		}
	}
	for _, bad := range []int{45, -90, 360, 91} {
		err := pdf.Options{Rotation: pdf.Rotation(bad)}.Validate()
		if !errors.Is(err, onerender.ErrInvalidArgument) {
			t.Errorf("rotation %d: Validate returned %v", bad, err)
		}
		if _, err := pdf.NewWriter(pdf.Options{Rotation: pdf.Rotation(bad)}); !errors.Is(err, onerender.ErrInvalidArgument) {
			t.Errorf("rotation %d: NewWriter returned %v", bad, err)
		}
	}
}

// Rotation turns every page when a viewer shows it; only quarter turns are
// accepted.
func ExampleOptions_rotation() {
	_, err := pdf.NewWriter(pdf.Options{Rotation: pdf.Rotate90})
	fmt.Println(err)
	_, err = pdf.NewWriter(pdf.Options{Rotation: pdf.Rotation(45)})
	fmt.Println(errors.Is(err, onerender.ErrInvalidArgument))
	// Output:
	// <nil>
	// true
}
