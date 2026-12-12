package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// stateSheet reads hover, active and focus at the styled element, on an
// ancestor, on a preceding sibling and inside :has(), and changes both paint
// and geometry.
var stateSheet = []string{
	".row:hover { background-color: #def; outline: 1px solid red }",
	".row:hover p { color: red }",
	".row:hover + .row { color: purple }",
	".row:has(button:hover) { outline: 3px solid green }",
	"button:focus { outline: 2px solid blue; margin-left: 4px }",
	"button:focus-visible { padding-right: 6px }",
	".row:focus-within { background-color: #ffd }",
	".row:focus-within p { font-weight: bold }",
	"button:active { padding-top: 5px }",
	"p::before:hover { color: teal }",
	".row:not(:hover) > button { color: gray }",
}

// interactionSignature lists geometry and a few resolved values of every
// element, enough to tell any rule of stateSheet having applied.
func interactionSignature(p *Page) string {
	var sb strings.Builder
	sb.WriteString(dumpGeometry(p))
	t := p.Tree()
	var walk func(id NodeID)
	walk = func(id NodeID) {
		if t.Kind(id) == NodeElement {
			for _, prop := range []string{"color", "background-color", "font-weight", "outline-width", "border-left-width", "padding-left", "margin-top"} {
				v, _ := p.ResolvedValue(id, "", prop)
				sb.WriteString(v + ";")
			}
			sb.WriteByte('\n')
		}
		for c := t.FirstChild(id); c != NoNode; c = t.NextSibling(c) {
			walk(c)
		}
	}
	if r := t.Root(); r != NoNode {
		walk(r)
	}
	return sb.String()
}

// TestInteractionMovesEqualFreshPage moves the pointer and the focus over a
// page at random and compares the incrementally restyled page with a page
// that is loaded afresh and put in the same state.
func TestInteractionMovesEqualFreshPage(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 4
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(seed)))
		var sb strings.Builder
		sb.WriteString(`<body style="margin:0"><style>.row{height:30px;margin:0;overflow:hidden}p{margin:0;display:inline-block}`)
		for _, rule := range stateSheet {
			if r.Intn(4) != 0 {
				sb.WriteString(rule + "\n")
			}
		}
		sb.WriteString(`</style>`)
		const rows = 12
		for i := range rows {
			fmt.Fprintf(&sb, `<div class=row><p>paragraph %d</p> <button id=b%d>b</button></div>`, i, i)
		}
		src := sb.String()
		p := newTestPage(t, src, 400, 300)
		var hx, hy float64 = -1, -1
		focus, fromKey := -1, false
		for step := range 25 {
			switch r.Intn(3) {
			case 0:
				hx, hy = float64(r.Intn(60)), float64(r.Intn(rows*30))
				p.Pointer(PointerInput{Action: PointerMove, X: hx, Y: hy})
			case 1:
				// Focusing the element that already has focus changes nothing, not
				// even how it got it.
				if f := r.Intn(rows); f != focus {
					focus, fromKey = f, r.Intn(2) == 0
				}
				p.Focus(byID(t, p, fmt.Sprintf("b%d", focus)), FocusOptions{FromKeyboard: fromKey})
			case 2:
				p.Blur()
				focus = -1
			}
			p.Layout()
			fresh := newTestPage(t, src, 400, 300)
			if hx >= 0 {
				fresh.Pointer(PointerInput{Action: PointerMove, X: hx, Y: hy})
			}
			if focus >= 0 {
				fresh.Focus(byID(t, fresh, fmt.Sprintf("b%d", focus)), FocusOptions{FromKeyboard: fromKey})
			}
			fresh.Layout()
			if a, b := interactionSignature(p), interactionSignature(fresh); a != b {
				t.Fatalf("seed %d step %d: moved page differs from a fresh one:\n%s", seed, step, firstDiff(a, b))
			}
		}
	}
}
