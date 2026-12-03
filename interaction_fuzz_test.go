package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

const fuzzDoc = `<!doctype html><style>.h:hover{padding:6px}.s{overflow:auto;height:80px;width:160px}</style>
<body style="margin:4px"><div id=a class="s h"><p style="height:300px;width:400px">text</p><button>b</button></div>
<form><input value=ab><textarea>t</textarea><select><option>x<option>y</select><input type=range></form>
<a href="#a" style="cursor:grab">link</a><div style="height:900px"></div>`

var fuzzKeys = []string{"ArrowDown", "ArrowUp", "PageDown", "Home", "End", "Tab", "Enter", " ", "a", "Backspace", "Escape"}
var fuzzHTML = []string{"<b>x</b>", "<div class=s>y</div>", "<input>", "", "<p style=height:2000px>z</p>"}

// playFuzz plays the bytes as steps (input, scrolling, resizing, queries and
// document edits) against a page and returns a summary that two plays of the
// same bytes must share.
func playFuzz(tb testing.TB, data []byte) string {
	doc := parseHTML(tb, fuzzDoc)
	p := NewPage(Options{Width: 320, Height: 240, Fonts: loadTestFonts(tb)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	var log strings.Builder
	p.SetEventObserver(func(e *Event) { fmt.Fprintf(&log, "%s>%d ", e.Type, e.Target) })
	next := func() float64 {
		if len(data) == 0 {
			return 0
		}
		b := data[0]
		data = data[1:]
		return float64(b)
	}
	for steps := 0; len(data) > 0 && steps < 200; steps++ {
		op := int(next()) % 14
		x, y := next()*1.5-20, next()*1.5-20
		switch op {
		case 0, 1, 2:
			p.Pointer(PointerInput{Action: []PointerAction{PointerMove, PointerDown, PointerUp}[op], X: x, Y: y, Button: int(next()) % 3})
		case 3:
			p.Wheel(WheelInput{X: x, Y: y, DX: next() - 100, DY: next() - 100, Mode: WheelMode(int(next()) % 3), Modifiers: Modifiers(next()) % 16})
		case 4:
			k := fuzzKeys[int(next())%len(fuzzKeys)]
			p.KeyDown(KeyInput{Key: k, Code: k, Modifiers: Modifiers(next()) % 16})
			p.KeyUp(KeyInput{Key: k, Code: k})
		case 5:
			p.Frame()
		case 6:
			p.Resize(next()*4, next()*4, 1+float64(int(next())%3))
		case 7:
			p.SetInputOptions(InputOptions{LineScrollPixels: next() - 50, PageScrollFraction: next()/100 - 0.5, WrapTabNavigation: next() > 128})
		case 8, 9:
			t := p.Tree()
			id := NodeID(int(next()) % (t.Len() + 1))
			if t.valid(id) {
				if op == 8 {
					p.ScrollIntoView(id)
				} else {
					p.ElementMetrics(id)
					p.BoundingClientRect(id)
				}
			}
		case 10:
			c, ok := p.CursorAt(x, y)
			fmt.Fprintf(&log, "cur %s %v ", c.Kind, ok)
		case 11, 12, 13:
			ed := doc.Edit()
			var els []onehtml.Node
			for n := range doc.DocumentElement().Descendants() {
				if n.Kind() == onehtml.ElementNode && !n.Is("html") && !n.Is("head") && !n.Is("style") {
					els = append(els, n)
				}
			}
			if len(els) == 0 {
				ed.Discard()
				continue
			}
			n := els[int(next())%len(els)]
			var err error
			switch op {
			case 11:
				err = ed.SetAttribute(n, "class", []string{"s h", "h", "", "s"}[int(next())%4])
			case 12:
				err = ed.AppendHTML(n, fuzzHTML[int(next())%len(fuzzHTML)])
			default:
				if n.Is("body") {
					err = ed.SetAttribute(n, "style", fmt.Sprintf("margin:%dpx", int(next())%30))
				} else {
					err = ed.Remove(n)
				}
			}
			if err != nil || !ed.HasPending() {
				ed.Discard()
				continue
			}
			cs := ed.Commit()
			doc = cs.New
			if _, err := p.Update(doc, cs); err != nil {
				tb.Fatalf("Update: %v", err)
			}
		}
		p.Layout()
		w, h := p.Viewport()
		if w <= 0 || h <= 0 || math.IsNaN(w) || math.IsNaN(h) {
			tb.Fatalf("viewport %v x %v", w, h)
		}
		sx, sy := p.ScrollOffset(p.Tree().Root())
		if sx < 0 || sy < 0 || math.IsNaN(sx) || math.IsNaN(sy) {
			tb.Fatalf("scroll offset %v, %v", sx, sy)
		}
	}
	return dumpGeometry(p) + log.String()
}

// FuzzInputSteps plays random input, scroll, resize, query and edit steps:
// nothing panics, offsets stay in range and a second play gives the same
// geometry and event stream.
func FuzzInputSteps(f *testing.F) {
	f.Add([]byte{0, 40, 40, 0, 1, 40, 40, 0, 2, 40, 40, 0, 3, 50, 50, 20, 130, 0, 0})
	f.Add([]byte{4, 0, 0, 5, 0, 4, 0, 0, 5, 5, 0, 0, 11, 3, 1, 12, 5, 2, 13, 9, 6, 0, 0, 6, 80, 80, 1})
	f.Add([]byte{6, 1, 1, 200, 200, 1, 7, 0, 0, 3, 200, 9, 3, 120, 8, 4, 0, 0, 1, 3, 8, 9, 20, 10, 5, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 2000 {
			data = data[:2000]
		}
		if a, b := playFuzz(t, data), playFuzz(t, data); a != b {
			t.Fatal("two plays of the same steps differ")
		}
	})
}
