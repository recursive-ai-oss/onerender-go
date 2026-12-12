package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// largeInteractionPage is 4,000 rows of a paragraph and a button under a sheet
// of 300 rules, a few of which read :hover, :focus-within and :has(:hover).
func largeInteractionPage(geometry bool) string {
	var sb strings.Builder
	sb.WriteString(`<body style="margin:0"><style>.row{height:24px;margin:0;overflow:hidden}p{margin:0}`)
	for i := range 300 {
		fmt.Fprintf(&sb, ".c%d p, div.k%d > p:not(.x%d) { color: #%06x }\n", i, i, i, i*977)
	}
	fmt.Fprintf(&sb, `p:hover{background:#def}.row:focus-within{background:#eee}.row:has(p:hover){%s}button:focus-visible{outline:2px solid blue}</style>`, map[bool]string{true: "border-left:3px solid red", false: "outline:3px solid red"}[geometry])
	for i := range 4000 {
		fmt.Fprintf(&sb, `<div class="row c%d"><p>paragraph %d</p><button id=b%d>b</button></div>`, i%300, i, i)
	}
	return sb.String()
}

// BenchmarkHoverMoveLarge moves the pointer between two rows of a page of
// 8,000 elements under a sheet of 300 rules and runs the frame. Under
// "geometry" the hover of a row also widens its border, so each move lays out
// again; under "paint" it only recolours.
func BenchmarkHoverMoveLarge(b *testing.B) {
	for _, geometry := range []bool{true, false} {
		name := "paint"
		if geometry {
			name = "geometry"
		}
		b.Run(name, func(b *testing.B) {
			p := newTestPage(b, largeInteractionPage(geometry), 800, 600)
			ys := [2]float64{12, 12 + 24*5}
			l := NewDisplayList()
			move := func(i int) {
				p.Pointer(PointerInput{Action: PointerMove, X: 30, Y: ys[i&1]})
				p.Layout()
				paintFrame(b, p, l)
			}
			move(0)
			move(1)
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				i++
				move(i)
			}
		})
	}
}

// BenchmarkFocusMoveLarge moves the focus between two buttons of the same page.
func BenchmarkFocusMoveLarge(b *testing.B) {
	p := newTestPage(b, largeInteractionPage(true), 800, 600)
	ids := [2]NodeID{byID(b, p, "b1"), byID(b, p, "b6")}
	l := NewDisplayList()
	focus := func(i int) {
		p.Focus(ids[i&1], FocusOptions{FromKeyboard: true})
		p.Layout()
		paintFrame(b, p, l)
	}
	focus(0)
	focus(1)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		focus(i)
	}
}

// BenchmarkHitLarge asks which element is under a point of a page of 8,000
// elements that has not changed since the last question.
func BenchmarkHitLarge(b *testing.B) {
	p := newTestPage(b, largeInteractionPage(true), 800, 600)
	ys := [2]float64{12, 12 + 24*5}
	var want [2]NodeID
	for i := range ys {
		if want[i] = p.ElementFromPoint(30, ys[i]); want[i] == 0 {
			b.Fatal("nothing under the point")
		}
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		if p.ElementFromPoint(30, ys[i&1]) != want[i&1] {
			b.Fatal("the answer changed")
		}
	}
}
