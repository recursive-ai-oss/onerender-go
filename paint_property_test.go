package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// Painting after a change must give the list a fresh paint of the final
// document gives. The tests below edit random pages through change sets, and
// patch transforms and opacities in place, and compare whole lists item by
// item (kinds, ids, geometry, paints, hashes and bounds).

var paintDecls = []string{
	"background:#c00", "background:linear-gradient(90deg,#f00,#00f)", "background:#0a0 radial-gradient(circle,#fff,#000)",
	"border:3px solid #333", "border:2px dashed red;border-radius:8px", "border-radius:50%", "box-shadow:2px 3px 4px #888",
	"box-shadow:inset 0 0 6px #000", "outline:2px solid #36c;outline-offset:2px", "opacity:.5", "opacity:.9",
	"transform:rotate(10deg)", "transform:translate(5px,7px) scale(1.2)", "transform:skewX(8deg)", "overflow:hidden;height:30px",
	"position:relative;z-index:2;top:3px", "position:absolute;left:10px;top:12px;width:40px;height:20px;z-index:-1",
	"filter:blur(2px)", "clip-path:circle(40%)", "mix-blend-mode:multiply", "width:70px;height:34px",
	"text-decoration:underline", "color:#036;text-shadow:1px 1px 2px #000", "text-overflow:ellipsis;overflow:hidden;white-space:nowrap;width:60px",
	"display:list-item;list-style:disc inside", "float:left;width:30px;height:20px", "padding:5px;background-clip:content-box;background:#fc0",
	"mask:linear-gradient(#000,transparent)", "backface-visibility:hidden;transform:rotateY(200deg)",
}

func genPaintPage(r *rand.Rand, n int) string {
	var b strings.Builder
	b.WriteString(`<body style="margin:0;font:14px/18px Liberation Sans">`)
	depth := 0
	for i := 0; i < n; i++ {
		switch {
		case depth > 0 && r.Intn(3) == 0:
			b.WriteString("</div>")
			depth--
		default:
			fmt.Fprintf(&b, `<div id=e%d style="%s">`, i, paintDecls[r.Intn(len(paintDecls))])
			if r.Intn(2) == 0 {
				b.WriteString("some text here")
			}
			depth++
			if depth > 5 {
				b.WriteString("</div>")
				depth--
			}
		}
	}
	for ; depth > 0; depth-- {
		b.WriteString("</div>")
	}
	return b.String()
}

func paintList(tb testing.TB, p *Page) *DisplayList {
	tb.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		tb.Fatal(err)
	}
	if err := l.Validate(); err != nil {
		tb.Fatal(err)
	}
	return l
}

func TestPaintAfterEditEqualsFreshPaint(t *testing.T) {
	seeds := 120
	if testing.Short() {
		seeds = 25
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		src := genPaintPage(r, 6+r.Intn(14))
		doc := parseHTML(t, src)
		inc := NewPage(Options{Width: 480, Height: 360, Fonts: loadTestFonts(t)})
		if err := inc.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		paintList(t, inc) // warm: the first paint builds caches the second reuses

		var els []onehtml.Node
		for c := range doc.DocumentElement().Descendants() {
			if c.Kind() == onehtml.ElementNode && c.TagName() == "div" {
				els = append(els, c)
			}
		}
		if len(els) == 0 {
			continue
		}
		ed := doc.Edit()
		for k := 0; k < 1+r.Intn(3); k++ {
			el := els[r.Intn(len(els))]
			decl := paintDecls[r.Intn(len(paintDecls))]
			if err := ed.SetAttribute(el, "style", decl); err != nil {
				t.Fatal(err)
			}
		}
		cs := ed.Commit()
		if _, err := inc.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		got := paintList(t, inc)

		full := NewPage(Options{Width: 480, Height: 360, Fonts: loadTestFonts(t)})
		if err := full.LoadDocument(cs.New); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		want := paintList(t, full)
		if !listsEqual(t, got, want) {
			t.Fatalf("seed %d: the paint after an edit differs from a fresh paint\n%s", seed, src)
		}
	}
}

// Moving an element by patching its transform (and fading it by patching its
// opacity) gives the list a fresh paint of the page with the new values gives.
func TestPatchedPaintEqualsFreshPaint(t *testing.T) {
	page := func(rot, op float64) string {
		return fmt.Sprintf(`<body style="margin:0;font:14px/18px Liberation Sans"><div style="background:#eee;padding:4px">
<div id=m style="width:80px;height:50px;background:linear-gradient(90deg,#f00,#00f);border:2px solid #000;transform:rotate(%gdeg);opacity:%g">moving text</div>
<div style="height:20px;background:#0a0">after</div></div>`, rot, op)
	}
	steps := []struct{ rot, op float64 }{{10, 0.8}, {45, 0.5}, {-30, 0.25}, {0.5, 0.99}}
	// every step patches the list the first page painted
	r := NewRetainedList()
	if err := newTestPage(t, page(0.1, 0.9), 480, 360).Paint(r.Begin(), PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(); err != nil {
		t.Fatal(err)
	}
	var tid, gid ItemID
	for i := 0; i < r.Current().Len(); i++ {
		switch it := r.Current().Item(i); it.Kind {
		case ItemPushTransform:
			tid = it.ID
		case ItemPushGroup:
			gid = it.ID
		}
	}
	if tid == 0 || gid == 0 {
		t.Fatal("the moving element paints no transform or group scope")
	}
	for _, s := range steps {
		fresh := paintList(t, newTestPage(t, page(s.rot, s.op), 480, 360))
		var want Matrix
		for i := 0; i < fresh.Len(); i++ {
			if it := fresh.Item(i); it.Kind == ItemPushTransform && it.ID == tid {
				want = it.Matrix
			}
		}
		if err := r.PatchTransform(tid, want); err != nil {
			t.Fatal(err)
		}
		if err := r.PatchOpacity(gid, s.op); err != nil {
			t.Fatal(err)
		}
		if !listsEqual(t, r.Current(), fresh) {
			t.Fatalf("rotate(%v) opacity %v: the patched list differs from a fresh paint", s.rot, s.op)
		}
	}
}
