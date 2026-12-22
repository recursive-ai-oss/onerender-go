package onerender

import (
	"slices"
	"strings"
	"testing"
)

// Where Chrome stops for Control with an arrow, from the start going right and
// from the end going left; Control+Backspace and Control+Delete remove up to
// the same places. Offsets are in UTF-16 units.
func TestWordMovement(t *testing.T) {
	for _, c := range []struct {
		text        string
		right, left []int
	}{
		{"person0@example.com x", []int{7, 8, 15, 16, 19, 21}, []int{20, 16, 15, 8, 7, 0}},
		{"a.b c:d e'f 3.14 1,000 g_h i-j", []int{1, 2, 3, 5, 6, 7, 11, 16, 22, 26, 28, 29, 30}, []int{29, 28, 27, 23, 17, 12, 8, 6, 5, 4, 2, 1, 0}},
		{"example. Next (par) end...  ", []int{7, 8, 13, 15, 18, 19, 23, 26, 28}, []int{23, 20, 18, 15, 14, 9, 7, 0}},
		{"foo..bar -- __ a._b can’t", []int{3, 5, 8, 11, 14, 16, 19, 25}, []int{20, 16, 15, 12, 9, 5, 3, 0}},
		{"a@b.c/d?e=1 U.S.A.", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 14, 15, 16, 17, 18}, []int{17, 16, 15, 14, 13, 12, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0}},
		{"hi 👍👍 x", []int{2, 7, 9}, []int{8, 3, 0}},
	} {
		n := utf16Len(c.text)
		for _, kind := range []string{"textarea", "host"} {
			doc := `<textarea id=f rows=3 cols=60>` + c.text + `</textarea>`
			if kind == "host" {
				doc = `<div contenteditable id=f style="white-space:pre-wrap">` + c.text + `</div>`
			}
			// press repeats a key from a caret until nothing changes, and
			// records the caret or, for a deletion, the length left.
			press := func(key string, from int) []int {
				p := newTestPage(t, "<meta charset=utf-8>"+doc, 800, 300)
				id := focusHost(t, p, "f")
				var node NodeID
				if kind == "host" {
					node = textNodeWith(t, p, c.text)
					p.SetSelection(TextPosition{node, from}, TextPosition{node, from})
				} else {
					p.SetSelectionRange(id, from, from, false)
				}
				at := func() int {
					deletes := strings.HasSuffix(key, "e")
					if kind == "host" {
						if deletes {
							return utf16Len(strings.ReplaceAll(p.DOMNode(id).TextContent(), "\u00a0", " "))
						}
						_, f, _ := p.Selection()
						return f.Offset
					}
					st, _ := p.State(id)
					if deletes {
						return utf16Len(st.Value)
					}
					return st.SelectionStart
				}
				var got []int
				for last, i := at(), 0; i < 40; i++ {
					keys(p, key)
					v := at()
					if v == last {
						break
					}
					got, last = append(got, v), v
				}
				return got
			}
			if got := press("C-ArrowRight", 0); !slices.Equal(got, c.right) {
				t.Errorf("%s %q right: %v, want %v", kind, c.text, got, c.right)
			}
			if got := press("C-ArrowLeft", n); !slices.Equal(got, c.left) {
				t.Errorf("%s %q left: %v, want %v", kind, c.text, got, c.left)
			}
			if got := press("C-Backspace", n); !slices.Equal(got, c.left) {
				t.Errorf("%s %q backspace: %v, want %v", kind, c.text, got, c.left)
			}
			want := make([]int, len(c.right))
			for i, r := range c.right {
				want[i] = n - r
			}
			if got := press("C-Delete", 0); !slices.Equal(got, want) {
				t.Errorf("%s %q delete: %v, want %v", kind, c.text, got, want)
			}
		}
	}
}
