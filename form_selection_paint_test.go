package onerender

import "testing"

// fieldFills paints the page and returns the selection highlight rectangles
// and the number of glyph runs drawn again in the highlight's text colour.
func fieldFills(t *testing.T, p *Page) (fills []Rect, colors []Color, again int) {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		switch {
		case it.Kind == ItemFillRect && it.ID.Part() == partSelection:
			fills = append(fills, it.Rect)
			colors = append(colors, it.Paint.Color)
		case it.Kind == ItemGlyphRun && it.ID.Part() == partSelText:
			again++
		}
	}
	return fills, colors, again
}

const fieldPage = `<body style="margin:0"><style>input,textarea{position:absolute;left:0;top:0;margin:0;border:0;padding:0;font:16px/20px 'Liberation Mono';width:100px}textarea{top:40px;height:100px}#p{top:160px}#s{top:200px}#s::selection{background:yellow;color:blue}</style>` +
	`<input id=a value=abcdefgh><textarea id=t>ab

cd</textarea><input id=p type=password value=secret><input id=s value=styled>`

// The selection of a focused text control is highlighted in its own text; the
// one of a control without the focus is not.
func TestFieldSelectionPaint(t *testing.T) {
	p := newTestPage(t, fieldPage, 400, 300)
	w := p.measureString(p.tree.nodes[byID(t, p, "a")].style, "a")
	check := func(id string, start, end int, want []Rect, bg Color) {
		t.Helper()
		n := byID(t, p, id)
		p.Focus(n, FocusOptions{})
		p.SetSelectionRange(n, start, end, false)
		fills, colors, again := fieldFills(t, p)
		if len(fills) != len(want) {
			t.Fatalf("%s [%d,%d]: fills %v, want %v", id, start, end, fills, want)
		}
		for i, r := range fills {
			x := want[i]
			if r.Y != x.Y || r.H != x.H || r.X < x.X-1 || r.X > x.X+1 || r.W < x.W-1 || r.W > x.W+1 {
				t.Errorf("%s [%d,%d]: fill %d = %v, want about %v", id, start, end, i, r, x)
			}
			if colors[i] != bg {
				t.Errorf("%s: fill colour %v, want %v", id, colors[i], bg)
			}
		}
		if len(want) > 0 && again == 0 {
			t.Errorf("%s: the selected glyphs are not drawn in the highlight text colour", id)
		}
	}
	check("a", 2, 5, []Rect{{2 * w, 0, 3 * w, 20}}, selectionFill)
	// "b", its line break, the empty line's break and "c".
	check("t", 1, 5, []Rect{{w, 40, w, 20}, {2 * w, 40, w, 20}, {0, 60, w, 20}, {0, 80, w, 20}}, selectionFill)
	check("p", 1, 3, []Rect{{p.measureString(p.tree.nodes[byID(t, p, "p")].style, bullet), 160, 2 * p.measureString(p.tree.nodes[byID(t, p, "p")].style, bullet), 20}}, selectionFill)
	check("s", 0, 2, []Rect{{0, 200, 2 * w, 20}}, Color{1, 1, 0, 1})
	// A field that lost the focus keeps its range and shows nothing.
	p.Blur()
	if fills, _, _ := fieldFills(t, p); len(fills) != 0 {
		t.Errorf("fills without focus: %v", fills)
	}
}

// A field scrolled to its caret highlights what is in view, under the field's
// clip.
func TestFieldSelectionScrolled(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=a value=abcdefghijklmnopqrstuvwxyz style="margin:0;border:0;padding:0;width:80px;font:16px/20px 'Liberation Mono'">`, 400, 100)
	n := byID(t, p, "a")
	p.Focus(n, FocusOptions{})
	keys(p, "End", "S-ArrowLeft", "S-ArrowLeft")
	fills, _, _ := fieldFills(t, p)
	if len(fills) != 1 || fills[0].X < 55 || fills[0].X+fills[0].W > 82 {
		t.Errorf("fills %v, want one at the right end of the 80 px field", fills)
	}
}
