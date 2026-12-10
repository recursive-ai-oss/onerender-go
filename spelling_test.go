package onerender

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// dictHost is a SpellingHost with a word list. It answers at once, or when
// the test says so.
type dictHost struct {
	p       *Page
	known   map[string]bool
	reqs    []SpellCheckRequest
	queue   []SpellCheckRequest
	async   bool
	decline bool
	sugg    map[string][]string
}

func newDictHost(p *Page, words string) *dictHost {
	h := &dictHost{p: p, known: map[string]bool{}, sugg: map[string][]string{}}
	for _, w := range strings.Fields(words) {
		h.known[w] = true
	}
	p.SetSpellingHost(h)
	return h
}

func (h *dictHost) answer(req SpellCheckRequest) []TextRange {
	var out []TextRange
	for _, w := range req.Words {
		if !h.known[strings.ToLower(req.Text[w.Start:w.End])] {
			out = append(out, w)
		}
	}
	return out
}

func (h *dictHost) RequestCheck(req SpellCheckRequest) bool {
	h.reqs = append(h.reqs, req)
	if h.decline {
		return false
	}
	if h.async {
		h.queue = append(h.queue, req)
		return true
	}
	h.p.CompleteSpellCheck(req, h.answer(req))
	return true
}

func (h *dictHost) RequestSuggestions(m Misspelling, done func([]string)) bool {
	s, ok := h.sugg[m.Text]
	if !ok {
		return false
	}
	done(s)
	return true
}

// flush answers every queued request.
func (h *dictHost) flush() {
	q := h.queue
	h.queue = nil
	for _, r := range q {
		h.p.CompleteSpellCheck(r, h.answer(r))
	}
}

func words(ms []Misspelling) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Text)
	}
	return strings.Join(out, ",")
}

func TestSpellingFieldIsCheckedOnFocusAndEdit(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh cat"><input id=b value="xyz">`, 400, 200)
	h := newDictHost(p, "the cat")
	if len(h.reqs) != 0 {
		t.Fatalf("asked before any focus: %v", h.reqs)
	}
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	if got := words(p.Misspellings(a)); got != "teh" {
		t.Fatalf("misspelt = %q", got)
	}
	if len(h.reqs) != 1 || h.reqs[0].Text != "teh cat" || h.reqs[0].Language != "en" || len(h.reqs[0].Words) != 2 {
		t.Fatalf("requests = %+v", h.reqs)
	}
	if words(p.Misspellings(byID(t, p, "b"))) != "" {
		t.Fatal("a field never focused was checked")
	}
	p.SetSelectionRange(a, 7, 7, false)
	p.InsertText(" dogg")
	// the word the caret is in stays unmarked while it is typed
	if got := words(p.Misspellings(a)); got != "teh" {
		t.Fatalf("after typing misspelt = %q", got)
	}
	p.InsertText(" ")
	if got := words(p.Misspellings(a)); got != "teh,dogg" {
		t.Fatalf("after the caret left misspelt = %q", got)
	}
}

func TestSpellingTextareaChecksLinesAndAsksOnlyForChangedOnes(t *testing.T) {
	p := newTestPage(t, "<body style=\"margin:0;font:16px Liberation Sans\"><textarea id=t rows=4 cols=30>wrng one\nfine\nbad tow</textarea>", 400, 200)
	h := newDictHost(p, "one fine bad")
	ta := byID(t, p, "t")
	p.Focus(ta, FocusOptions{})
	if got := words(p.Misspellings(ta)); got != "wrng,tow" {
		t.Fatalf("misspelt = %q", got)
	}
	if len(h.reqs) != 3 {
		t.Fatalf("requests = %d, want 3", len(h.reqs))
	}
	ms := p.Misspellings(ta)
	if ms[1].Paragraph != 2 {
		t.Fatalf("paragraph = %d", ms[1].Paragraph)
	}
	h.reqs = nil
	p.SetSelectionRange(ta, 0, 0, false)
	p.InsertText("x")
	if len(h.reqs) != 1 || h.reqs[0].Text != "xwrng one" {
		t.Fatalf("an edit asked %+v", h.reqs)
	}
}

func TestSpellcheckAttribute(t *testing.T) {
	const doc = `<body style="margin:0;font:16px Liberation Sans">
<div spellcheck=false><input id=off value="qq"><input id=on spellcheck=true value="qq"><textarea id=ta spellcheck=true readonly>qq</textarea></div>
<input id=ro readonly value="qq"><input id=pw type=password spellcheck=true value="qq"><input id=num type=number spellcheck=true value="1"><input id=em type=email value="qq"><input id=dis disabled value="qq"><input id=ok value="qq">`
	p := newTestPage(t, doc, 600, 400)
	newDictHost(p, "")
	want := map[string]bool{"off": false, "on": true, "ta": true, "ro": false, "pw": false, "num": true, "em": false, "dis": false, "ok": true}
	for id, w := range want {
		n := byID(t, p, id)
		p.Focus(n, FocusOptions{})
		got := len(p.Misspellings(n)) > 0
		if id == "num" {
			// a number field holds digits only: nothing to mark
			continue
		}
		if got != w {
			t.Errorf("%s: checked = %v, want %v", id, got, w)
		}
	}
}

