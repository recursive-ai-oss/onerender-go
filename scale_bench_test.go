package onerender

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
)

// The scale benchmarks measure application-size pages: a click into a long
// text control, a caret blink on a large page, and what a page costs per
// element to load.

// longLines returns n lines of text with a line break after each.
func longLines(n int) string {
	var sb strings.Builder
	for i := range n {
		fmt.Fprintf(&sb, "line %d of the long text control with some words\n", i)
	}
	return sb.String()
}

// scaleListHTML is a list of n rows, each holding a few elements, below a
// text field.
func scaleListHTML(n int) string {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><input id=f value="field"><ul style="margin:0;padding:0;list-style:none">`)
	for i := range n {
		fmt.Fprintf(&sb, `<li class=r><span>Row %d</span> <b>label</b> <i>detail text</i></li>`, i)
	}
	sb.WriteString(`</ul>`)
	return sb.String()
}

func scalePressRelease(p *Page, x, y float64, t *float64) {
	*t += 1000
	p.SetTime(*t)
	p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
	p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
}

func benchClickTextarea(b *testing.B, tag string, lines int) {
	var src string
	switch tag {
	case "textarea":
		src = `<body style="margin:0"><textarea id=t style="width:600px;height:300px">` + longLines(lines) + `</textarea>`
	case "input":
		src = `<body style="margin:0"><input id=t style="width:600px" value="` + strings.Repeat("long value with words ", lines/10+1) + `">`
	default:
		src = `<body style="margin:0"><div id=t contenteditable style="width:600px;height:300px;overflow:auto;white-space:pre">` + longLines(lines) + `</div>`
	}
	p := newTestPage(b, src, 800, 600)
	t := byID(b, p, "t")
	p.Focus(t, FocusOptions{})
	p.Layout()
	now := 0.0
	l := NewDisplayList()
	paintFrame(b, p, l)
	scalePressRelease(p, 20, 40, &now) // the first click leaves the field as a click finds it
	p.Layout()
	paintFrame(b, p, l)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		scalePressRelease(p, 20+float64(i%50), 40+float64(i%5)*20, &now)
		p.Layout()
		paintFrame(b, p, l)
	}
}

func BenchmarkClickTextarea(b *testing.B) {
	for _, tag := range []string{"textarea", "input", "editable"} {
		for _, n := range []int{500, 2000, 6000, 25000} {
			b.Run(fmt.Sprintf("%s/%d", tag, n), func(b *testing.B) { benchClickTextarea(b, tag, n) })
		}
	}
}

// BenchmarkFocusedBlink paints one caret blink frame with a field focused.
func BenchmarkFocusedBlink(b *testing.B) {
	for _, tag := range []string{"input", "editable"} {
		for _, n := range []int{500, 1000, 5000, 20000} {
			b.Run(fmt.Sprintf("%s/%d", tag, n), func(b *testing.B) { benchBlink(b, tag, n) })
		}
	}
}

func benchBlink(b *testing.B, tag string, n int) {
	src := scaleListHTML(n)
	if tag == "editable" {
		src = strings.Replace(src, `<input id=f value="field">`, `<div id=f contenteditable>field</div>`, 1)
	}
	p := newTestPage(b, src, 800, 600)
	p.Focus(byID(b, p, "f"), FocusOptions{})
	l := NewDisplayList()
	paintFrame(b, p, l)
	now := 0.0
	for range 4 {
		now += 500
		p.SetTime(now)
		paintFrame(b, p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		now += 500
		p.SetTime(now)
		p.Layout()
		paintFrame(b, p, l)
	}
}

// BenchmarkLoadLayout loads and lays out pages of many elements and reports
// the retained heap per element.
func BenchmarkLoadLayout(b *testing.B) {
	paras := func(n int) string {
		var sb strings.Builder
		for i := range n {
			fmt.Fprintf(&sb, "<p>Paragraph %d with some words in it that make a line or two of text.</p>", i)
		}
		return "<body>" + sb.String()
	}
	cases := []struct {
		name string
		src  string
		n    int
	}{
		{"rows1k", scaleListHTML(1000), 1000},
		{"rows5k", scaleListHTML(5000), 5000},
		{"rows20k", scaleListHTML(20000), 20000},
		{"paras8k", paras(8000), 8000},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			fonts := loadTestFonts(b)
			doc := parseHTML(b, c.src)
			b.ReportAllocs()
			var keep *Page
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			for b.Loop() {
				p := NewPage(Options{Width: 800, Height: 600, Fonts: fonts})
				if err := p.LoadDocument(doc); err != nil {
					b.Fatal(err)
				}
				p.Layout()
				l := NewDisplayList()
				paintFrame(b, p, l)
				keep = p
			}
			runtime.GC()
			runtime.ReadMemStats(&after)
			b.ReportMetric(float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/float64(c.n), "heapB/row")
			if f := os.Getenv("ONERENDER_BENCH_HEAP"); f != "" {
				// the heap with the page still held, for finding what a row costs
				if w, err := os.Create(f); err == nil {
					pprof.Lookup("heap").WriteTo(w, 0)
					w.Close()
				}
			}
			runtime.KeepAlive(keep)
		})
	}
}
