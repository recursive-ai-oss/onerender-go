package onerender

import (
	"math"
	"math/rand"
	"testing"
)

const scrollUIDoc = `<style>
body{margin:0}
#s{overflow:auto;height:100px;width:200px;scroll-marker-group:before}
#s::scroll-button(block-start){content:"u";opacity:.5}
#s::scroll-button(block-start):disabled{opacity:.25}
#s::scroll-button(block-end){content:"d"}
#s::scroll-button(block-end):disabled{opacity:.25}
#s::scroll-marker-group{display:flex;height:14px}
#s div{height:80px}
#s div::scroll-marker{content:"";display:block;width:10px;height:10px;background:#888}
#s div::scroll-marker:target-current{background:#f00}
</style><div id=s><div id=d0></div><div id=d1></div><div id=d2></div><div id=d3></div><div id=d4></div></div>`

func markerOf(p *Page, id string, t *testing.T) NodeID {
	t.Helper()
	return p.Tree().PseudoNode(byID(t, p, id), PseudoScrollMarker)
}

func isCurrent(p *Page, t *testing.T, id string) bool {
	t.Helper()
	return p.Tree().Style(markerOf(p, id, t)).BackgroundColor == (Color{1, 0, 0, 1}) // #f00
}

// CSS Overflow 5 section 3.2: a scroll button is :disabled when its container
// cannot scroll in its direction, and activating it scrolls one page.
func TestScrollButtonsDisabledAndActivation(t *testing.T) {
	p := newTestPage(t, scrollUIDoc, 400, 300)
	s := byID(t, p, "s")
	up := p.Tree().PseudoNode(s, PseudoScrollButtonBlockStart)
	down := p.Tree().PseudoNode(s, PseudoScrollButtonBlockEnd)
	if up == NoNode || down == NoNode {
		t.Fatal("no scroll buttons")
	}
	if !p.Disabled(up) || p.Disabled(down) {
		t.Fatalf("at the top: up disabled=%v down disabled=%v", p.Disabled(up), p.Disabled(down))
	}
	if o := p.Tree().Style(up).Opacity; o != 0.25 {
		t.Errorf("disabled up button opacity %v, want the :disabled rule's .25", o)
	}
	if o := p.Tree().Style(down).Opacity; o != 1 {
		t.Errorf("enabled down button opacity %v", o)
	}
	p.Activate(down)
	if _, y := p.ScrollOffset(s); y != 87 {
		t.Errorf("one page down scrolled to %v, want 87 (87.5%% of 100, rounded down as browsers do)", y)
	}
	p.Layout()
	if p.Disabled(up) {
		t.Error("up is still disabled after scrolling down")
	}
	if o := p.Tree().Style(up).Opacity; o != 0.5 {
		t.Errorf("enabled up button opacity %v, want .5", o)
	}
	p.ScrollTo(s, 0, 1000)
	p.Layout()
	if !p.Disabled(down) || p.Disabled(up) {
		t.Errorf("at the bottom: up disabled=%v down disabled=%v", p.Disabled(up), p.Disabled(down))
	}
}

// CSS Overflow 5 section 3.1.5: the active marker follows the scroll position,
// and activating a marker scrolls to its element and keeps it active.
func TestScrollMarkerTargetCurrent(t *testing.T) {
	p := newTestPage(t, scrollUIDoc, 400, 300)
	s := byID(t, p, "s")
	if !isCurrent(p, t, "d0") || isCurrent(p, t, "d1") {
		t.Fatal("the first marker should be current at the top")
	}
	p.ScrollTo(s, 0, 100)
	p.Layout()
	if !isCurrent(p, t, "d1") || isCurrent(p, t, "d0") {
		t.Error("at 100 the second marker should be current")
	}
	p.ScrollTo(s, 0, 1000)
	p.Layout()
	if !isCurrent(p, t, "d4") {
		t.Error("at the end the last marker is current: unreachable positions spread over the last eighth")
	}
	p.ScrollTo(s, 0, 0)
	m := markerOf(p, "d2", t)
	p.Activate(m)
	if _, y := p.ScrollOffset(s); y != 160 {
		t.Errorf("activating the third marker scrolled to %v, want 160", y)
	}
	p.Layout()
	if !isCurrent(p, t, "d2") {
		t.Error("the activated marker is not current")
	}
}

