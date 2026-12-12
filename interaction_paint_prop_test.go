package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// paintStateSheet reads hover, active and focus and changes only what layout
// never reads: colours, outlines, opacity and shadows.
var paintStateSheet = []string{
	".row:hover { background-color: #def; outline: 1px solid red }",
	".row:hover p { color: red }",
	".row:has(button:hover) { outline: 3px solid green }",
	"button:hover { background-color: #fdd; color: navy }",
	"button:focus { outline: 2px solid blue }",
	"button:focus-visible { outline-offset: 3px; outline-color: purple }",
	".row:focus-within { background-color: #ffd }",
	"input:hover { background-color: #efe }",
	"input:focus { outline: 2px dashed orange }",
	"select:hover { color: maroon }",
	"button:active { opacity: .5 }",
	".row:not(:hover) > button { color: gray }",
}

// TestPaintOnlyInteractionOverControlsEqualsFreshPage moves the pointer and
// the focus over rows of text and form controls under rules that only
// recolour, and checks the kept page against a page loaded afresh in the same
// state: geometry, what is drawn, and what each point hits.
func TestPaintOnlyInteractionOverControlsEqualsFreshPage(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 5
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(seed)))
		var sb strings.Builder
		sb.WriteString(`<body style="margin:0"><style>.row{height:30px;margin:0;overflow:hidden}p{margin:0;display:inline-block}`)
		for _, rule := range paintStateSheet {
			if r.Intn(4) != 0 {
				sb.WriteString(rule + "\n")
			}
		}
		sb.WriteString(`</style>`)
		const rows = 12
		for i := range rows {
			fmt.Fprintf(&sb, `<div class=row><p>paragraph %d</p> <button id=b%d>b</button><input id=i%d value=v><input type=checkbox id=c%d><select id=s%d><option>one</select></div>`, i, i, i, i, i)
		}
		src := sb.String()
		p := newTestPage(t, src, 400, 300)
		var hx, hy float64 = -1, -1
		focus, fromKey := "", false
		for step := range 30 {
			switch r.Intn(3) {
			case 0:
				hx, hy = float64(r.Intn(200)), float64(r.Intn(rows*30))
				p.Pointer(PointerInput{Action: PointerMove, X: hx, Y: hy})
			case 1:
				f := fmt.Sprintf("%c%d", "bics"[r.Intn(4)], r.Intn(rows))
				if f != focus {
					focus, fromKey = f, r.Intn(2) == 0
				}
				p.Focus(byID(t, p, focus), FocusOptions{FromKeyboard: fromKey})
			case 2:
				p.Blur()
				focus = ""
			}
			p.Layout()
			got := paintList(t, p)
			fresh := newTestPage(t, src, 400, 300)
			if hx >= 0 {
				fresh.Pointer(PointerInput{Action: PointerMove, X: hx, Y: hy})
			}
			if focus != "" {
				fresh.Focus(byID(t, fresh, focus), FocusOptions{FromKeyboard: fromKey})
			}
			fresh.Layout()
			want := paintList(t, fresh)
			if a, b := interactionSignature(p), interactionSignature(fresh); a != b {
				t.Fatalf("seed %d step %d: moved page differs from a fresh one:\n%s", seed, step, firstDiff(a, b))
			}
			if msg := sameDrawing(got, want); msg != "" {
				t.Fatalf("seed %d step %d: paint differs from a fresh page: %s", seed, step, msg)
			}
			for range 10 {
				x, y := float64(r.Intn(300)), float64(r.Intn(rows*30))
				if a, b := fmt.Sprint(p.ElementsFromPoint(x, y)), fmt.Sprint(fresh.ElementsFromPoint(x, y)); a != b {
					t.Fatalf("seed %d step %d: hits at (%v, %v) are %s, a fresh page's %s", seed, step, x, y, a, b)
				}
			}
		}
	}
}

// A hover or focus that only recolours a page with form controls lays
// nothing out again and keeps the hit items.
func TestPaintOnlyInteractionKeepsLayoutWithControls(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><style>.row{height:30px}.row:hover{background:#def}button:hover{background:#fdd}button:focus-visible{outline:2px solid blue}</style>`)
	for i := range 20 {
		fmt.Fprintf(&sb, `<div class=row><p>row %d</p><button id=b%d>b</button><input type=checkbox></div>`, i, i)
	}
	p := newTestPage(t, sb.String(), 400, 300)
	p.Pointer(PointerInput{Action: PointerMove, X: 5, Y: 5})
	p.Layout()
	gen := p.hitGen
	for _, y := range []float64{65, 125, 5} {
		p.Pointer(PointerInput{Action: PointerMove, X: 5, Y: y})
		p.Layout()
		if p.hitGen != gen {
			t.Fatalf("a pointer move to y=%v changed the hit generation", y)
		}
	}
	p.Focus(byID(t, p, "b3"), FocusOptions{FromKeyboard: true})
	p.Layout()
	if p.hitGen != gen {
		t.Fatal("a focus move changed the hit generation")
	}
}