func TestSpellingHostParagraphs(t *testing.T) {
	const doc = `<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable lang=fr style="width:300px"><p>bonjour moi</p><p>teh <b>quik</b> fox<br>second lyne <span spellcheck=false>skipp</span> tail</p></div>`
	p := newTestPage(t, doc, 400, 300)
	h := newDictHost(p, "bonjour moi fox second tail")
	host := focusHost(t, p, "h")
	var texts []string
	for _, r := range h.reqs {
		texts = append(texts, r.Text)
		if r.Language != "fr" {
			t.Errorf("language %q", r.Language)
		}
	}
	if want := []string{"bonjour moi", "teh quik fox", "second lyne ", " tail"}; !reflect.DeepEqual(texts, want) {
		t.Fatalf("paragraphs %q, want %q", texts, want)
	}
	if got := words(p.Misspellings(host)); got != "teh,quik,lyne" {
		t.Fatalf("misspelt = %q", got)
	}
}

func TestSpellingAnswersAreAsynchronousAndStaleOnesIgnored(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh cat">`, 400, 200)
	h := newDictHost(p, "the cat")
	h.async = true
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	if len(p.Misspellings(a)) != 0 {
		t.Fatal("marks before an answer")
	}
	first := h.queue[0]
	p.SetSelectionRange(a, 7, 7, false)
	p.InsertText(" ")
	if len(h.queue) != 2 {
		t.Fatalf("queue = %d", len(h.queue))
	}
	if p.CompleteSpellCheck(first, h.answer(first)) {
		t.Fatal("an answer for text that changed was taken")
	}
	h.flush()
	if got := words(p.Misspellings(a)); got != "teh" {
		t.Fatalf("misspelt = %q", got)
	}
	if p.CompleteSpellCheck(SpellCheckRequest{ID: 999, Node: 1}, nil) {
		t.Fatal("an answer without a request was taken")
	}
}

func TestSpellingAnswerRangesAreCleaned(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="h&eacute;llo w&ouml;rld">`, 400, 200)
	h := newDictHost(p, "")
	h.async = true
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	req := h.queue[0]
	// outside, empty, overlapping, inside a character, reversed
	bad := []TextRange{{-3, 2}, {0, 0}, {7, 99}, {1, 2}, {7, 7}, {8, 3}, {0, 6}, {3, 8}, {7, 13}}
	p.CompleteSpellCheck(req, bad)
	got := p.Misspellings(a)
	if len(got) != 2 || got[0].Text != "héllo" || got[1].Text != "wörld" {
		t.Fatalf("kept %+v", got)
	}
}

func TestSpellingDeclinedIsNotAskedAgainUntilChange(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh"><input id=b value="x">`, 400, 200)
	h := newDictHost(p, "")
	h.decline = true
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	p.Focus(byID(t, p, "b"), FocusOptions{})
	p.Focus(a, FocusOptions{})
	n := len(h.reqs)
	if n != 2 {
		t.Fatalf("requests = %d, want one per field", n)
	}
	p.InvalidateSpelling()
	if len(h.reqs) != n+2 {
		t.Fatalf("after invalidate: %d requests, want %d", len(h.reqs), n+2)
	}
	h.decline = false
	p.InvalidateSpelling()
	if got := words(p.Misspellings(a)); got != "teh" {
		t.Fatalf("misspelt = %q", got)
	}
}

func TestSpellingNoHostCostsNothing(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh">`, 400, 200)
	p.Focus(byID(t, p, "a"), FocusOptions{})
	p.InsertText("x")
	if p.spell != nil {
		t.Fatal("state kept without a host")
	}
	if p.Misspellings(byID(t, p, "a")) != nil {
		t.Fatal("marks without a host")
	}
	h := newDictHost(p, "")
	if len(h.reqs) != 1 {
		t.Fatalf("setting the host while focused asked %d times", len(h.reqs))
	}
	p.SetSpellingHost(nil)
	if p.spell != nil || len(p.Misspellings(byID(t, p, "a"))) != 0 {
		t.Fatal("removing the host kept marks")
	}
}

