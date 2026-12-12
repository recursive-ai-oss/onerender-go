package onerender

import (
	"strings"
	"testing"
)

const scrollControlsDoc = `<style>
body{margin:0}
#s{overflow:auto;height:100px;width:200px;scroll-marker-group:before}
#s::scroll-button(block-start){content:"Up"}
#s::scroll-button(block-end){content:"Down"}
#s::scroll-marker-group{display:flex;height:14px}
#s div{height:80px}
#s div::scroll-marker{content:"m";display:block;width:10px;height:10px;background:#888}
#s div::scroll-marker:target-current{background:#f00}
</style><div id=s><div id=d0></div><div id=d1></div><div id=d2></div><div id=d3></div><div id=d4></div></div>`

func describeControls(cs []ScrollControl) string {
	var parts []string
	for _, c := range cs {
		s := c.Role + ":" + c.Name
		if c.Disabled {
			s += ":disabled"
		}
		if c.Current {
			s += ":current"
		}
		if c.Focused {
			s += ":focused"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func TestScrollControlsListAndPerform(t *testing.T) {
	p := newTestPage(t, scrollControlsDoc, 400, 300)
	s := byID(t, p, "s")
	cs := p.ScrollControls(s)
	if got, want := describeControls(cs), "tablist: tab:m:current tab:m tab:m tab:m tab:m button:Up:disabled button:Down"; got != want {
		t.Fatalf("controls\n got %s\nwant %s", got, want)
	}
	if cs[6].Bounds.W == 0 || cs[1].Bounds.H == 0 {
		t.Errorf("no bounds: %+v", cs)
	}
	if p.PerformScrollControl(cs[6].Node) {
		t.Error("a disabled button was pressed")
	}
	if !p.PerformScrollControl(cs[7].Node) {
		t.Fatal("the enabled button was not pressed")
	}
	if _, y := p.ScrollOffset(s); y != 87 {
		t.Fatalf("scrollTop %v, want 87", y)
	}
	cs = p.ScrollControls(s)
	if got, want := describeControls(cs), "tablist: tab:m tab:m:current tab:m tab:m tab:m button:Up button:Down"; got != want {
		t.Fatalf("after a page down\n got %s\nwant %s", got, want)
	}
	if !p.PerformScrollControl(cs[5].Node) {
		t.Fatal("marker not pressed")
	}
	if _, y := p.ScrollOffset(s); y != 300 { // clamped: 5*80 - 100
		t.Fatalf("scrollTop %v after the last marker", y)
	}
	p.Focus(p.ScrollControls(s)[6].Node, FocusOptions{})
	if !strings.Contains(describeControls(p.ScrollControls(s)), "button:Up:focused") {
		t.Errorf("focus not reported: %s", describeControls(p.ScrollControls(s)))
	}
	if p.ScrollControls(byID(t, p, "d0")) != nil || p.ScrollControls(NoNode) != nil {
		t.Error("an element without controls lists some")
	}
}

// Every way of scrolling brings :disabled and :target-current up to date
// before the call returns, and says the page changed.
func TestScrollStatesFollowEveryWayOfScrolling(t *testing.T) {
	way := map[string]func(p *Page, s NodeID) Change{
		"ScrollTo": func(p *Page, s NodeID) Change { m := p.markFrame(); p.ScrollTo(s, 0, 170); return p.changeSince(m) },
		"ScrollBy": func(p *Page, s NodeID) Change { m := p.markFrame(); p.ScrollBy(s, 0, 170); return p.changeSince(m) },
		"ScrollIntoView": func(p *Page, s NodeID) Change {
			m := p.markFrame()
			p.ScrollIntoView(byID(t, p, "d3"))
			return p.changeSince(m)
		},
		"Wheel": func(p *Page, s NodeID) Change {
			return p.Wheel(WheelInput{X: 20, Y: 50, DY: 170})
		},
		"PageDown": func(p *Page, s NodeID) Change {
			p.Focus(s, FocusOptions{})
			return p.KeyDown(KeyInput{Key: "End"})
		},
	}
	for name, f := range way {
		p := newTestPage(t, scrollControlsDoc, 400, 300)
		s := byID(t, p, "s")
		c := f(p, s)
		if _, y := p.ScrollOffset(s); y == 0 {
			t.Errorf("%s: did not scroll", name)
			continue
		}
		// No Layout call: the states must already be current.
		if isCurrent(p, t, "d0") {
			t.Errorf("%s: the first marker is still current", name)
		}
		up := p.Tree().PseudoNode(s, PseudoScrollButtonBlockStart)
		if p.Disabled(up) {
			t.Errorf("%s: the up button is still disabled", name)
		}
		if c < ChangeRepaint {
			t.Errorf("%s: reported %v, want a repaint at least", name, c)
		}
	}
}

// A scroll button with keyboard focus draws the ring a form button draws; a
// marker, and a button focused by a press, draw none. Moving focus restyles
// the buttons concerned and nothing else.
func TestScrollButtonFocusRing(t *testing.T) {
	p := newTestPage(t, scrollControlsDoc, 400, 300)
	s := byID(t, p, "s")
	cs := p.ScrollControls(s)
	plain := dumpList(p)
	ringed := func(id NodeID) bool {
		st := p.Tree().Style(id)
		return st.Paint.Outline.Auto && st.Paint.Outline.Width == 1 && st.Paint.Outline.Color == rgb8(16, 16, 16)
	}
	p.Focus(cs[7].Node, FocusOptions{FromKeyboard: true})
	if !ringed(cs[7].Node) || dumpList(p) == plain {
		t.Fatal("the focused button has no ring")
	}
	p.Focus(cs[2].Node, FocusOptions{FromKeyboard: true})
	if ringed(cs[7].Node) || ringed(cs[2].Node) || dumpList(p) != plain {
		t.Fatal("the ring stayed behind or a marker got one")
	}
	p.Focus(cs[7].Node, FocusOptions{FromPointer: true})
	if ringed(cs[7].Node) {
		t.Fatal("a button focused by a press draws a ring")
	}
	p.Focus(cs[7].Node, FocusOptions{FromKeyboard: true})
	p.Blur()
	if ringed(cs[7].Node) {
		t.Fatal("the ring stayed after blur")
	}
}

const targetGroupDoc = `<style>body{margin:0}
nav{scroll-target-group:auto}a{color:#00f}a:target-current{color:#f00}
#s{overflow:auto;height:100px;width:200px}#s div{height:80px}</style>
<nav><a id=l0 href="#d0">0</a> <a id=l1 href="#d1">1</a> <a id=l2 href="#d2">2</a> <a id=l3 href="#d3">3</a></nav>
<div id=s><div id=d0></div><div id=d1></div><div id=d2></div><div id=d3></div></div>`

// CSS Overflow 5 section 3.1.1: the links of a scroll target group match
// :target-current when the element they name is the current scroll target.
func TestScrollTargetGroupLinks(t *testing.T) {
	p := newTestPage(t, targetGroupDoc, 400, 300)
	s := byID(t, p, "s")
	red := func() string {
		var out []string
		for _, id := range []string{"l0", "l1", "l2", "l3"} {
			if p.Tree().Style(byID(t, p, id)).Color == (Color{1, 0, 0, 1}) {
				out = append(out, id)
			}
		}
		return strings.Join(out, ",")
	}
	if got := red(); got != "l0" {
		t.Fatalf("at the top: %q", got)
	}
	for _, c := range []struct {
		y    float64
		want string
	}{{120, "l1"}, {200, "l2"}, {400, "l3"}, {0, "l0"}} {
		p.ScrollTo(s, 0, c.y)
		if got := red(); got != c.want {
			t.Errorf("scrollTop %v: current link %q, want %q", c.y, got, c.want)
		}
	}
}

// With scroll-marker-group: after the group and its markers come after the
// buttons, the order of the boxes; the roles are those of a tab list.
func TestScrollControlsOrderAfter(t *testing.T) {
	doc := strings.Replace(scrollControlsDoc, "scroll-marker-group:before", "scroll-marker-group:after", 1)
	p := newTestPage(t, doc, 400, 300)
	cs := p.ScrollControls(byID(t, p, "s"))
	if got, want := describeControls(cs), "button:Up:disabled button:Down tablist: tab:m:current tab:m tab:m tab:m tab:m"; got != want {
		t.Fatalf("controls\n got %s\nwant %s", got, want)
	}
}
