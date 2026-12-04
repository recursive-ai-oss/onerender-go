package onerender

import "testing"

// decoRects counts the distinct thin rectangles of a list, in the frame
// they are drawn in, and their total width. The line is painted once for
// each box the decoration reaches, at the same place.
func decoRects(l *DisplayList) (n int, total float64) {
	seen := map[Rect]bool{}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.H < 3 && it.Rect.W >= 1 && !seen[it.Rect] {
			seen[it.Rect] = true
			n++
			total += it.Rect.W
		}
	}
	return
}

// An underline leaves gaps where the descenders of g, j and y cross it
// (CSS Text Decoration 4 section 3.4); skip-ink: none draws it whole.
func TestUnderlineSkipsInk(t *testing.T) {
	const txt = `gjpqy gjpqy`
	_, auto := paintPage(t, `<p style="font:20px 'Liberation Sans';text-decoration:underline">`+txt+`</p>`)
	_, none := paintPage(t, `<p style="font:20px 'Liberation Sans';text-decoration:underline;text-decoration-skip-ink:none">`+txt+`</p>`)
	na, wa := decoRects(auto)
	nn, wn := decoRects(none)
	if nn != 1 {
		t.Fatalf("skip-ink none drew %d line pieces, want 1", nn)
	}
	if na < 4 || wa >= wn {
		t.Errorf("skip-ink auto drew %d pieces of total width %v against %v, want gaps", na, wa, wn)
	}
}

// Line-through is never skipped.
func TestLineThroughIsNotSkipped(t *testing.T) {
	_, l := paintPage(t, `<p style="font:20px 'Liberation Sans';text-decoration:line-through">gjpqy</p>`)
	if n, _ := decoRects(l); n != 1 {
		t.Errorf("line-through drew %d pieces, want 1", n)
	}
}

// In a vertical line the line is cut in the turned frame the text is drawn
// in, so the gaps follow the glyphs.
func TestUnderlineSkipsInkVertical(t *testing.T) {
	_, l := paintPage(t, `<p style="font:20px 'Liberation Sans';writing-mode:vertical-rl;text-decoration:underline">gjpqy gjpqy</p>`)
	if n, _ := decoRects(l); n < 4 {
		t.Errorf("vertical underline drew %d pieces, want gaps", n)
	}
}

// CSS Text Decoration 3 section 2: the underline of a block container
// reaches its in-flow block children, and not a float inside it.
func TestDecorationReachesBlockChildren(t *testing.T) {
	line := func(inner string) int {
		_, l := paintPage(t, `<div style="font:20px 'Liberation Sans';text-decoration:underline"><b style="display:none"></b>`+inner+`</div>`)
		n, _ := decoRects(l)
		return n
	}
	if n := line(`<p style="margin:0">abc</p>`); n != 1 {
		t.Errorf("block child: %d lines, want 1", n)
	}
	if n := line(`<p style="margin:0;float:left">abc</p>`); n != 0 {
		t.Errorf("float child: %d lines, want 0", n)
	}
}