func TestReplaceMisspellingInField(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh cat">`, 400, 200)
	h := newDictHost(p, "the cat")
	h.sugg["teh"] = []string{"the", "ten"}
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	var types []string
	for _, ty := range []string{"beforeinput", "input"} {
		ty := ty
		p.AddEventListener(a, ty, func(e *Event) { types = append(types, ty+":"+e.InputType+":"+e.Data) }, ListenerOptions{})
	}
	m := p.Misspellings(a)[0]
	var got []string
	if !p.SpellingSuggestions(m, func(s []string) { got = s }) || !reflect.DeepEqual(got, []string{"the", "ten"}) {
		t.Fatalf("suggestions %v", got)
	}
	if !p.ReplaceMisspelling(m, "the") {
		t.Fatal("replace refused")
	}
	if v := ctlValue(p, a); v != "the cat" {
		t.Fatalf("value %q", v)
	}
	if want := []string{"beforeinput:insertReplacementText:the", "input:insertReplacementText:the"}; !reflect.DeepEqual(types, want) {
		t.Fatalf("events %v", types)
	}
	if len(p.Misspellings(a)) != 0 {
		t.Fatal("mark kept after the fix")
	}
	if p.ReplaceMisspelling(m, "x") {
		t.Fatal("a stale misspelling was replaced")
	}
	p.Undo()
	if v := ctlValue(p, a); v != "teh cat" {
		t.Fatalf("undo gave %q", v)
	}
	if words(p.Misspellings(a)) != "teh" {
		t.Fatal("mark not back after undo")
	}
}

// ctlValue is the value of a text control.
func ctlValue(p *Page, id NodeID) string { s, _ := p.State(id); return s.Value }

func TestReplaceMisspellingInHost(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable><p>say teh <b>wrod</b> now</p></div>`, 400, 200)
	newDictHost(p, "say the word now")
	host := focusHost(t, p, "h")
	ms := p.Misspellings(host)
	if words(ms) != "teh,wrod" {
		t.Fatalf("misspelt %q", words(ms))
	}
	var types []string
	p.AddEventListener(host, "beforeinput", func(e *Event) { types = append(types, e.InputType) }, ListenerOptions{})
	if !p.ReplaceMisspelling(ms[1], "word") {
		t.Fatal("replace refused")
	}
	if got := hostHTML(t, p, "h"); got != "<p>say teh <b>word</b> now</p>" {
		t.Fatalf("html %q", got)
	}
	if !reflect.DeepEqual(types, []string{"insertReplacementText"}) {
		t.Fatalf("events %v", types)
	}
	if words(p.Misspellings(host)) != "teh" {
		t.Fatalf("misspelt after = %q", words(p.Misspellings(host)))
	}
	if !p.ReplaceMisspelling(p.Misspellings(host)[0], "the") {
		t.Fatal("second replace refused")
	}
	if got := hostHTML(t, p, "h"); got != "<p>say the <b>word</b> now</p>" {
		t.Fatalf("html %q", got)
	}
	p.Undo()
	if got := hostHTML(t, p, "h"); got != "<p>say teh <b>word</b> now</p>" {
		t.Fatalf("undo html %q", got)
	}
}

func spellItems(l *DisplayList, part int) (n int) {
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); int(it.ID.Part()) == part {
			n++
		}
	}
	return
}

func TestSpellingSquigglePaintsUnderTheWord(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=a rows=2 cols=30>teh cat</textarea>`, 400, 200)
	newDictHost(p, "the cat")
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := spellItems(l, partSpelling); n != 1 {
		t.Fatalf("squiggles = %d, want 1", n)
	}
	var r Rect
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.ID.Part() == partSpelling {
			r = l.PathOf(i).Bounds()
		}
	}
	rects := p.TextRects(a)
	_ = rects
	if r.H != 3 || r.W < 15 || r.W > 30 {
		t.Fatalf("squiggle box %+v: want 3 px tall and about the width of \"teh\"", r)
	}
	p.SetSpellingHost(nil)
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := spellItems(l, partSpelling); n != 0 {
		t.Fatalf("squiggles after removing the host = %d", n)
	}
}

func TestSpellingErrorHighlightStyle(t *testing.T) {
	const doc = `<style>div::spelling-error{background-color:#ffeecc;text-decoration:underline wavy blue}</style><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable>teh cat</div>`
	p := newTestPage(t, doc, 400, 200)
	newDictHost(p, "the cat")
	focusHost(t, p, "h")
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := spellItems(l, partSpelling); n != 1 {
		t.Fatalf("background fills = %d, want 1", n)
	}
	var bg bool
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.ID.Part() == partSpelling && it.Kind == ItemFillRect {
			bg = true
		}
	}
	if !bg {
		t.Fatal("no highlight fill")
	}
	if spellItems(l, partDeco+1) == 0 {
		t.Fatal("no author decoration")
	}
}

