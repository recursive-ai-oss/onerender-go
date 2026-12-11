package onerender

import "testing"

// The frame benchmarks measure what an interactive host pays for one change:
// the edit, the layout and the display-list update, on the 1,000-node page.

// paintFrame paints the page into l and fails the benchmark on an error.
func paintFrame(b *testing.B, p *Page, l *DisplayList) {
	b.Helper()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		b.Fatal(err)
	}
}

func BenchmarkFrameHover(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	normal := *tr.Style(u.row)
	hot := normal
	hot.BackgroundColor = Color{R: 0.87, G: 0.93, B: 1, A: 1}
	hot.Padding[3] = PxLength(20)
	styles := [2]*Style{&normal, &hot}
	l := NewDisplayList()
	paintFrame(b, u.p, l)
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		paintFrame(b, u.p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		paintFrame(b, u.p, l)
	}
}

func BenchmarkFrameTextChange(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	texts := [2]string{"Item number 50", "Renamed item with a longer label"}
	l := NewDisplayList()
	paintFrame(b, u.p, l)
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetText(u.txt, texts[i])
		paintFrame(b, u.p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetText(u.txt, texts[i])
		paintFrame(b, u.p, l)
	}
}

func BenchmarkFrameSubtreeRelayout(b *testing.B) {
	u := newUITree(b)
	tr := u.p.Tree()
	base := *tr.Style(u.row)
	tall := base
	tall.Height = PxLength(60)
	styles := [2]*Style{&base, &tall}
	l := NewDisplayList()
	paintFrame(b, u.p, l)
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		paintFrame(b, u.p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(u.row, styles[i])
		paintFrame(b, u.p, l)
	}
}

// BenchmarkTable10kRowsCellEdit changes the text of one cell of the 10,000-row
// table to another of the same width and lays it out again: only the row of
// the cell can change.
func BenchmarkTable10kRowsCellEdit(b *testing.B) {
	p := newTestPage(b, tenKRowsHTML(), 1280, 800)
	if p.Root().H < 10000 {
		b.Fatal("table was not laid out")
	}
	var cell NodeID
	t := p.Tree()
	n := 0
	for id := NodeID(1); int(id) < t.Len(); id++ {
		if t.Kind(id) == NodeText && t.Parent(t.Parent(id)) != NoNode && t.Tag(t.Parent(id)) == "td" {
			if n++; n == 4000 {
				cell = id
				break
			}
		}
	}
	if cell == NoNode {
		b.Fatal("no cell")
	}
	texts := [2]string{"7.50", "8.50"}
	i := 0
	for range warmEdits {
		i ^= 1
		t.SetText(cell, texts[i])
		p.Layout()
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		t.SetText(cell, texts[i])
		p.Layout()
	}
}

// benchTextOwner changes the style of a block that holds text directly, so its
// text boxes follow the new style and its lines break again.
func benchTextOwner(b *testing.B, edit func(*Style)) {
	u := newUITree(b)
	tr := u.p.Tree()
	owner := tr.Parent(u.txt)
	normal := *tr.Style(owner)
	changed := normal
	edit(&changed)
	styles := [2]*Style{&normal, &changed}
	l := NewDisplayList()
	paintFrame(b, u.p, l)
	i := 0
	for range warmEdits {
		i ^= 1
		tr.SetStyle(owner, styles[i])
		paintFrame(b, u.p, l)
	}
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		tr.SetStyle(owner, styles[i])
		paintFrame(b, u.p, l)
	}
}

// BenchmarkFrameTextOwnerStyle changes the padding and alignment of a block
// that holds text.
func BenchmarkFrameTextOwnerStyle(b *testing.B) {
	benchTextOwner(b, func(s *Style) {
		s.Padding[3] = PxLength(12)
		s.TextAlign = TextAlignRight
	})
}

// BenchmarkFrameTextOwnerSpacing changes the padding and letter spacing of a
// block that holds text, which reshapes it with other font features.
func BenchmarkFrameTextOwnerSpacing(b *testing.B) {
	benchTextOwner(b, func(s *Style) {
		s.Padding[3] = PxLength(12)
		s.LetterSpacing = 1
	})
}
