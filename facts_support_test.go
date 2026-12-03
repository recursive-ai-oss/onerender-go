package onerender

import "testing"

func TestPaintOrderOfPositionedAndOpacityFollowsTreeOrder(t *testing.T) {
	// CSS 2.2 Appendix E step 8: positioned boxes with z-index auto and
	// stacking contexts with z-index 0 paint together in tree order, though the
	// absolutely positioned box is laid out with its containing block, after
	// the in-flow siblings that follow it in the document.
	p, l := paintPage(t, `<style>body{margin:0} div{width:50px;height:20px} .p{position:absolute;background:#f00} .o{opacity:.5;background:#0f0}</style>
<div id=c class=p></div><div id=o class=o></div><div id=c2 class=p style="top:100px"></div>`)
	at := func(id string) int {
		i := itemsOf(p, l, id, ItemFillRect)
		if len(i) == 0 {
			t.Fatalf("no fill for %s", id)
		}
		return i[0]
	}
	if !(at("c") < at("o") && at("o") < at("c2")) {
		t.Errorf("order c=%d o=%d c2=%d, want tree order", at("c"), at("o"), at("c2"))
	}
}

func TestListboxBaselineSitsThreePixelsAboveItsBottom(t *testing.T) {
	// The zero-height marker after a listbox rests on the line's baseline:
	// 3px above the listbox's bottom margin edge (observed in browsers).
	p := newTestPage(t, `<body style="margin:0;font:13.3333px Arial"><div><select id=s size=3><option>A<option>B<option>C<option>D</select><i id=m style="display:inline-block;width:1px;height:0"></i></div>`, 400, 300)
	s, m := rectOf(t, p, "s"), rectOf(t, p, "m")
	if want := s.Y + s.H - 3; !near(m.Y, want) {
		t.Errorf("marker at %v, want %v (listbox %v)", m.Y, want, s)
	}
}

func TestTextBoxes(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans';width:90px"><p id=p>aaa bbb ccc ddd</p>`, 400, 300)
	txt := p.Tree().FirstChild(byID(t, p, "p"))
	boxes := p.TextBoxes(txt)
	rects := p.TextRects(txt)
	if len(boxes) < 2 || len(boxes) != len(rects) {
		t.Fatalf("%d boxes, %d rects", len(boxes), len(rects))
	}
	for i, b := range boxes {
		if b.Rect != rects[i] || b.Text == "" {
			t.Errorf("box %d: %+v vs %v", i, b, rects[i])
		}
	}
	if p.TextBoxes(byID(t, p, "p")) != nil {
		t.Error("an element has no text boxes")
	}
}

func TestResolvedSerializationsOfComputedValues(t *testing.T) {
	p := newTestPage(t, `<body style="font-family:Georgia,'Times New Roman',serif;color:#102030"><div id=a style="letter-spacing:0;background-position:right 5px;font-variant:small-caps"></div>
<div id=b style="font-family:'a\'b', 'c d', x\ y, '123', sans-serif;letter-spacing:2px"></div>`, 400, 300)
	want := func(id, prop, v string) {
		t.Helper()
		got, ok := p.ResolvedValue(byID(t, p, id), "", prop)
		if !ok || got != v {
			t.Errorf("%s %s = %q (%v), want %q", id, prop, got, ok, v)
		}
	}
	want("a", "letter-spacing", "normal")
	want("b", "letter-spacing", "2px")
	want("a", "font-family", `Georgia, "Times New Roman", serif`)
	want("b", "font-family", `"a'b", "c d", "x y", "123", sans-serif`)
	want("a", "-webkit-text-fill-color", "rgb(16, 32, 48)")
	want("a", "-webkit-text-stroke-width", "0px")
	want("a", "font-variant", "small-caps")
	want("a", "background-position", "right 5px")
}

func TestInitialFontFamilyIsTheStandardFont(t *testing.T) {
	p := newTestPage(t, `<body><div id=a></div>`, 400, 300)
	if got, _ := p.ResolvedValue(byID(t, p, "a"), "", "font-family"); got != `"Times New Roman"` {
		t.Errorf("font-family %q", got)
	}
}
