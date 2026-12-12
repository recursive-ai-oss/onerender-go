package onerender

import (
	"fmt"
	"html"
	"math/rand"
	"strings"
	"testing"
)

// TestHardLinesEditableEqualsFresh types, breaks lines and deletes in a long
// contenteditable block of preformatted text and compares every state with a
// fresh page of the edited markup laid out by the general layout.
func TestHardLinesEditableEqualsFresh(t *testing.T) {
	seeds := 6
	if testing.Short() {
		seeds = 3
	}
	spaces := []string{"pre-wrap", "pre", "pre-line"}
	for s := 0; s < seeds; s++ {
		ws := spaces[s%len(spaces)]
		t.Run(fmt.Sprintf("%s/%d", ws, s), func(t *testing.T) {
			r := rand.New(rand.NewSource(int64(91 + s)))
			text := randomPreText(r, 5000, true)
			src := func(inner string) string {
				return fmt.Sprintf(`<meta charset=utf-8><body style="margin:0;font:16px Liberation Sans"><div id=h contenteditable style="width:240px;white-space:%s">%s</div>`, ws, inner)
			}
			p := newTestPage(t, src(html.EscapeString(text)), 800, 600)
			h := byID(t, p, "h")
			p.Focus(h, FocusOptions{FromKeyboard: true})
			for step := 0; step < 30; step++ {
				tn := p.Tree().FirstChild(h)
				if tn == NoNode || p.Tree().Kind(tn) != NodeText {
					break
				}
				cur := p.Tree().Text(tn)
				at := r.Intn(utf16Len(cur) + 1)
				p.SetSelection(TextPosition{Node: tn, Offset: at}, TextPosition{Node: tn, Offset: at})
				switch r.Intn(5) {
				case 0:
					p.KeyDown(KeyInput{Key: "Enter"})
				case 1:
					p.KeyDown(KeyInput{Key: "Backspace"})
				case 2:
					p.InsertText(randomPreText(r, 20+r.Intn(200), true))
				default:
					p.InsertText("x")
				}
				p.Layout()
				inner := p.DOMNode(h).InnerHTML()
				hardLinesDisabled = true
				fresh := newTestPage(t, src(inner), 800, 600)
				hardLinesDisabled = false
				if a, b := dumpLineFragments(p), dumpLineFragments(fresh); a != b {
					t.Fatalf("step %d: incremental host differs from a fresh page of %.80q\n%s", step, inner, firstDiff(a, b))
				}
			}
		})
	}
}

// TestPlainSourceMapEqualsGeneral checks the shortcut source map against the
// general one for text it applies to.
func TestPlainSourceMapEqualsGeneral(t *testing.T) {
	p := newTestPage(t, `<body>x`, 100, 100)
	st := &Style{}
	r := rand.New(rand.NewSource(8))
	for _, mode := range []WhiteSpaceCollapse{WhiteSpaceCollapsePreserve, WhiteSpaceCollapseBreakSpaces, WhiteSpaceCollapsePreserveBreaks} {
		st.Collapse = mode
		taken := 0
		for i := 0; i < 400; i++ {
			text := randomPreText(r, r.Intn(300), i%2 == 0)
			if i%4 == 3 {
				// Words with single spaces or tabs between them, and line breaks.
				var sb strings.Builder
				for w := r.Intn(40); w > 0; w-- {
					sb.WriteString([]string{"ab", "x", "line", "w\u00e9", "\U0001F600"}[r.Intn(5)])
					sb.WriteString([]string{" ", "\t", "\n", "\n\n"}[r.Intn(4)])
					if sb.Len() > 0 && r.Intn(5) == 0 {
						sb.WriteString("z")
					}
				}
				text = sb.String()
			}
			got, ok := p.plainSourceMap(text, st)
			if !ok {
				if mode == WhiteSpaceCollapsePreserveBreaks {
					continue
				}
				t.Fatalf("%q: shortcut declined", text)
			}
			taken++
			want := textSourceMap(text, st, textFlags(false, true))
			if len(got) != len(want) {
				t.Fatalf("%q: %d entries, want %d", text, len(got), len(want))
			}
			for k := range want {
				if got[k] != want[k] {
					t.Fatalf("%q: entry %d is %d, want %d", text, k, got[k], want[k])
				}
			}
		}
		if taken < 30 {
			t.Fatalf("mode %d: the shortcut applied to only %d texts", mode, taken)
		}
	}
}
