package onerender

import "testing"

// Restyling a block that holds only text, in a way that needs a new layout,
// makes its text boxes over in place: the same boxes, the page equal to a
// fresh one.
func TestTextOnlyBlockRestyleReusesTextBoxes(t *testing.T) {
	edits := map[string]func(*Style){
		"padding and alignment": func(s *Style) { s.Padding[3] = PxLength(12); s.TextAlign = TextAlignRight },
		"letter spacing":        func(s *Style) { s.LetterSpacing = 1 },
		"font size":             func(s *Style) { s.FontSize = 22 },
	}
	for name, edit := range edits {
		p, e := textOnlyPage(t, 40)
		tr := p.Tree()
		box := p.boxOfNode(e)
		before := append([]*Box(nil), box.Children...)
		if len(before) != 1 || before[0].Kind != BoxText {
			t.Fatalf("%s: want one text box, have %d", name, len(before))
		}
		st := *tr.Style(e)
		edit(&st)
		tr.SetStyle(e, &st)
		got, gotList := dumpGeometry(p), dumpList(p)
		if len(box.Children) != 1 || box.Children[0] != before[0] {
			t.Errorf("%s: the text box was replaced", name)
		}
		if box.Children[0].Style != tr.Style(e) {
			t.Errorf("%s: the text box did not take the new style", name)
		}
		fresh, fe := textOnlyPage(t, 40)
		fst := *fresh.Tree().Style(fe)
		edit(&fst)
		fresh.Tree().SetStyle(fe, &fst)
		if want := dumpGeometry(fresh); got != want {
			t.Errorf("%s: geometry differs from a fresh page\n%s", name, firstDiff(got, want))
		}
		if want := dumpList(fresh); gotList != want {
			t.Errorf("%s: display list differs from a fresh page\n%s", name, firstDiff(gotList, want))
		}
	}
}

// Once the page is warm, restyling a one-line block of text allocates nothing.
func TestTextOnlyBlockRestyleDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector drops pooled values, so allocation counts mean nothing")
	}
	p, e := textOnlyPage(t, 1)
	tr := p.Tree()
	a := *tr.Style(e)
	c := a
	c.Padding[3] = PxLength(12)
	c.TextAlign = TextAlignRight
	c.LetterSpacing = 1
	styles := [2]*Style{&a, &c}
	l := NewDisplayList()
	i := 0
	frame := func() {
		i ^= 1
		tr.SetStyle(e, styles[i])
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for range 30 {
		frame()
	}
	if n := testing.AllocsPerRun(50, frame); n != 0 {
		t.Errorf("%v allocations per frame", n)
	}
}
