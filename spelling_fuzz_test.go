package onerender

import (
	"strings"
	"testing"
)

// answerHost answers every request with the ranges a fuzz input names, in
// no order and whether or not they fit the text.
type answerHost struct {
	p      *Page
	data   []byte
	defer_ []SpellCheckRequest
}

func (h *answerHost) RequestCheck(req SpellCheckRequest) bool {
	var rs []TextRange
	for i := 0; i+1 < len(h.data); i += 2 {
		rs = append(rs, TextRange{int(int8(h.data[i])) * 3, int(int8(h.data[i+1])) * 3})
	}
	if len(h.data)%3 == 0 {
		h.defer_ = append(h.defer_, req)
		return true
	}
	h.p.CompleteSpellCheck(req, rs)
	return len(h.data)%2 == 0
}

func (h *answerHost) RequestSuggestions(m Misspelling, done func([]string)) bool {
	done([]string{m.Text, ""})
	return true
}

// FuzzSpellingAnswers has a host answer with arbitrary ranges, in any order
// and late: nothing panics, the marks stay sorted and inside their text, and
// the page still lays out and paints.
func FuzzSpellingAnswers(f *testing.F) {
	f.Add([]byte{0, 3, 4, 8}, "teh cat\nsecond line")
	f.Add([]byte{255, 3, 1, 1, 200, 100}, "h\u00e9llo w\u00f6rld \U0001f600 x")
	f.Add([]byte{0, 100, 0, 100, 5, 2}, "")
	f.Fuzz(func(t *testing.T, data []byte, text string) {
		if len(text) > 400 || len(data) > 64 || strings.ContainsAny(text, "<>&\x00\r") {
			return
		}
		p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=a rows=4 cols=30></textarea><div id=h contenteditable><p>`+text+`</p></div>`, 400, 300)
		h := &answerHost{p: p, data: data}
		p.SetSpellingHost(h)
		a := byID(t, p, "a")
		p.Focus(a, FocusOptions{})
		p.InsertText(text)
		focusHost(t, p, "h")
		for _, r := range h.defer_ {
			p.CompleteSpellCheck(r, []TextRange{{0, len(r.Text)}, {len(r.Text) / 2, len(r.Text)}})
		}
		l := NewDisplayList()
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for _, id := range []NodeID{a, byID(t, p, "h")} {
			prev := map[int]int{}
			for _, m := range p.Misspellings(id) {
				if m.Start < 0 || m.End <= m.Start || m.End > len(m.Text)+m.Start {
					t.Fatalf("bad mark %+v", m)
				}
				if e, ok := prev[m.Paragraph]; ok && m.Start < e {
					t.Fatalf("overlapping marks %+v", m)
				}
				prev[m.Paragraph] = m.End
				p.ReplaceMisspelling(m, "zz")
				break
			}
		}
	})
}

func BenchmarkSpellingThousandParagraphs(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable>`)
	for i := 0; i < 1000; i++ {
		sb.WriteString("<p>the quik brown fox jumps over teh lazy dog</p>")
	}
	p := newTestPage(b, sb.String(), 600, 400)
	h := newDictHost(p, "the brown fox jumps over lazy dog")
	focusHost(b, p, "h")
	if len(h.reqs) != 1000 || len(p.Misspellings(byID(b, p, "h"))) != 2000 {
		b.Fatalf("requests %d, marks %d", len(h.reqs), len(p.Misspellings(byID(b, p, "h"))))
	}
	b.Run("edit", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			p.InsertText("x")
		}
	})
	b.Run("recheck-all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			p.InvalidateSpelling()
		}
	})
}
