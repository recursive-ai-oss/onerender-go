package onerender

import (
	"fmt"
	"strings"
	"testing"
)

func animGrid(n int, keyframes, extra string) string {
	var b strings.Builder
	b.WriteString("<style>body{margin:0}" + keyframes + ".b{position:absolute;width:20px;height:20px;background:#468;" + extra + "}</style>")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `<div class=b style="left:%dpx;top:%dpx"></div>`, (i%40)*24, (i/40)*24)
	}
	return b.String()
}

// A frame of 1,000 elements moving by transform and opacity: the clock moves
// and the list is patched, with no layout.
func BenchmarkAnimationCompositorFrame1000(b *testing.B) {
	src := animGrid(1000, "@keyframes m{from{transform:translateX(0) rotate(0deg);opacity:.3}to{transform:translateX(30px) rotate(90deg);opacity:.9}}", "animation:m 100000s linear")
	p := newTestPage(b, src, 1000, 700)
	l := paintList(b, p)
	p.SetTime(5)
	if p.PatchAnimations(l, nil) {
		if err := p.Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
	// Correctness first: a patched frame equals a full paint.
	p.SetTime(777)
	if p.PatchAnimations(l, nil) {
		b.Fatal("a steady frame asked for a paint")
	}
	q := newTestPage(b, src, 1000, 700)
	q.SetTime(777)
	if !listsClose(b, l, paintList(b, q)) {
		b.Fatal("the patched list differs from a full paint")
	}
	layouts := p.LayoutCount()
	now := 777.0
	b.ReportAllocs()
	for b.Loop() {
		now += 16
		p.SetTime(now)
		p.PatchAnimations(l, nil)
	}
	if p.LayoutCount() != layouts {
		b.Fatal("a frame laid out")
	}
}

// A frame of 100 elements whose width animates: each frame lays out and
// paints again.
func BenchmarkAnimationLayoutFrame100(b *testing.B) {
	src := animGrid(100, "@keyframes g{from{width:20px}to{width:60px}}", "animation:g 2s linear infinite alternate")
	p := newTestPage(b, src, 1000, 700)
	l := NewDisplayList()
	now := 0.0
	b.ReportAllocs()
	for b.Loop() {
		now += 16
		p.SetTime(now)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}

// Starting a transition by an edit and running it to its end.
func BenchmarkAnimationTransitionStart(b *testing.B) {
	p := newTestPage(b, `<style>#a{position:absolute;left:0;transition:left 1s linear}#a.go{left:100px}#a.back{left:0}</style><div id=a></div>`, 400, 300)
	doc := p.doc
	el := doc.DocumentElement().LastChild().FirstChild()
	now := 0.0
	cls := []string{"go", "back"}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		ed := doc.Edit()
		_ = ed.SetAttribute(el, "class", cls[i%2])
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			b.Fatal(err)
		}
		doc, el = cs.New, cs.New.DocumentElement().LastChild().FirstChild()
		now += 1100
		p.SetTime(now)
		p.Layout()
	}
}
