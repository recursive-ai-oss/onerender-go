package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// The outer-size benchmarks measure edits that change the size of the box
// they happen in, on pages of 8,000 paragraphs: the cost should follow what
// the box covers, not the page.

func paragraphsHTML(n int) string {
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "<p>paragraph %d of text with a few words in it</p>", i)
	}
	return sb.String()
}

// BenchmarkTextareaLineBreakLarge types a line break and takes it back in a
// text area of a fixed size, between paragraphs.
func BenchmarkTextareaLineBreakLarge(b *testing.B) {
	for _, paint := range []bool{false, true} {
		name := "layout"
		if paint {
			name = "paint"
		}
		b.Run(name, func(b *testing.B) {
			src := `<!doctype html><body style="margin:0">` + paragraphsHTML(4000) +
				`<textarea id=t style="width:400px;height:120px">first line
second line</textarea>` + paragraphsHTML(4000)
			p := newTestPage(b, src, 800, 600)
			h := byID(b, p, "t")
			p.Focus(h, FocusOptions{FromKeyboard: true})
			p.Layout()
			p.SetSelectionRange(h, 5, 5, false)
			l := NewDisplayList()
			paintFrame(b, p, l)
			step := func(i int) {
				if i%2 == 0 {
					p.KeyDown(KeyInput{Key: "Enter"})
				} else {
					p.KeyDown(KeyInput{Key: "Backspace"})
				}
				p.Layout()
				if paint {
					paintFrame(b, p, l)
				}
			}
			for i := range 4 {
				step(i)
			}
			b.ReportAllocs()
			i := 0
			fp, c0 := p.fullPaints, p.contained
			for b.Loop() {
				i++
				step(i)
			}
			b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
			b.ReportMetric(float64(p.contained-c0)/float64(max(i, 1)), "contained/op")
		})
	}
}

// BenchmarkFirstCharacterIntoEmptyField types a character into an empty
// block-level editing host, which then has a line height it did not have.
func BenchmarkFirstCharacterIntoEmptyField(b *testing.B) {
	for _, mode := range []string{"layout", "paint", "hit"} {
		name, paint := mode, mode != "layout"
		b.Run(name, func(b *testing.B) {
			src := `<!doctype html><body style="margin:0">` + paragraphsHTML(4000) +
				`<div id=t contenteditable style="width:400px"></div>` + paragraphsHTML(4000)
			p := newTestPage(b, src, 800, 600)
			h := byID(b, p, "t")
			p.Focus(h, FocusOptions{FromKeyboard: true})
			p.Layout()
			l := NewDisplayList()
			paintFrame(b, p, l)
			step := func(i int) {
				if i%2 == 0 {
					p.KeyDown(KeyInput{Key: "x"})
				} else {
					p.KeyDown(KeyInput{Key: "Backspace"})
				}
				p.Layout()
				if paint {
					paintFrame(b, p, l)
				}
				if mode == "hit" {
					p.ElementFromPoint(100, 100) // the hit items after the edit
				}
			}
			for i := range 4 {
				step(i)
			}
			p.Layout()
			if c := p.Tree().FirstChild(h); c != NoNode && p.Tree().Text(c) != "" {
				b.Fatal("the field is not empty again")
			}
			b.ReportAllocs()
			i := 0
			fp, c0 := p.fullPaints, p.contained
			for b.Loop() {
				i++
				step(i)
			}
			b.ReportMetric(float64(p.fullPaints-fp)/float64(max(i, 1)), "fullpaints/op")
			b.ReportMetric(float64(p.contained-c0)/float64(max(i, 1)), "contained/op")
		})
	}
}

// BenchmarkAnimatedWidthInContainer sets the width of a box inside a
// container of a fixed size, with paragraphs on both sides of the container.
func BenchmarkAnimatedWidthInContainer(b *testing.B) {
	for _, sized := range []bool{true, false} {
		name := "sized"
		if !sized {
			name = "auto"
		}
		b.Run(name, func(b *testing.B) {
			box := `<div style="width:400px;height:200px;overflow:hidden">`
			if !sized {
				box = `<div style="width:400px">`
			}
			src := `<!doctype html><body style="margin:0">` + paragraphsHTML(4000) + box +
				`<div id=a style="width:100px;background:red"><p>animated box with some text that wraps</p></div></div>` + paragraphsHTML(4000)
			p := newTestPage(b, src, 800, 600)
			a := byID(b, p, "a")
			tr := p.Tree()
			p.Layout()
			l := NewDisplayList()
			paintFrame(b, p, l)
			base := *tr.Style(a)
			styles := [2]Style{base, base}
			styles[1].Width = PxLength(180)
			step := func(i int) {
				tr.SetStyle(a, &styles[i&1])
				p.Layout()
				paintFrame(b, p, l)
			}
			for i := range 4 {
				step(i)
			}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				i++
				step(i)
			}
		})
	}
}