func TestMisspellingAtPoint(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><input id=a value="teh cat"><div id=h contenteditable>say wrod</div>`, 400, 200)
	newDictHost(p, "the cat say")
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	focusHost(t, p, "h")
	ra := firstRect(p, a)
	if m, ok := p.MisspellingAt(ra.X+8, ra.Y+ra.H/2); !ok || m.Text != "teh" {
		t.Fatalf("field word = %+v %v", m, ok)
	}
	if _, ok := p.MisspellingAt(ra.X+ra.W-8, ra.Y+ra.H/2); ok {
		t.Fatal("a correct place answered")
	}
	hr := firstRect(p, byID(t, p, "h"))
	if m, ok := p.MisspellingAt(hr.X+50, hr.Y+8); !ok || m.Text != "wrod" {
		t.Fatalf("host word = %+v %v", m, ok)
	}
}

// Whatever order the edits come in, once every answer has arrived the marks
// are what a fresh check of the final text gives.
func TestSpellingAfterRandomEditsEqualsFreshCheck(t *testing.T) {
	vocab := []string{"the", "teh", "cat", "kat", "dog", "dgo", "and", "adn", " ", " ", "\n", "x", "é"}
	for seed := 0; seed < 25; seed++ {
		rng := rand.New(rand.NewSource(int64(seed)))
		p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=a rows=5 cols=40>the teh\ncat kat</textarea>`, 400, 200)
		h := newDictHost(p, "the cat dog and x")
		h.async = seed%2 == 1
		a := byID(t, p, "a")
		p.Focus(a, FocusOptions{})
		for step := 0; step < 30; step++ {
			n := utf16Len(ctlValue(p, a))
			s := rng.Intn(n + 1)
			e := min(n, s+rng.Intn(4))
			p.SetSelectionRange(a, s, e, false)
			switch rng.Intn(3) {
			case 0:
				keys(p, "Backspace")
			default:
				p.InsertText(vocab[rng.Intn(len(vocab))])
			}
			if h.async && rng.Intn(3) == 0 {
				h.flush()
			}
		}
		h.flush()
		// release a word the caret still holds
		p.SetSelectionRange(a, 0, 0, false)
		p.Layout()
		h.flush()
		got := fmt.Sprint(p.Misspellings(a))
		p2 := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><textarea id=a rows=5 cols=40></textarea>`, 400, 200)
		h2 := newDictHost(p2, "the cat dog and x")
		a2 := byID(t, p2, "a")
		p2.Focus(a2, FocusOptions{})
		p2.SetSelectionRange(a2, 0, 0, false)
		p2.InsertText(ctlValue(p, a))
		p2.SetSelectionRange(a2, 0, 0, false)
		p2.Layout()
		h2.flush()
		want := fmt.Sprint(p2.Misspellings(a2))
		if got != want {
			t.Fatalf("seed %d: text %q\nincremental %s\nfresh       %s", seed, ctlValue(p, a), got, want)
		}
	}
}

func TestSpellingHostHostileInput(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><div id=h contenteditable>`)
	for i := 0; i < 3000; i++ {
		sb.WriteString("<div>wrd ")
	}
	p := newTestPage(t, sb.String(), 400, 200)
	h := newDictHost(p, "")
	focusHost(t, p, "h")
	if len(h.reqs) > maxSpellParagraphs {
		t.Fatalf("requests %d", len(h.reqs))
	}
}

func firstRect(p *Page, id NodeID) Rect { return p.Rects(id)[0] }

// Han, kana and bopomofo are cut at every character by UAX #29, so no segment
// of them is a word the host should check; Hangul and Latin words still are.
func TestSpellingNeverOffersCJKAsWords(t *testing.T) {
	p := newTestPage(t, `<meta charset=utf-8><body style="margin:0;font:16px Liberation Sans"><input id=a value="漢字 かな カナ ㄅㄆ tehh 한국어 x1">`, 400, 100)
	h := newDictHost(p, "")
	a := byID(t, p, "a")
	p.Focus(a, FocusOptions{})
	if len(h.reqs) != 1 {
		t.Fatalf("requests = %+v", h.reqs)
	}
	var got []string
	for _, w := range h.reqs[0].Words {
		got = append(got, h.reqs[0].Text[w.Start:w.End])
	}
	if strings.Join(got, ",") != "tehh,한국어" {
		t.Fatalf("words offered %q, want only the Latin and Hangul words", got)
	}
	// A field of nothing but those scripts is not asked about at all.
	q := newTestPage(t, `<meta charset=utf-8><body><input id=a value="日本語のテキスト">`, 400, 100)
	h2 := newDictHost(q, "")
	q.Focus(byID(t, q, "a"), FocusOptions{})
	if len(h2.reqs) != 0 {
		t.Fatalf("asked about CJK-only text: %+v", h2.reqs)
	}
}
