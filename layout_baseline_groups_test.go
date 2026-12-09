package onerender

import "testing"

// A text area sized by a content keyword is as tall as its text; the bar its
// long lines bring sits inside that height.
func TestTextareaMaxContentHeightExcludesBar(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<!doctype html><body style="margin:0"><textarea id=a rows=3 cols=12 style="font:20px monospace;white-space:pre;height:max-content">sample text 1 sample text 1
sample text 2 sample text 2
sample text 3 sample text 3
sample text 4 sample text 4</textarea><textarea id=b rows=4 cols=12 style="font:20px monospace;white-space:pre">x</textarea>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if a, b := rectOf(t, p, "a"), rectOf(t, p, "b"); a.H != b.H {
		t.Errorf("max-content height %v, four rows %v", a.H, b.H)
	}
}

// Items of a vertical grid whose block flow runs against the grid's do not
// share first baselines with its own items: they form a group of their own
// that sits against the end of the area (CSS Box Alignment 3 section 9.3).
func TestGridOppositeFlowBaselineGroups(t *testing.T) {
	p := flexPage(t, `<style>body{margin:0}i{display:block;font-style:normal;margin:10px 6px 4px 12px;padding:6px 3px 7px 8px;border:2px solid}</style>`+
		`<div id=g style="display:grid;writing-mode:vertical-lr;grid-template-rows:175px;grid-template-columns:60px 60px 75px 100px;float:left;align-items:baseline;justify-items:start;font:20px sans-serif">`+
		`<i id=a style="font-size:24px">A</i><i id=b style="font-size:32px">A</i><i id=c style="font-size:48px;writing-mode:vertical-rl">A</i><i id=d style="font-size:64px;writing-mode:vertical-rl">A</i></div>`, 800)
	g, a, c := rectOf(t, p, "g"), rectOf(t, p, "a"), rectOf(t, p, "c")
	if a.X > g.X+30 || c.X+c.W < g.X+g.W-45 {
		t.Errorf("item #a %v should start container %v and opposite-flow item #c %v end it", a, g, c)
	}
}
