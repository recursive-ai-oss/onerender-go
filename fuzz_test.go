package onerender

import (
	"math"
	"testing"

	"recursiveai.org/go/onehtml"
)

// The fuzz targets check that hostile input neither panics nor hangs, that
// limits hold, and that laying out the same input twice gives the same
// geometry. Every page runs with small limits so one input stays fast.

var fuzzSeeds = []string{
	`<p>hello <b>world</b></p>`,
	`<div style="float:left;width:50%"><span style="position:absolute;top:1px">x</span></div><p style="clear:both">y</p>`,
	`<style>div{margin:-5px auto;padding:1%;border:3px solid}.a{display:inline-block;width:calc(100% - 7px)}</style><div class=a><div class=a>t</div></div>`,
	`<ul><li>a<li>b<ul><li>c</ul></ul><span style="vertical-align:super;line-height:0">s</span>`,
	`<div style="overflow:hidden;height:10px;transform:translate(5px,5px) rotate(3deg)"><div style="width:9999999px;height:1e9px"></div></div>`,
	`<p style="white-space:pre;tab-size:3">a	b

  c</p><div style="direction:rtl;unicode-bidi:bidi-override">abc אבג</div>`,
	`<table><tr><td>a<td>b</table><fieldset><legend>l</legend>f</fieldset><img width=3 height=4>`,
}

func fuzzLimits() Limits {
	return Limits{MaxBoxDepth: 64, MaxBoxes: 4000, MaxLines: 500, MaxTextBytes: 1 << 16, MaxFloats: 64}
}

func fuzzPage(t *testing.T, html string, w, h float64) *Page {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		return nil
	}
	p := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(t), Limits: fuzzLimits()})
	if p.LoadDocument(doc) != nil {
		return nil
	}
	return p
}

// checkGeometry fails on a rectangle with a NaN, which no input may produce.
func checkGeometry(t *testing.T, p *Page) {
	t.Helper()
	for id := NodeID(1); int(id) < p.Tree().Len(); id++ {
		for _, r := range append(p.Rects(id), p.TextRects(id)...) {
			if math.IsNaN(r.X) || math.IsNaN(r.Y) || math.IsNaN(r.W) || math.IsNaN(r.H) {
				t.Fatalf("node %d has a NaN rectangle %v", id, r)
			}
		}
	}
}

func FuzzLoadAndLayout(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, "", 400.0, 300.0)
	}
	f.Add(`<div id=a>x</div>`, `#a{width:calc(1px/0);margin:1e999px;height:-5px}`, 0.5, 1e12)
	f.Add(`<div>x</div>`, `*{display:flex;float:left;position:absolute;columns:3}`, 100.0, 100.0)
	f.Fuzz(func(t *testing.T, html, css string, w, h float64) {
		if math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) {
			return
		}
		src := "<style>" + css + "</style>" + html
		p := fuzzPage(t, src, w, h)
		if p == nil {
			return
		}
		p.Layout()
		checkGeometry(t, p)
		first := dumpGeometry(p)
		p.Layout()
		if dumpGeometry(p) != first {
			t.Fatal("a second Layout changed the geometry")
		}
		q := fuzzPage(t, src, w, h)
		q.Layout()
		if dumpGeometry(q) != first {
			t.Fatal("two pages from the same input differ")
		}
	})
}

func FuzzQueries(f *testing.F) {
	for _, s := range fuzzSeeds {
		f.Add(s, 10.0, 10.0, 0.0, 0.0)
	}
	f.Add(fuzzSeeds[4], math.MaxFloat64, -1e300, 1e300, math.NaN())
	f.Add(fuzzSeeds[1], math.Inf(1), math.NaN(), -5.0, 1e9)
	f.Fuzz(func(t *testing.T, html string, x, y, sx, sy float64) {
		p := fuzzPage(t, html, 320, 240)
		if p == nil {
			return
		}
		p.Layout()
		p.SetScroll(sx, sy)
		ids := p.ElementsFromPoint(x, y)
		if id := p.ElementFromPoint(x, y); len(ids) > 0 && id != ids[0] || len(ids) == 0 && id != NoNode {
			t.Fatalf("ElementFromPoint = %d, ElementsFromPoint = %v", id, ids)
		}
		for _, id := range ids {
			if p.Tree().Kind(id) != NodeElement {
				t.Fatalf("hit a non-element %d", id)
			}
		}
		p.CaretFromPoint(x, y)
		for id := NodeID(1); int(id) < p.Tree().Len(); id++ {
			p.BoundingClientRect(id)
			p.ResolvedValue(id, "", "width")
			p.ResolvedValue(id, "::before", "margin-left")
		}
		p.Rects(NodeID(-1))
		p.TextRects(NodeID(1 << 30))
		p.SetViewport(x, y) // refused unless positive and finite-or-large: must not panic
		p.Layout()
	})
}

func FuzzParseLength(f *testing.F) {
	for _, s := range []string{"auto", "12px", "50%", "calc(50% - 10px)", "min(1px,2%)", "clamp(1px,2%,3px)", "fit-content(10px)", "calc(", "calc(1px/0)", "1e400px", "-0"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		l, ok := ParseLength(s)
		if !ok {
			return
		}
		for _, basis := range []float64{0, 100, -50, 1e300} {
			v := l.Resolve(basis)
			if v2 := l.Resolve(basis); v2 != v && !(math.IsNaN(v) && math.IsNaN(v2)) {
				t.Fatalf("Resolve(%v) of %q is not deterministic", basis, s)
			}
		}
		l.HasPercent()
		l.IsLengthPercentage()
	})
}

