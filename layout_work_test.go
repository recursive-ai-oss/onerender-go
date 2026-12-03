package onerender

import (
	"strings"
	"testing"
)

// nestedWorkHTML returns depth nested containers, each opened with open and
// holding a fixed-height leaf and the next container.
func nestedWorkHTML(depth int, open string) string {
	var sb strings.Builder
	sb.WriteString("<!doctype html><body style='margin:0'>")
	for i := 0; i < depth; i++ {
		sb.WriteString(open)
		sb.WriteString(`<div style="height:5px">x</div>`)
	}
	sb.WriteString(`<span>leaf</span>`)
	sb.WriteString(strings.Repeat("</div>", depth))
	return sb.String()
}

// TestNestedMeasureWork checks that nesting flex, grid and block containers
// does not multiply the layout work at every level: a flex or grid item is
// measured and then placed, and the second layout must come from the first.
func TestNestedMeasureWork(t *testing.T) {
	const depth = 30
	for _, tc := range []struct{ name, open string }{
		{"flex-column", `<div style="display:flex;flex-direction:column">`},
		{"flex-row", `<div style="display:flex">`},
		{"flex-column-height", `<div style="display:flex;flex-direction:column;height:400px">`},
		{"flex-column-start", `<div style="display:flex;flex-direction:column;align-items:flex-start">`},
		{"flex-column-percent", `<div style="display:flex;flex-direction:column;width:90%">`},
		{"grid", `<div style="display:grid">`},
		{"grid-columns", `<div style="display:grid;grid-template-columns:1fr 2fr">`},
		{"grid-rows", `<div style="display:grid;grid-template-rows:auto 1fr">`},
		{"block", `<div>`},
		{"inline-block", `<div style="display:inline-block">`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPage(t, nestedWorkHTML(depth, tc.open), 800, 600)
			boxes := depth*3 + 4
			// Each level may lay out a bounded number of times, and a level
			// is reached from every level above it at most a few times.
			if limit := 60 * boxes; p.work > limit {
				t.Errorf("%d nested %s containers took %d box layouts, want at most %d", depth, tc.name, p.work, limit)
			}
		})
	}
}

// BenchmarkNestedMeasure lays out deeply nested containers from scratch.
func BenchmarkNestedMeasure(b *testing.B) {
	for _, tc := range []struct{ name, open string }{
		{"flex-column-height", `<div style="display:flex;flex-direction:column;height:400px">`},
		{"grid", `<div style="display:grid">`},
		{"block", `<div>`},
	} {
		doc := nestedWorkHTML(30, tc.open)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			var work int
			for b.Loop() {
				p := newTestPage(b, doc, 800, 600)
				work = p.work
			}
			b.ReportMetric(float64(work), "layouts")
		})
	}
}
