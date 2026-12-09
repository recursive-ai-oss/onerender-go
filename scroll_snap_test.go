package onerender

import (
	"fmt"
	"testing"
)

func TestSnapInitialLayoutRespectsWritingMode(t *testing.T) {
	const css = `<style>.s{scroll-snap-type:both mandatory;overflow:hidden;width:50px;height:50px;border:3px solid}
.a{width:200px;height:200px}.t{margin:5px;width:30px;height:30px;scroll-snap-align:start}</style>`
	cases := []struct {
		name, style string
		x, y        float64
	}{
		{"ltr", "", 5, 5},
		{"rtl", "direction:rtl", -5, 5},
		{"vertical-lr rtl", "writing-mode:vertical-lr;direction:rtl", 5, -5},
	}
	for _, c := range cases {
		p := newTestPage(t, `<body style="margin:0">`+css+`<div class=s style="`+c.style+`"><div class=a><div class=t id=t></div></div></div>`, 300, 200)
		var sc NodeID
		for id := p.tree.nodes[byID(t, p, "t")].parent; id != NoNode; id = p.tree.nodes[id].parent {
			if f := p.boxFragment(id); f != nil && f.scr != nil && id != p.tree.root {
				sc = id
				break
			}
		}
		x, y := p.ScrollOffset(sc)
		if x != c.x || y != c.y {
			t.Errorf("%s: initial scroll %v,%v, want %v,%v", c.name, x, y, c.x, c.y)
		}
	}
}

// A size-contained fieldset with a border and a height of its own keeps its
// legend inside the border, so it is as tall as the same fieldset without
// containment.
func TestSizeContainedFieldsetWithHeightKeepsLegend(t *testing.T) {
	const f = `<!DOCTYPE html><body style="margin:0"><fieldset id=f style="height:30px;%s"><legend>legend</legend>text</fieldset></body>`
	plain := rectOf(t, newTestPage(t, fmt.Sprintf(f, ""), 400, 400), "f")
	cont := rectOf(t, newTestPage(t, fmt.Sprintf(f, "contain:size"), 400, 400), "f")
	if cont.H != plain.H {
		t.Fatalf("contained fieldset is %v tall, want %v", cont.H, plain.H)
	}
}

// A box of another writing mode that is over-constrained in a right-to-left
// container lies against the container's right edge, like any block.
func TestOrthogonalBlockInRightToLeftContainerLiesRight(t *testing.T) {
	const doc = `<!DOCTYPE html><body style="margin:0;direction:rtl"><div style="width:200px"><div id=t style="margin:5px;width:30px;height:30px;%s"></div></div>`
	plain := rectOf(t, newTestPage(t, fmt.Sprintf(doc, ""), 300, 200), "t")
	orth := rectOf(t, newTestPage(t, fmt.Sprintf(doc, "writing-mode:vertical-lr"), 300, 200), "t")
	if plain.X != 265 || orth.X != plain.X {
		t.Fatalf("x = %v, want %v (the same as a horizontal box, 265)", orth.X, plain.X)
	}
}

// A flex item's start margin counts toward scrollable overflow past the
// block-start edge, in a container whose lines run upward.
func TestUpwardOverflowIncludesStartMargin(t *testing.T) {
	const doc = `<style>.w{overflow:auto;display:flex;flex-direction:column;direction:rtl;writing-mode:vertical-rl;height:300px}.w>div{margin:4px;width:30px}.v{height:500px}</style><div class=w id=w><div>one</div><div class=v>two</div></div>`
	p := newTestPage(t, doc, 800, 600)
	m, _ := p.ScrollMetrics(byID(t, p, "w"))
	if m.ScrollHeight != 508 {
		t.Fatalf("scroll height %v, want 508", m.ScrollHeight)
	}
}
