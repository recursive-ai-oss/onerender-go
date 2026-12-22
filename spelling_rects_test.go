package onerender

import (
	"testing"
)

// markAll marks every word the page asks about.
type markAll struct{ p *Page }

func (m markAll) RequestCheck(r SpellCheckRequest) bool {
	m.p.CompleteSpellCheck(r, r.Words)
	return true
}

func (markAll) RequestSuggestions(Misspelling, func([]string)) bool { return false }

func TestMisspellingRects(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/30px Liberation Mono">
<div id=ed contenteditable style="width:600px">one <b>tw</b>oo three</div>
<div id=br contenteditable style="width:100px;word-break:break-all">abcdefghijkl</div>
<div id=sc contenteditable style="width:600px;transform:scale(2);transform-origin:0 0">xx yy</div>
<textarea id=ta style="display:block;margin:0;border:0;padding:0;width:400px;height:90px;font:20px/30px Liberation Mono">aa
bb cc</textarea>`, 800, 600)
	p.SetSpellingHost(markAll{p})
	rects := func(id string, word int) []Rect {
		t.Helper()
		n := byID(t, p, id)
		p.Focus(n, FocusOptions{})
		// Leaving the caret at the start would spare the word there.
		p.Focus(NoNode, FocusOptions{})
		ms := p.Misspellings(n)
		if word >= len(ms) {
			t.Fatalf("%s: %d marks", id, len(ms))
		}
		rs, ok := p.MisspellingRects(ms[word])
		if !ok {
			t.Fatalf("%s %q: no rects", id, ms[word].Text)
		}
		return rs
	}
	check := func(id string, word int, want ...Rect) {
		t.Helper()
		got := rects(id, word)
		if len(got) != len(want) {
			t.Fatalf("%s word %d: %v, want %v", id, word, got, want)
		}
		for i := range got {
			if !closeRect(got[i], want[i], 1.5) {
				t.Errorf("%s word %d: rectangle %d of %v, want %v", id, word, i, got, want)
			}
		}
	}
	const cw = 12.0019 // the advance of Liberation Mono at 20 px
	top := func(id string) float64 { return rectOf(t, p, id).Y }
	textH := p.TextRects(p.Tree().FirstChild(byID(t, p, "ed")))[0].H
	pad := (30 - textH) / 2
	// "twoo" is split across two elements and is one rectangle.
	check("ed", 1, Rect{4 * cw, top("ed") + pad, 4 * cw, textH})
	// A word broken over two lines has one rectangle on each.
	check("br", 0, Rect{0, top("br") + pad, 8 * cw, textH}, Rect{0, top("br") + 30 + pad, 4 * cw, textH})
	check("sc", 1, Rect{6 * cw, top("sc") + 2*pad, 4 * cw, 2 * textH})
	check("ta", 2, Rect{3 * cw, top("ta") + 30 + pad, 2 * cw, textH})

	// A mark that is gone has no rectangles.
	ed := byID(t, p, "ed")
	m := p.Misspellings(ed)[0]
	stale := m
	stale.Text = "other"
	if _, ok := p.MisspellingRects(stale); ok {
		t.Error("rects for a word that is not there")
	}
	if !p.ReplaceMisspelling(m, "uno") {
		t.Fatal("not replaced")
	}
	if _, ok := p.MisspellingRects(m); ok {
		t.Error("rects for a replaced word")
	}
	p.SetSpellingHost(nil)
	if _, ok := p.MisspellingRects(m); ok {
		t.Error("rects without a host")
	}
}
