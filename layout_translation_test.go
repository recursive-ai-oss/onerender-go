package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// relativeOffsets lists the offset of every fragment from its parent, at full
// precision.
func relativeOffsets(p *Page) string {
	var sb strings.Builder
	var walk func(f *Fragment, depth int)
	walk = func(f *Fragment, depth int) {
		if depth > 200 {
			return
		}
		fmt.Fprintf(&sb, "%d %d %v %v\n", depth, f.Kind, f.X, f.Y)
		for _, c := range f.Children {
			walk(c, depth+1)
		}
	}
	p.Layout()
	if p.root != nil {
		walk(p.root, 0)
	}
	return sb.String()
}

// A block's contents lie at the same offsets from it wherever the block sits
// in the document, to the last bit: a relayout that reuses a block laid out
// at another height must agree with a fresh layout.
func TestChildOffsetsIgnoreDistanceFromTop(t *testing.T) {
	const doc = `<body style="margin:0"><div style="height:%vpx"></div><ul style="box-sizing:border-box;width:100px;padding:10px;margin:0"><textarea style="border:3px solid">epsilon zeta eta</textarea><div style="display:inline-block"><li style="border:3px solid"></li><li style="vertical-align:top;width:120px"><fieldset style="margin:0 auto"></fieldset></li><li style="vertical-align:top"><input style="overflow:hidden;height:25px">epsilon</li></div></ul></body>`
	inner := func(h float64) string {
		p := newTestPage(t, fmt.Sprintf(doc, h), 480, 360)
		s := relativeOffsets(p)
		// The spacer and the list itself move; what is inside the list must not.
		var in []string
		for _, l := range strings.Split(s, "\n") {
			if !strings.HasPrefix(l, "0 ") && !strings.HasPrefix(l, "1 ") && !strings.HasPrefix(l, "2 ") {
				in = append(in, l)
			}
		}
		return strings.Join(in, "\n")
	}
	base := inner(0)
	for k := 1; k <= 60; k++ {
		h := 3.1 + float64(k)*7.33333
		got := inner(h)
		if got != base {
			t.Fatalf("offsets differ with a spacer of %vpx:\n%s\nagainst\n%s", h, got, base)
		}
	}
}
