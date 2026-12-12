package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// containedPage is a page of many rows with one box of a fixed size, whose
// content an edit changes without changing the box.
func containedPage(tb testing.TB, rows int, boxStyle string) (*Page, NodeID) {
	tb.Helper()
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0">`)
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&sb, "<p>row %d</p>", i)
	}
	sb.WriteString(`<div id=box style="` + boxStyle + `"><p id=t>text</p></div>`)
	p := newTestPage(tb, sb.String(), 800, 600)
	p.Layout()
	return p, p.Tree().FirstChild(byID(tb, p, "t"))
}

func BenchmarkContainedEdit(b *testing.B) {
	for _, rows := range []int{1000, 20000} {
		b.Run(fmt.Sprint(rows), func(b *testing.B) {
			p, txt := containedPage(b, rows, "width:200px;height:60px;overflow:hidden")
			tr := p.Tree()
			texts := [2]string{"text", "other text"}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				i ^= 1
				tr.SetText(txt, texts[i])
				p.Layout()
			}
		})
	}
}

// An edit inside a fixed box is laid out on that box alone, and the page then
// stands as a layout of the whole page makes it: the same geometry, the same
// hit results, whether the box kept its scroll bars, grew a bar or not.
func TestContainedRelayoutEqualsFresh(t *testing.T) {
	styles := []string{
		"width:200px;height:60px;overflow:hidden",
		"width:200px;height:60px;overflow:auto",
		"width:200px;height:60px;contain:strict",
		"width:180px;height:50px;contain:layout;padding:4px;border:2px solid",
	}
	texts := []string{"text", "a much longer text that wraps over several lines inside a narrow box of two hundred pixels", "x", "y", "line\nbreak\nlines\nmany\nmore\nand\nmore\nand more\nlines\nhere", "z", "w"}
	for _, style := range styles {
		p, txt := containedPage(t, 300, style)
		tr := p.Tree()
		used := 0
		for i, s := range texts {
			tr.SetText(txt, s)
			p.Layout()
			used += p.contained
			p.contained = 0
			fresh, ftxt := containedPage(t, 300, style)
			fresh.Tree().SetText(ftxt, s)
			fresh.Layout()
			if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
				t.Fatalf("%s, step %d: contained relayout differs from a fresh layout\n%s", style, i, firstDiff(a, b))
			}
			if a, b := hitSignature(p, 800, 600), hitSignature(fresh, 800, 600); a != b {
				t.Fatalf("%s, step %d: hit results differ\n%s", style, i, firstDiff(a, b))
			}
		}
		if used == 0 {
			t.Errorf("%s: no edit was laid out as a contained relayout", style)
		}
	}
}

// A box that is not a fixed formatting context is not laid out by the
// contained relayout (a block that is not one is laid out alone by the
// outer-size relayout, which its own tests cover).
func TestContainedRelayoutNeedsAFixedFormattingContext(t *testing.T) {
	for _, style := range []string{"width:200px;overflow:hidden", "height:60px;overflow:hidden", "width:50%;height:60px;overflow:hidden"} {
		p, txt := containedPage(t, 50, style)
		p.Tree().SetText(txt, "changed")
		p.Layout()
		if p.contained != 0 {
			t.Errorf("%s: laid out as a contained relayout", style)
		}
	}
}