// Pointer and keyboard reach the controls: a click on a button scrolls, Tab
// visits the buttons before their container, and the markers of a group are
// one tab stop.
func TestScrollControlsInteraction(t *testing.T) {
	p := newTestPage(t, scrollUIDoc, 400, 300)
	s := byID(t, p, "s")
	down := p.Tree().PseudoNode(s, PseudoScrollButtonBlockEnd)
	r, ok := p.BoundingClientRect(down)
	if !ok {
		t.Fatal("the button has no box")
	}
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + r.W/2, Y: r.Y + r.H/2, Button: 0})
	p.Pointer(PointerInput{Action: PointerUp, X: r.X + r.W/2, Y: r.Y + r.H/2, Button: 0})
	if _, y := p.ScrollOffset(s); y != 87 {
		t.Errorf("a click on the down button scrolled to %v", y)
	}
	var order []NodeID
	for _, n := range p.TabOrder() {
		if p.tree.nodes[n].pseudo != PseudoNone {
			order = append(order, n)
		}
	}
	// every marker is a stop, then the enabled buttons
	var stops, buttons int
	for _, n := range order {
		switch ps := p.tree.nodes[n].pseudo; {
		case ps == PseudoScrollMarker:
			stops++
		case ps.isScrollButton():
			buttons++
		}
	}
	if stops != 5 || buttons != 2 {
		t.Errorf("tab stops: %d markers, %d buttons; want 5 and 2", stops, buttons)
	}
	// Enter on a focused marker activates it
	m := markerOf(p, "d3", t)
	p.Focus(m, FocusOptions{FromKeyboard: true})
	p.KeyDown(KeyInput{Key: "Enter"})
	if _, y := p.ScrollOffset(s); math.Abs(y-240) > 0.01 {
		t.Errorf("Enter on the fourth marker scrolled to %v, want 240", y)
	}
	p.KeyDown(KeyInput{Key: "ArrowLeft"})
	if p.Focused() != markerOf(p, "d2", t) {
		t.Error("ArrowLeft should move focus to the previous marker")
	}
}

// A page with scroll controls scrolled in any order lays out and styles like
// a fresh page set to the same offsets.
func TestIncrementalScrollControls(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	inc := newTestPage(t, scrollUIDoc, 400, 300)
	s := byID(t, inc, "s")
	focused := -1
	for step := 0; step < 40; step++ {
		switch r.Intn(5) {
		case 3:
			inc.Wheel(WheelInput{X: 20, Y: 50, DY: float64(r.Intn(300) - 150)})
		case 4:
			// Focus moves between the parts restyle nothing but the focus ring.
			if cs := inc.ScrollControls(s); len(cs) > 0 {
				focused = r.Intn(len(cs))
				inc.Focus(cs[focused].Node, FocusOptions{FromKeyboard: true})
			}
		case 0:
			inc.ScrollTo(s, 0, float64(r.Intn(420)))
		case 1:
			inc.Activate(inc.Tree().PseudoNode(s, PseudoScrollButtonBlockEnd))
		default:
			inc.Activate(inc.Tree().PseudoNode(s, PseudoScrollButtonBlockStart))
		}
		inc.Layout()
		_, y := inc.ScrollOffset(s)
		full := newTestPage(t, scrollUIDoc, 400, 300)
		full.ScrollTo(byID(t, full, "s"), 0, y)
		if focused >= 0 {
			full.Focus(full.ScrollControls(byID(t, full, "s"))[focused].Node, FocusOptions{FromKeyboard: true})
		}
		full.Layout()
		if a, b := dumpList(inc), dumpList(full); a != b {
			t.Fatalf("step %d at scrollTop %v: incremental differs from a fresh page\n%s", step, y, firstDiff(a, b))
		}
	}
}

// Browsers move :target-current to the next target once less than half of the
// current one shows (observed in Chrome), where the position selection of CSS
// Overflow 5 would wait for the next target's own scroll position.
func TestScrollMarkerCurrentIsFirstHalfVisibleTarget(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		at   map[float64]string // offset -> the element whose marker is current
	}{
		{"even targets", `<style>body{margin:0}
#s{overflow:auto;height:100px;width:200px;scroll-marker-group:before}
#s div{height:80px}
#s div::scroll-marker{content:"";display:block;width:10px;height:10px;background:#888}
#s div::scroll-marker:target-current{background:#f00}
#s::scroll-marker-group{display:flex;height:14px}</style>
<div id=s><div id=a></div><div id=b></div><div id=c></div><div id=d></div><div id=e></div></div>`,
			map[float64]string{0: "a", 30: "a", 50: "b", 110: "b", 130: "c", 190: "c", 210: "d", 300: "e"}},
		{"uneven targets", `<style>body{margin:0}
#s{overflow:auto;height:90px;width:200px;scroll-marker-group:before}
#s div::scroll-marker{content:"";display:block;width:10px;height:10px;background:#888}
#s div::scroll-marker:target-current{background:#f00}
#s::scroll-marker-group{display:flex;height:14px}</style>
<div id=s><div id=a style="height:30px"></div><div id=b style="height:200px"></div><div id=c style="height:50px"></div><div id=d style="height:120px"></div><div id=e style="height:60px"></div></div>`,
			map[float64]string{10: "a", 20: "b", 180: "b", 190: "c", 250: "c", 260: "d", 350: "d", 360: "e"}},
	}
	for _, c := range cases {
		p := newTestPage(t, c.doc, 400, 300)
		s := byID(t, p, "s")
		for off, want := range c.at {
			p.ScrollTo(s, 0, off)
			p.Layout()
			for _, id := range []string{"a", "b", "c", "d", "e"} {
				if got := isCurrent(p, t, id); got != (id == want) {
					t.Errorf("%s: at %v marker %s current=%v, want the marker of %s", c.name, off, id, got, want)
				}
			}
		}
	}
}
