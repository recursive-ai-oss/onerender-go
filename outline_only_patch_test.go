package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// A box that paints nothing but an outline ring (no background, border or
// text of its own) is repainted when a hover changes its outline, its size or
// its layout, whether it lies before or after the change: the retained list
// equals a fresh paint after every pointer move.
func TestOutlineOnlyBoxRepaintedInPlace(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<!doctype html><body style="margin:0"><style>
.r{height:20px;outline:0 solid red}
.r:hover{outline:2px solid #c33}
.s{height:20px;outline:1px solid #36c}
.s:hover{outline-width:3px;outline-offset:2px;height:26px}
.t{outline:1px dashed #393}
.t:hover{outline-style:solid;margin-top:5px}
</style>`)
	for i := range 40 {
		fmt.Fprintf(&sb, `<div class=r id=r%d></div><div class=s id=s%d></div><div class=t id=t%d><span>x</span></div>`, i, i, i)
	}
	for _, dpr := range []float64{1, 1.5, 2} {
		p := dprPage(t, sb.String(), dpr)
		kept := NewDisplayList()
		if err := p.Paint(kept, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		rnd := rand.New(rand.NewSource(3))
		for step := range 60 {
			p.Pointer(PointerInput{Action: PointerMove, X: float64(rnd.Intn(400)), Y: float64(rnd.Intn(360))})
			p.Layout()
			patchedPaint(t, p, kept)
			samePaint(t, p, kept, fmt.Sprintf("dpr %v step %d", dpr, step))
		}
	}
}
