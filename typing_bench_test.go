package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// The typing benchmarks measure one typed character in application-size
// editable content: restyle, relayout, selection update and the display
// list update that follows.

// typingLines returns n hard lines of ordinary text.
func typingLines(n int) string {
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "line %d of the long text control with some words\n", i)
	}
	return sb.String()
}

// typingPage loads a page around one editing host, puts the caret in the
// middle of its content (offset into a control's value, or the middle
// paragraph of an editable host) and lays out and paints it once.
func typingPage(tb *testing.B, src string, at int) (*Page, *DisplayList) {
	p := newTestPage(tb, src, 800, 600)
	h := byID(tb, p, "t")
	p.Focus(h, FocusOptions{FromKeyboard: true})
	p.Layout()
	if at >= 0 {
		p.SetSelectionRange(h, at, at, false)
	} else {
		n := p.Tree().FirstChild(h)
		for range -at {
			n = p.Tree().NextSibling(n)
		}
		t := p.Tree().FirstChild(n)
		p.SetSelection(TextPosition{Node: t, Offset: 5}, TextPosition{Node: t, Offset: 5})
	}
	l := NewDisplayList()
	paintFrame(tb, p, l)
	p.KeyDown(KeyInput{Key: "x"})
	p.Layout()
	paintFrame(tb, p, l)
	return p, l
}

func benchTyping(b *testing.B, src string, down int, paint bool) {
	p, l := typingPage(b, src, down)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		if i%64 == 0 {
			p.KeyDown(KeyInput{Key: "Backspace"})
		} else {
			p.KeyDown(KeyInput{Key: "x"})
		}
		p.Layout()
		if paint {
			paintFrame(b, p, l)
		}
	}
}

// BenchmarkTypeLongTextarea types in a textarea of 3,000 and 15,000 hard lines
// under each preformatted white-space value.
func BenchmarkTypeLongTextarea(b *testing.B) {
	for _, ws := range []string{"pre", "pre-wrap", "pre-line", "break-spaces"} {
		for _, n := range []int{3000, 15000} {
			for _, paint := range []bool{false, true} {
				name := fmt.Sprintf("%s/%d/layout", ws, n)
				if paint {
					name = fmt.Sprintf("%s/%d/paint", ws, n)
				}
				b.Run(name, func(b *testing.B) {
					src := fmt.Sprintf(`<body style="margin:0"><textarea id=t style="width:600px;height:300px;white-space:%s">%s</textarea>`, ws, typingLines(n))
					benchTyping(b, src, n/2*50, paint)
				})
			}
		}
	}
}

// BenchmarkTypeLongInput types in an input holding 20,000 characters.
func BenchmarkTypeLongInput(b *testing.B) {
	src := `<body style="margin:0"><input id=t style="width:600px" value="` + strings.Repeat("long value with words ", 910) + `">`
	benchTyping(b, src, 10000, false)
}

// BenchmarkTypeEditableParagraphs types in a contenteditable host of 8,000
// paragraphs.
func BenchmarkTypeEditableParagraphs(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><div id=t contenteditable style="width:600px">`)
	for i := range 8000 {
		fmt.Fprintf(&sb, "<p>paragraph %d of text with a few words to type in</p>", i)
	}
	sb.WriteString(`</div>`)
	for _, paint := range []bool{false, true} {
		name := "layout"
		if paint {
			name = "paint"
		}
		b.Run(name, func(b *testing.B) { benchTyping(b, sb.String(), -4000, paint) })
	}
}
