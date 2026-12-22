package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

// wordList is a spelling host with a few known words. It answers at once; a
// host with an operating system service would keep the request and call
// CompleteSpellCheck when the service replies.
type wordList struct {
	page  *onerender.Page
	known map[string]bool
}

func (w *wordList) RequestCheck(req onerender.SpellCheckRequest) bool {
	var wrong []onerender.TextRange
	for _, r := range req.Words {
		if !w.known[req.Text[r.Start:r.End]] {
			wrong = append(wrong, r)
		}
	}
	w.page.CompleteSpellCheck(req, wrong)
	return true
}

func (w *wordList) RequestSuggestions(m onerender.Misspelling, done func([]string)) bool {
	if m.Text == "teh" {
		done([]string{"the"})
		return true
	}
	return false
}

// A page asks its host to check a field when the field gets the focus, draws
// what the host reports, and fixes a word through the editing path.
func ExamplePage_SetSpellingHost() {
	p := examplePage(`<body style="margin:0;font:16px Liberation Sans"><input id=q value="teh cat">`, 300, 100)
	host := &wordList{page: p, known: map[string]bool{"the": true, "cat": true}}
	p.SetSpellingHost(host)

	var q onerender.NodeID
	for id := onerender.NodeID(1); int(id) < p.Tree().Len(); id++ {
		if v, ok := p.Tree().Attr(id, "id"); ok && v == "q" {
			q = id
		}
	}
	p.Focus(q, onerender.FocusOptions{})
	for _, m := range p.Misspellings(q) {
		fmt.Printf("misspelled %q\n", m.Text)
		p.SpellingSuggestions(m, func(s []string) {
			fmt.Println("suggestion:", s[0])
			p.ReplaceMisspelling(m, s[0])
		})
	}
	st, _ := p.State(q)
	fmt.Println("value:", st.Value, "marks:", len(p.Misspellings(q)))
	// Output:
	// misspelled "teh"
	// suggestion: the
	// value: the cat marks: 0
}

// MisspellingRects says where to put a menu for a marked word.
func ExamplePage_MisspellingRects() {
	p := examplePage(`<body style="margin:0;font:20px/20px Liberation Sans"><div contenteditable id=d>teh cat</div>`, 300, 100)
	p.SetSpellingHost(&wordList{page: p, known: map[string]bool{"cat": true}})
	var d onerender.NodeID
	for id := onerender.NodeID(1); int(id) < p.Tree().Len(); id++ {
		if v, ok := p.Tree().Attr(id, "id"); ok && v == "d" {
			d = id
		}
	}
	p.Focus(d, onerender.FocusOptions{})
	p.Focus(onerender.NoNode, onerender.FocusOptions{})
	for _, m := range p.Misspellings(d) {
		rects, ok := p.MisspellingRects(m)
		fmt.Println(m.Text, ok, len(rects), int(rects[0].X), int(rects[0].W+0.5))
	}
	// Output: teh true 1 0 28
}
