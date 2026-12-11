package onerender

import (
	"strings"
	"testing"
)

func longSpellPage(t *testing.T, n int) (*Page, *dictHost) {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable style="width:300px">`)
	for i := 0; i < n; i++ {
		sb.WriteString("<p>teh cat sat</p>")
	}
	sb.WriteString("</div>")
	p := newTestPage(t, sb.String(), 400, 300)
	h := newDictHost(p, "cat sat")
	h.async = true
	focusHost(t, p, "h")
	return p, h
}

// Answering the paragraphs of a long text costs a step per answer, not a
// walk over every paragraph for each one, and an answer that leaves a
// paragraph's marks as they were changes nothing the painter reads.
func TestSpellingLongTextAnswersInLinearWork(t *testing.T) {
	const n = 1500
	p, h := longSpellPage(t, n)
	if len(h.queue) != n {
		t.Fatalf("%d requests, want %d", len(h.queue), n)
	}
	gen := p.spellGen
	h.flush()
	if p.spell.probes > 2*n {
		t.Errorf("%d paragraphs examined for %d answers", p.spell.probes, n)
	}
	if p.spellGen == gen {
		t.Error("answers with new marks did not change the marks")
	}
	// The same answers again for the same text: nothing changes.
	p.InvalidateSpelling()
	gen = p.spellGen
	q := h.queue
	h.queue = nil
	if len(q) != n {
		t.Fatalf("%d requests after invalidation, want %d", len(q), n)
	}
	for _, r := range q {
		if !p.CompleteSpellCheck(r, h.answer(r)) {
			t.Fatal("answer refused")
		}
	}
	if p.spellGen != gen {
		t.Error("answers that leave every paragraph's marks as they were changed the marks")
	}
	if got := len(p.spellMarks()); got != n {
		t.Errorf("%d marked text nodes, want %d", got, n)
	}
}
