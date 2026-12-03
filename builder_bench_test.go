package onerender

import (
	"fmt"
	"testing"
)

// uiBuilder builds the 1,000-node list UI of the retained-path benchmarks
// through the builder: a header and rows of label, value, swatch and note.
func uiBuilder(tb testing.TB, rows int) (*Builder, []BuildNode) {
	tb.Helper()
	b := NewBuilder(Options{Width: 800, Height: 600, Fonts: loadTestFonts(tb)})
	root, _ := b.AddRoot("html")
	b.SetProperty(root, "display", "block")
	body, _ := b.AddElement(root, "body")
	var bd Declaration
	bd.Set("display", "block")
	bd.Set("margin", "0")
	bd.Set("font", "14px/20px 'Liberation Sans'")
	b.SetDeclaration(body, bd)
	bar, _ := b.AddElement(body, "div")
	b.SetProperty(bar, "display", "block")
	b.SetProperty(bar, "height", "40px")
	b.SetProperty(bar, "background-color", "#223")
	cell := func(parent BuildNode, tag, text, width string) BuildNode {
		n, _ := b.AddElement(parent, tag)
		var d Declaration
		d.Set("display", "inline-block")
		d.Set("width", width)
		d.Set("height", "20px")
		b.SetDeclaration(n, d)
		if text != "" {
			b.AddText(n, text)
		}
		return n
	}
	list, _ := b.AddElement(body, "div")
	b.SetProperty(list, "display", "block")
	b.SetProperty(list, "padding", "8px")
	var rowNodes []BuildNode
	for i := 0; i < rows; i++ {
		row, _ := b.AddElement(list, "div")
		var d Declaration
		d.Set("display", "block")
		d.Set("padding", "4px 8px")
		d.Set("margin-bottom", "2px")
		d.Set("border", "1px solid #ccc")
		d.Set("height", "28px")
		b.SetDeclaration(row, d)
		var hot Declaration
		hot.Set("background-color", "#def")
		b.SetStateStyle(row, StateHover, hot)
		cell(row, "span", fmt.Sprintf("Item number %d", i), "200px")
		cell(row, "span", fmt.Sprintf("%d units", i*7%1000), "100px")
		cell(row, "i", "", "60px")
		cell(row, "span", "note", "100px")
		rowNodes = append(rowNodes, row)
	}
	return b, rowNodes
}

// BenchmarkBuilderBuildLayout builds a 1,000-node tree and lays it out.
func BenchmarkBuilderBuildLayout(b *testing.B) {
	bl, _ := uiBuilder(b, 125)
	if _, err := bl.Flush(); err != nil {
		b.Fatal(err)
	}
	if n := bl.Count(); n < 1000 {
		b.Fatalf("tree has %d nodes, want about 1000", n)
	}
	b.ReportAllocs()
	for b.Loop() {
		bl, _ := uiBuilder(b, 125)
		if _, err := bl.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBuilderStyleEdit changes one property of one row, flushes and
// paints: the interactive path of a built UI.
func BenchmarkBuilderStyleEdit(b *testing.B) {
	bl, rows := uiBuilder(b, 125)
	if _, err := bl.Flush(); err != nil {
		b.Fatal(err)
	}
	l := NewDisplayList()
	// the edit path must give what a fresh build of the same tree gives
	bl.SetProperty(rows[60], "height", "40px")
	bl.Flush()
	bl.Page().Paint(l, PaintOptions{})
	fresh := copyBuilder(b, bl, Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	fresh.Flush()
	if dumpGeometry(bl.Page()) != dumpGeometry(fresh.Page()) || dumpList(bl.Page()) != dumpList(fresh.Page()) {
		b.Fatal("incremental result differs from a fresh build")
	}
	b.ReportAllocs()
	flip := false
	for b.Loop() {
		h := "28px"
		if flip {
			h = "40px"
		}
		flip = !flip
		bl.SetProperty(rows[60], "height", h)
		if _, err := bl.Flush(); err != nil {
			b.Fatal(err)
		}
		if err := bl.Page().Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBuilderHoverEdit toggles a row's hover state: a restyle from a
// declared state style, then layout and paint.
func BenchmarkBuilderHoverEdit(b *testing.B) {
	bl, rows := uiBuilder(b, 125)
	if _, err := bl.Flush(); err != nil {
		b.Fatal(err)
	}
	l := NewDisplayList()
	b.ReportAllocs()
	on := false
	for b.Loop() {
		on = !on
		s := NodeStates(0)
		if on {
			s = StateHover
		}
		bl.SetStates(rows[60], s)
		if _, err := bl.Flush(); err != nil {
			b.Fatal(err)
		}
		if err := bl.Page().Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBuilderStyleEditFlush is BenchmarkBuilderStyleEdit without the
// paint: the cost of applying the edit and laying out what it touched.
func BenchmarkBuilderStyleEditFlush(b *testing.B) {
	bl, rows := uiBuilder(b, 125)
	if _, err := bl.Flush(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	flip := false
	for b.Loop() {
		h := "28px"
		if flip {
			h = "40px"
		}
		flip = !flip
		bl.SetProperty(rows[60], "height", h)
		if _, err := bl.Flush(); err != nil {
			b.Fatal(err)
		}
	}
}
