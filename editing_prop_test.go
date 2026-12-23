package onerender

import (
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

const editPropDoc = `<!doctype html><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable style="width:200px;padding:4px"><p>Hello <b>big</b> world</p><p>Second <i>line</i> here</p><ul><li>one</li><li>two</li></ul><span contenteditable=false>[x]</span> tail<br>end</div><p>outside</p>`

var editPropKeys = []string{
	"a", "b", " ", "Z", "Enter", "S-Enter", "Backspace", "Delete", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown",
	"S-ArrowLeft", "S-ArrowRight", "S-ArrowDown", "Home", "End", "C-a", "C-b", "C-i", "C-z", "C-y", "C-Backspace", "C-ArrowRight", "C-x", "C-v",
}

// playEdit plays random keys, composition steps and clicks against an editing
// host, checking after every step that the document stays well formed and that
// the page equals a fresh load of the edited document. It returns the final
// markup of the host.
func playEdit(tb testing.TB, doc *onehtml.Document, plain bool, rnd func(n int) int, steps int, every int) string {
	p := NewPage(Options{Width: 320, Height: 400, Fonts: loadTestFonts(tb)})
	if err := p.LoadDocument(doc); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	h := byID(tb, p, "h")
	if plain {
		p.Tree().SetAttr(h, "contenteditable", "plaintext-only")
	}
	p.Focus(h, FocusOptions{FromKeyboard: true})
	p.SetClipboard(&memClipboard{s: "cl\nip"})
	for i := 0; i < steps; i++ {
		op := rnd(22)
		switch {
		case op < 14:
			keys(p, editPropKeys[rnd(len(editPropKeys))])
		case op == 14:
			p.InsertText([]string{"x", "ab cd", "\n", "  ", "\u00e9\U0001F600"}[rnd(5)])
		case op == 15:
			p.CompositionUpdate([]string{"n", "ni", "\u4f60"}[rnd(3)], rnd(3))
		case op == 16:
			p.CompositionCommit([]string{"", "ok", "\u597d"}[rnd(3)])
		case op == 17:
			r, ok := p.BoundingClientRect(h)
			if ok {
				x, y := r.X+float64(rnd(int(r.W)-1)), r.Y+float64(rnd(int(r.H)-1))
				p.Advance(1000)
				p.Pointer(PointerInput{Action: PointerMove, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerDown, X: x, Y: y})
				p.Pointer(PointerInput{Action: PointerUp, X: x, Y: y})
			}
		case op == 18:
			p.Undo()
		case op == 19:
			p.Redo()
		default:
			playTextDrag(p, h, rnd)
		}
		if p.docComposing() {
			continue
		}
		if i%every == 0 {
			checkEditState(tb, p, h, i)
		}
	}
	if p.docComposing() {
		p.CompositionCommit("")
	}
	checkEditState(tb, p, h, steps)
	return p.DOMNode(h).InnerHTML()
}

// playTextDrag selects with the pointer and then drags what is selected,
// ending with a release, Escape or a host that takes the drag over.
func playTextDrag(p *Page, h NodeID, rnd func(n int) int) {
	r, ok := p.BoundingClientRect(h)
	if !ok || r.W < 2 || r.H < 2 {
		return
	}
	point := func() (float64, float64) {
		return r.X + float64(rnd(int(r.W)-1)), r.Y + float64(rnd(int(r.H)+20))
	}
	send := func(a PointerAction, x, y float64, m Modifiers) {
		if a == PointerDown {
			p.Advance(p.in().now + 1000)
		}
		p.Pointer(PointerInput{Action: a, X: x, Y: y, Modifiers: m})
	}
	if rnd(3) == 0 {
		x, y := point()
		send(PointerDown, x, y, 0)
		x, y = point()
		send(PointerMove, x, y, 0)
		send(PointerUp, x, y, 0)
	}
	x, y := point()
	if rs := p.SelectionRects(); len(rs) > 0 && rnd(4) != 0 {
		s := rs[rnd(len(rs))]
		x, y = s.X+float64(rnd(int(s.W)+1)), s.Y+s.H/2
	}
	send(PointerDown, x, y, []Modifiers{0, 0, 0, ModShift}[rnd(4)])
	mods := []Modifiers{0, 0, ModControl, ModShift}[rnd(4)]
	for range 1 + rnd(3) {
		x, y = point()
		send(PointerMove, x, y, mods)
	}
	switch rnd(5) {
	case 0:
		p.KeyDown(KeyInput{Key: "Escape"})
	case 1:
		p.FinishDrag([]string{"none", "copy", "move", "junk"}[rnd(4)])
	case 2:
		effect, _ := p.DropExternalDrag(PointerInput{X: x, Y: y, Modifiers: mods})
		p.FinishDrag(effect)
	}
	send(PointerUp, x, y, mods)
	// A press beside the text takes the focus off the host.
	p.Focus(h, FocusOptions{FromKeyboard: true})
}

// checkEditState compares the page with a fresh page loaded from its document.
func checkEditState(tb testing.TB, p *Page, h NodeID, step int) {
	tb.Helper()
	hn := p.DOMNode(h)
	if !hn.Valid() {
		tb.Fatalf("step %d: the host left the document", step)
	}
	// Browsers leave adjacent text nodes unjoined after a format change or a
	// paste, so the check is on what renders, not on the node structure.
	// the fresh page is not scrolled; the keys scroll the caret into view
	p.ScrollTo(p.Tree().Root(), 0, 0)
	fresh := NewPage(Options{Width: 320, Height: 400, Fonts: loadTestFonts(tb)})
	if err := fresh.LoadDocument(p.doc); err != nil {
		tb.Fatal(err)
	}
	fresh.Layout()
	p.Layout()
	if p.Tree().Kind(p.Tree().Root()) != NodeElement {
		return
	}
	if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
		tb.Fatalf("step %d: incremental geometry differs from a fresh load of %s\n%s", step, hn.InnerHTML(), firstDiff(a, b))
	}
	if fh := fresh.NodeOf(hn); fh != NoNode {
		fresh.Focus(fh, FocusOptions{FromKeyboard: true})
	}
	if p.sel == nil || p.sel.anchor == p.sel.focus {
		// the caret blinks off for both, so only the document shows
		for _, x := range []*Page{p, fresh} {
			x.in().now, x.in().caretT = 1000, 400
		}
		if a, b := dumpList(p), dumpList(fresh); a != b {
			tb.Fatalf("step %d: incremental display list differs from a fresh load of %s\n%s", step, hn.InnerHTML(), firstDiff(a, b))
		}
	}
}

