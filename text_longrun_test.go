package onerender

import (
	"math/rand"
	"strings"
	"testing"
)

// TestLongRunShapesInPieces checks that a keystroke in a long input shapes
// only the piece it touches: the pieces of the rest are kept.
func TestLongRunShapesInPieces(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><input id=t style="width:600px" value="`+longValue()+`">`, 800, 200)
	in := byID(t, p, "t")
	p.Focus(in, FocusOptions{FromKeyboard: true})
	p.SetSelectionRange(in, 10000, 10000, false)
	p.InsertText("x")
	p.Layout()
	before := p.ts.shapedBytes
	p.InsertText("y")
	p.Layout()
	if n := p.ts.shapedBytes - before; n > 4096 {
		t.Fatalf("a keystroke shaped %d bytes, want only the piece it touched", n)
	}
}

// longValue is 20,000 characters of random words.
func longValue() string {
	r := rand.New(rand.NewSource(5))
	var sb strings.Builder
	for sb.Len() < 20000 {
		for n := 2 + r.Intn(8); n > 0; n-- {
			sb.WriteByte(byte('a' + r.Intn(26)))
		}
		sb.WriteByte(' ')
	}
	return sb.String()
}
