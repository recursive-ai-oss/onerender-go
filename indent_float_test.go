package onerender

import "testing"

func TestTextIndentDoesNotShiftAFloat(t *testing.T) {
	// A float is not part of the line, so the first-line indent does not move
	// it; a float too wide to leave room beside it sends the first line below
	// it, and that line is still the indented one (CSS Text 3 section 7.1).
	p := newTestPage(t, `<style>body{margin:0}</style><div style="position:relative;width:100px;font:50px/50px sans-serif;text-indent:50px"><span>
<div id=f style="float:left;width:100px;height:50px"></div>
<span id=x>x</span></span></div>`, 800, 600)
	if f := rectOf(t, p, "f"); f.X != 0 || f.Y != 0 {
		t.Errorf("float at %v,%v, want 0,0", f.X, f.Y)
	}
	if x := rectOf(t, p, "x"); x.X != 50 || x.Y < 40 {
		t.Errorf("text at %v,%v, want x 50 and below the float", x.X, x.Y)
	}
}

func TestTextIndentCountsOnTheFirstLineOfMaxContent(t *testing.T) {
	// The indent widens only the first line, so a box shrunk to fit is as wide
	// as its widest line, not the widest line plus the indent.
	p := newTestPage(t, `<style>body{margin:0}</style><div id=d style="float:left;text-indent:30px"><span style="display:inline-block;width:10px;height:5px"></span><br><span style="display:inline-block;width:60px;height:5px"></span></div>`, 800, 600)
	if d := rectOf(t, p, "d"); d.W != 60 {
		t.Errorf("width %v, want 60", d.W)
	}
}

func TestPositionedRootContainsItsAbsoluteDescendants(t *testing.T) {
	// A positioned root element is the containing block of its absolutely
	// positioned descendants through its padding box, which starts inside its
	// margin (CSS 2.2 section 10.1).
	p := newTestPage(t, `<style>html{position:relative;margin:8px;width:150px}body{margin:0}#a{position:absolute;left:0;top:20px;width:10px;height:10px}</style><div id=a></div>`, 800, 600)
	if a := rectOf(t, p, "a"); a.X != 8 || a.Y != 28 {
		t.Errorf("box at %v,%v, want 8,28", a.X, a.Y)
	}
}