// TestEditingEqualsFreshLoad plays random edit sequences in a host and checks
// that every state equals loading the resulting document afresh.
func TestEditingEqualsFreshLoad(t *testing.T) {
	seeds, steps := 200, 40
	if testing.Short() {
		seeds, steps = 20, 25
	}
	for s := 0; s < seeds; s++ {
		r := rand.New(rand.NewSource(int64(7000 + s)))
		t.Run("", func(t *testing.T) {
			playEdit(t, parseHTML(t, editPropDoc), s%5 == 4, func(n int) int { return r.Intn(n) }, steps, 1)
		})
	}
}

// FuzzEditingHost plays bytes as edit steps in a host: no panic, a well-formed
// document and bounded work, and two plays of the same bytes agree.
func FuzzEditingHost(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9})
	f.Add([]byte(strings.Repeat("\x04\x0e", 20)))
	f.Add([]byte{14, 3, 15, 1, 16, 2, 17, 3, 4, 18, 19})
	f.Add([]byte{14, 1, 20, 0, 9, 9, 40, 5, 0, 1, 2, 60, 3, 1, 21, 1, 1, 1, 30, 2, 0, 0, 2, 70, 9, 4})
	f.Fuzz(func(t *testing.T, data []byte) {
		play := func() string {
			i := 0
			rnd := func(n int) int {
				if i >= len(data) {
					return 0
				}
				v := int(data[i])
				i++
				return v % n
			}
			return playEdit(t, parseHTML(t, editPropDoc), len(data)%2 == 1, rnd, min(len(data), 40), 20)
		}
		if a, b := play(), play(); a != b {
			t.Fatalf("two plays differ:\n%s\n%s", a, b)
		}
	})
}

// BenchmarkEditKeystroke measures one typed character in a host of 1,000
// paragraphs: edit, restyle, relayout and selection update.
func BenchmarkEditKeystroke(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable style="width:400px">`)
	for i := 0; i < 1000; i++ {
		sb.WriteString("<p>paragraph number text to type in</p>")
	}
	sb.WriteString("</div>")
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(parseHTML(b, sb.String())); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	h := byID(b, p, "h")
	p.Focus(h, FocusOptions{FromKeyboard: true})
	keys(p, "ArrowDown", "ArrowDown")
	b.ReportAllocs()
	k := KeyInput{Key: "x"}
	for b.Loop() {
		p.KeyDown(k)
		p.Layout()
	}
	if got := p.DOMNode(h).InnerHTML(); !strings.Contains(got, "xx") {
		b.Fatal("the keystrokes did not reach the document")
	}
}
