package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

const columnMarkerPage = `<style>
body{margin:0;font:14px/20px "Liberation Sans"}
#c{width:300px;height:100px;overflow:auto;columns:140px;column-fill:auto;column-gap:20px;scroll-marker-group:before}
#c::scroll-marker-group{display:flex;gap:4px;height:12px}
#c::column::scroll-marker{content:"";display:block;width:10px;height:10px;background:#888}
#c::column::scroll-marker:target-current{background:#e00}
#c div{height:100px}
</style>
<div id=c><div>a</div><div>b</div><div>c</div><div>d</div><div>e</div></div>`

func columnMarkers(t *testing.T, p *Page, c NodeID) []ScrollControl {
	t.Helper()
	var out []ScrollControl
	for _, sc := range p.ScrollControls(c) {
		if sc.Role == ScrollRoleLink {
			out = append(out, sc)
		}
	}
	return out
}

func currentIndex(ms []ScrollControl) int {
	cur := -1
	for i, m := range ms {
		if m.Current {
			if cur >= 0 {
				return -2
			}
			cur = i
		}
	}
	return cur
}

// A multicol scroll container with a marker group gets one marker for each
// column, overflow columns included, in column order.
func TestColumnScrollMarkersOnePerColumn(t *testing.T) {
	p := newTestPage(t, columnMarkerPage, 400, 300)
	c := byID(t, p, "c")
	cols := p.columnFragments(c)
	if len(cols) != 5 {
		t.Fatalf("%d columns, want 5", len(cols))
	}
	ms := columnMarkers(t, p, c)
	if len(ms) != 5 {
		t.Fatalf("%d markers, want 5", len(ms))
	}
	for i, m := range ms {
		if m.Bounds.W != 10 || m.Bounds.H != 10 {
			t.Errorf("marker %d is %vx%v, want 10x10", i, m.Bounds.W, m.Bounds.H)
		}
		if i > 0 && m.Bounds.X <= ms[i-1].Bounds.X {
			t.Errorf("marker %d is not after marker %d", i, i-1)
		}
	}
	if got := currentIndex(ms); got != 0 {
		t.Errorf("current marker %d at the start, want 0", got)
	}
}

// Activating a marker scrolls its column to the start of the scrollport and
// makes it the current one until the container is scrolled another way.
func TestColumnScrollMarkerActivates(t *testing.T) {
	p := newTestPage(t, columnMarkerPage, 400, 300)
	c := byID(t, p, "c")
	cols := p.columnFragments(c)
	ms := columnMarkers(t, p, c)
	p.Activate(ms[2].Node)
	x, _ := p.ScrollOffset(c)
	// The column's start, or the end of the scroll range when it cannot get
	// that far.
	want := cols[2].X
	if hi := p.boxFragment(c).scr.hiX; want > hi {
		want = hi
	}
	if math.Abs(x-want) > 0.01 {
		t.Fatalf("scrollLeft %v, want %v", x, want)
	}
	if got := currentIndex(columnMarkers(t, p, c)); got != 2 {
		t.Errorf("current marker %d after activating 2", got)
	}
	// Another scroll takes the activation back: the position decides.
	p.ScrollTo(c, 0, math.NaN())
	if got := currentIndex(columnMarkers(t, p, c)); got != 0 {
		t.Errorf("current marker %d after scrolling to the start, want 0", got)
	}
}

// The current column follows the scroll position: the nearest start, with the
// ends spread, so the last column is current at the end of the range.
func TestColumnScrollMarkerFollowsScrollPosition(t *testing.T) {
	p := newTestPage(t, columnMarkerPage, 400, 300)
	c := byID(t, p, "c")
	hi := p.boxFragment(c).scr.hiX
	if hi <= 0 {
		t.Fatal("the container does not scroll")
	}
	var got []string
	for _, x := range []float64{0, 40, 100, 200, 320, hi} {
		p.ScrollTo(c, x, math.NaN())
		got = append(got, fmt.Sprintf("%.0f:%d", x, currentIndex(columnMarkers(t, p, c))))
	}
	t.Logf("range %v: %v", hi, got)
	if last := currentIndex(columnMarkers(t, p, c)); last != 4 {
		t.Errorf("current marker %d at the end of the range, want 4", last)
	}
	if first := got[0]; first != "0:0" {
		t.Errorf("at the start: %s", first)
	}
}

// The marker of the current column takes the :target-current style, and the
// others the plain one.
func TestColumnScrollMarkerTargetCurrentStyle(t *testing.T) {
	p := newTestPage(t, columnMarkerPage, 400, 300)
	c := byID(t, p, "c")
	ms := columnMarkers(t, p, c)
	bg := func(i int) Color { return p.Tree().nodes[ms[i].Node].style.BackgroundColor }
	a, b := bg(0), bg(1)
	if a == b {
		t.Fatalf("current and other markers share the background %v", a)
	}
	p.Activate(ms[3].Node)
	ms = columnMarkers(t, p, c)
	if bg(3) != a || bg(0) != b {
		t.Errorf("after activating 3: backgrounds %v %v %v", bg(0), bg(3), a)
	}
}

// Fewer columns after a resize leave fewer markers, and a container that
// stops being multicol or loses its group leaves none.
func TestColumnScrollMarkersFollowColumnCount(t *testing.T) {
	p := newTestPage(t, columnMarkerPage, 400, 300)
	c := byID(t, p, "c")
	doc := p.doc
	ed := doc.Edit()
	if err := ed.SetStyle(doc.ElementByID("c"), "height", "250px", false); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if n, m := len(p.columnFragments(c)), len(columnMarkers(t, p, c)); n != m || n >= 5 {
		t.Fatalf("%d columns and %d markers after the container grew", n, m)
	}
	// The edited page lays out as a page made with the new height.
	fresh := newTestPage(t, strings.Replace(columnMarkerPage, "height:100px;overflow", "height:250px;overflow", 1), 400, 300)
	got, want := columnMarkers(t, p, c), columnMarkers(t, fresh, byID(t, fresh, "c"))
	if len(got) != len(want) {
		t.Fatalf("%d markers, a fresh page has %d", len(got), len(want))
	}
	for i := range got {
		if got[i].Bounds != want[i].Bounds || got[i].Current != want[i].Current {
			t.Errorf("marker %d: %+v, a fresh page has %+v", i, got[i], want[i])
		}
	}
}
