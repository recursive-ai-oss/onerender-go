package onerender

import (
	"runtime"
	"strings"
	"testing"
)

// Flex and grid lay their items out more than once. The positioned boxes that
// wait for a containing block must not be listed again for every such pass of
// every level, or a few levels take gigabytes. The bytes allocated count the
// work: listing them again takes hundreds of megabytes here.
func TestPositionedBoxesUnderNestedFlexAndGrid(t *testing.T) {
	fonts := loadTestFonts(t)
	for _, c := range []struct {
		style  string
		levels int
	}{
		{"display:flex;flex-direction:column", 12},
		{"display:flex", 18},
		{"display:grid", 18},
	} {
		for _, pos := range []string{"absolute", "fixed"} {
			// The second form has a containing block of fixed boxes and
			// another of absolute ones between the root and the containers.
			for _, outer := range []string{"", `<div style="transform:scale(1)"><div style="position:relative">`} {
				for _, boxes := range []int{1, 40} {
					src := "<!DOCTYPE html><body>" + outer + strings.Repeat(`<div style="`+c.style+`">`, c.levels) +
						strings.Repeat(`<div style="position:`+pos+`">a</div>`, boxes) + strings.Repeat("</div>", c.levels)
					p := NewPage(Options{Width: 800, Height: 600, Fonts: fonts})
					if err := p.LoadDocument(parseHTML(t, src)); err != nil {
						t.Fatal(err)
					}
					var before, after runtime.MemStats
					runtime.ReadMemStats(&before)
					p.Layout()
					runtime.ReadMemStats(&after)
					if got := (after.TotalAlloc - before.TotalAlloc) >> 20; got > 40 {
						t.Fatalf("%s, %d levels, %d %s boxes, inside %q: layout allocated %d MB", c.style, c.levels, boxes, pos, outer, got)
					}
				}
			}
		}
	}
}
