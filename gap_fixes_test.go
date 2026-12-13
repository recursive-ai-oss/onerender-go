package onerender

import "testing"

// A cell that starts where a column ends belongs to the next column, so the
// column's background does not reach it.
func TestStartsInColumnOpenFarEdge(t *testing.T) {
	if startsInColumn(104, 8, 96, false) || !startsInColumn(8, 8, 96, false) || !startsInColumn(103, 8, 96, false) {
		t.Error("left-to-right edge test wrong")
	}
	if startsInColumn(8, 8, 96, true) || !startsInColumn(104, 8, 96, true) {
		t.Error("right-to-left edge test wrong")
	}
}

// One auto margin takes a negative rest (CSS 2.2 section 10.3.8).
func TestAbsOneAutoMarginNegative(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:100px;height:10px"><div id=a style="position:absolute;left:0;right:0;width:150px;height:5px;margin-left:auto"></div></div></body>`, 400, 200)
	wantRect(t, p, "a", -50, 0, 150, 5)
}

// Generated content as a column group makes no columns.
func TestGeneratedColumnGroupHasNoColumns(t *testing.T) {
	p := newTestPage(t, `<style>table{border-spacing:2px}table:before{display:table-column-group;content:"x"}</style><table id=t><tr><td style="width:20px;padding:0"></td></tr></table>`, 400, 200)
	r, _ := p.BoundingClientRect(byID(t, p, "t"))
	if r.W > 26.5 {
		t.Errorf("table is %v wide; a generated column group added a column", r.W)
	}
}

// A generated opening quote and the letter after it are the first letter.
func TestFirstLetterTakesQuoteAcrossGeneratedContent(t *testing.T) {
	p := newTestPage(t, `<style>div:first-letter{color:#0f0}span:before{content:open-quote}span{quotes:'"' '"'}</style><div><span id=s>This</span></div>`, 400, 200)
	n := 0
	for _, s := range runBoxes(t, p) {
		n++
		_ = s
	}
	if n < 3 {
		t.Errorf("runs %d, want the quote, the letter and the rest apart", n)
	}
}

// hyphens: auto breaks a word at the points its language's patterns give.
func TestHyphensAutoBreaksWord(t *testing.T) {
	p := newTestPage(t, `<body lang=en style="margin:0"><div id=d style="font:16px monospace;width:4ch;hyphens:auto">regulation</div>`, 400, 200)
	r, _ := p.BoundingClientRect(byID(t, p, "d"))
	if r.H < 40 {
		t.Errorf("height %v: the word was not broken", r.H)
	}
}

// An image that cannot load keeps its box and shows a frame.
func TestBrokenImageFrame(t *testing.T) {
	p := newTestPage(t, `<img src="missing.png" width=40 height=30>`, 200, 100)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range l.All() {
		if it.Kind == ItemFillRect {
			n++
		}
	}
	if n < 4 {
		t.Errorf("%d rects, want the four frame edges", n)
	}
}

// A word split over elements hyphenates as the whole word does, and a word
// with a soft hyphen of its own keeps only that break.
func TestHyphensAutoAcrossElementsAndSoftHyphen(t *testing.T) {
	html := func(inner string) float64 {
		p := newTestPage(t, `<body lang=en style="margin:0"><div id=d style="font:16px monospace;width:6ch;hyphens:auto">`+inner+`</div>`, 400, 200)
		r, _ := p.BoundingClientRect(byID(t, p, "d"))
		return r.H
	}
	if a, b := html("highway"), html("<span>high</span>way"); a != b {
		t.Errorf("heights %v and %v: the split word breaks differently", a, b)
	}
	if a, b := html("fragilistic&shy;expiali"), html("fragilistic&shy;expiali"); a != b || a < 30 {
		t.Errorf("height %v", a)
	}
}

// White space that collapses away before an opening quote keeps the letter
// after the quote out of ::first-letter; with none, the letter joins it.
func TestFirstLetterQuoteAfterBlankText(t *testing.T) {
	n := func(html string) int {
		return len(runBoxes(t, newTestPage(t, `<style>p{margin:0}p::first-letter{color:red}</style>`+html, 300, 100)))
	}
	if a, b := n(`<p><span>"</span>abc</p>`), n(`<p> <span>"</span>abc</p>`); a == b {
		t.Errorf("runs %d and %d, want the blank to change the first letter", a, b)
	}
}