// FuzzChangeSets drives edits on a loaded document from a byte script and
// updates the page after each set. The page must stay usable and its geometry
// valid; equality with a full layout is the property test's job.
func FuzzChangeSets(f *testing.F) {
	for i, s := range fuzzSeeds {
		f.Add(s, []byte{byte(i), 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, "margin:3px;float:left")
	}
	f.Fuzz(func(t *testing.T, html string, script []byte, arg string) {
		doc, err := onehtml.ParseBytes([]byte(html))
		if err != nil {
			return
		}
		p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), Limits: fuzzLimits()})
		if p.LoadDocument(doc) != nil {
			return
		}
		p.Layout()
		if len(script) > 64 {
			script = script[:64]
		}
		for i := 0; i+1 < len(script); i += 2 {
			els, texts := editable(doc)
			all := append(els, texts...)
			if len(all) == 0 {
				break
			}
			target := all[int(script[i+1])%len(all)]
			ed := doc.Edit()
			var err error
			switch script[i] % 9 {
			case 0:
				err = ed.SetAttribute(target, "style", arg)
			case 1:
				err = ed.SetAttribute(target, "class", arg)
			case 2:
				err = ed.RemoveAttribute(target, "style")
			case 3:
				err = ed.ReplaceText(target, arg)
			case 4:
				err = ed.AppendHTML(target, arg)
			case 5:
				err = ed.InsertHTMLBefore(target, arg)
			case 6:
				err = ed.PrependHTML(target, arg)
			case 7:
				err = ed.Remove(target)
			case 8:
				p.SetViewport(float64(50+int(script[i+1])*3), float64(50+int(script[i])*3))
			}
			if err == nil && ed.HasPending() {
				cs := ed.Commit()
				doc = cs.New
				if _, err := p.Update(doc, cs); err != nil && err != ErrNoRoot {
					t.Fatalf("Update: %v", err)
				}
			} else {
				ed.Discard()
			}
			p.Layout()
			checkGeometry(t, p)
		}
	})
}

// FuzzTreeEdits drives the Go-built tree with a byte script: any sequence of
// calls, including calls with stale or invalid ids, leaves a tree that lays
// out.
func FuzzTreeEdits(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0, 0, 1, 2, 3})
	f.Add([]byte{0, 0, 0, 1, 1, 1, 2, 2, 5, 5, 5, 6, 6, 6, 7, 7, 7})
	f.Fuzz(runTreeScript)
}

func runTreeScript(t *testing.T, script []byte) { runTreeScriptWith(t, script, fuzzLimits()) }

// runTreeScriptWith plays the script on a page with the given limits and
// returns the page.
func runTreeScriptWith(t *testing.T, script []byte, lim Limits) *Page {
	{
		p := NewPage(Options{Width: 200, Height: 200, Fonts: loadTestFonts(t), Limits: lim})
		tr := p.Tree()
		block := NewStyle()
		block.Display = DisplayBlock
		ids := []NodeID{NoNode}
		pick := func(b byte) NodeID { return ids[int(b)%len(ids)] }
		if len(script) > 300 {
			script = script[:300]
		}
		for i := 0; i+2 < len(script); i += 3 {
			op, a, b := script[i], script[i+1], script[i+2]
			switch op % 11 {
			case 0:
				ids = append(ids, tr.NewElement("div", block))
			case 1:
				ids = append(ids, tr.NewText(string(rune('a'+a%26))+" word"))
			case 2:
				tr.AppendChild(pick(a), pick(b))
			case 3:
				tr.InsertBefore(pick(a), pick(b), pick(a^b))
			case 4:
				tr.Remove(pick(a))
			case 5:
				tr.SetRoot(pick(a))
			case 6:
				s := *block
				s.Float = Float(a % 3)
				s.Position = Position(b % 5)
				s.Width = PxLength(float64(a))
				tr.SetStyle(pick(a), &s)
			case 7:
				tr.SetText(pick(a), string(rune(b)))
			case 8:
				tr.SetAttr(pick(a), "id", string(rune('a'+b%26)))
			case 9:
				tr.Free(pick(a))
			case 10:
				p.Layout()
				p.ElementFromPoint(float64(a), float64(b))
			}
		}
		p.Layout()
		checkGeometry(t, p)
		p.ElementsFromPoint(1, 1)
		return p
	}
}

// FuzzTreeLimits plays the same scripts under tiny tree limits: the live
// node count, the text held and the nesting never pass them, whatever the
// calls and ids.
func FuzzTreeLimits(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0, 0, 1, 2, 3}, uint8(3), uint8(2), uint8(10))
	f.Add([]byte{0, 0, 0, 0, 0, 0, 2, 1, 2, 2, 2, 3, 2, 3, 4, 1, 1, 1, 7, 1, 1}, uint8(6), uint8(3), uint8(30))
	f.Fuzz(func(t *testing.T, script []byte, nodes, depth, textLimit uint8) {
		lim := Limits{MaxTreeNodes: 1 + int(nodes)%40, MaxTreeDepth: 1 + int(depth)%6, MaxTreeText: 1 + int(textLimit)}
		p := runTreeScriptWith(t, script, lim)
		tr := p.Tree()
		if tr.Live() > lim.MaxTreeNodes {
			t.Fatalf("%d live nodes, limit %d", tr.Live(), lim.MaxTreeNodes)
		}
		text := 0
		for id := NodeID(1); int(id) < tr.Len(); id++ {
			if !tr.valid(id) {
				continue
			}
			text += len(tr.nodes[id].text)
			d := 0
			for a := tr.Parent(id); a != NoNode; a = tr.Parent(a) {
				if d++; d > lim.MaxTreeDepth {
					t.Fatalf("node %d is nested more than %d deep", id, lim.MaxTreeDepth)
				}
			}
		}
		if text > lim.MaxTreeText {
			t.Fatalf("%d bytes of text, limit %d", text, lim.MaxTreeText)
		}
	})
}
