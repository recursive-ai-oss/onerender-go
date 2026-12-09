package onerender

import "testing"

// Scroll buttons make boxes after their element, in the order block-start,
// inline-start, inline-end, block-end, whatever the element is.
func TestScrollButtonsAfterElement(t *testing.T) {
	p := newTestPage(t, `<style>
#d::scroll-button(block-end), #d::scroll-button(block-start) {content:"";display:flex;width:100px;height:50px;border:none;background:green}
#d::scroll-button(inline-end) {content:none}
</style><body style="margin:0"><div id=d></div><p id=after>x</p>`, 400, 300)
	tr := p.Tree()
	d := byID(t, p, "d")
	bs := tr.PseudoNode(d, PseudoScrollButtonBlockStart)
	be := tr.PseudoNode(d, PseudoScrollButtonBlockEnd)
	if bs == NoNode || be == NoNode {
		t.Fatal("block-start and block-end buttons are missing")
	}
	if tr.PseudoNode(d, PseudoScrollButtonInlineEnd) != NoNode {
		t.Error("a button with content none made a box")
	}
	if tr.nodes[d].next != bs || tr.nodes[bs].next != be {
		t.Fatal("the buttons do not follow their element in order")
	}
	r1, _ := p.BoundingClientRect(bs)
	r2, _ := p.BoundingClientRect(be)
	if r1.Y != 0 || r1.W != 100 || r1.H != 50 || r2.Y != 50 || r2.H != 50 {
		t.Errorf("button boxes %+v and %+v, want 100x50 stacked at y 0 and 50", r1, r2)
	}
}

// Physical direction names and '*' reach the same boxes, and the buttons of a
// flex item take part in its container's layout.
func TestScrollButtonsPhysicalNamesInFlex(t *testing.T) {
	p := newTestPage(t, `<style>
#sc{z-index:1;overflow:hidden;width:100px;height:100px;background:red}
#sc::scroll-button(left){content:"";border:none;margin-left:-100px;z-index:2;width:50px;height:100px;background:green}
#sc::scroll-button(right){content:"";border:none;z-index:2;width:50px;height:100px;background:green}
</style><body style="margin:0"><div style="display:flex"><div id=sc></div></div>`, 400, 300)
	tr := p.Tree()
	sc := byID(t, p, "sc")
	l := tr.PseudoNode(sc, PseudoScrollButtonInlineStart)
	r := tr.PseudoNode(sc, PseudoScrollButtonInlineEnd)
	if l == NoNode || r == NoNode {
		t.Fatal("left and right buttons are missing")
	}
	lr, _ := p.BoundingClientRect(l)
	rr, _ := p.BoundingClientRect(r)
	if lr.X != 0 || rr.X != 50 {
		t.Errorf("buttons at x=%v and x=%v, want 0 and 50", lr.X, rr.X)
	}
}

// Counters a button shows are those in scope after its element.
func TestScrollButtonContentCounter(t *testing.T) {
	p := newTestPage(t, `<style>
.c{counter-reset:n}.i{counter-increment:n}
.i::scroll-button(inline-end){content:"#" counter(n);border:none;padding:0}
</style><body><div class=c><b class=i>a</b><b class=i>b</b></div>`, 400, 300)
	tr := p.Tree()
	var texts []string
	for id := range tr.nodes {
		if tr.nodes[id].pseudo == PseudoScrollButtonInlineEnd {
			texts = append(texts, p.textContent(NodeID(id)))
		}
	}
	if len(texts) != 2 || texts[0] != "#1" || texts[1] != "#2" {
		t.Errorf("button texts %q, want #1 and #2", texts)
	}
}

// A button sees the counters its element made even where a counter of the same
// name from an enclosing element shadows them for the element's later siblings.
func TestScrollButtonSeesShadowedCounter(t *testing.T) {
	p := newTestPage(t, `<style>
.o{counter-reset:v 100}.r{counter-reset:v 7}.r::scroll-button(inline-end){content:counter(v);border:none;padding:0}
.s::before{content:counter(v)}
</style><body><div class=o><b class=r id=a>a</b><b class=s></b></div>`, 400, 300)
	tr := p.Tree()
	for id := range tr.nodes {
		if tr.nodes[id].pseudo == PseudoScrollButtonInlineEnd {
			if got := p.textContent(NodeID(id)); got != "7" {
				t.Errorf("button shows %q, want 7", got)
			}
			return
		}
	}
	t.Error("no button")
}

func TestIncrementalScrollButtons(t *testing.T) {
	incrementalMode(t, 7500, true, incMode{extra: incMarkers,
		sheet: `.c0::scroll-button(block-end){content:"v";border:none;width:9px;height:4px}.c1::scroll-button(*){content:"";display:block;height:3px}` +
			`.c2::scroll-button(inline-start){content:"<"}.c3::scroll-button(inline-end){content:none}`})
}
