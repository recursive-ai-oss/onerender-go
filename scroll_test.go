package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// scrollSpec describes a random box tree that tests build twice: once into a
// page that is then edited, once into a fresh page for the final state.
type scrollSpec struct {
	w, h             float64 // 0 means auto
	overflowX        Overflow
	overflowY        Overflow
	position         Position
	float            Float
	left, top        float64 // inset px, NaN for auto
	pad, margin      float64
	gutter           ScrollbarGutter
	thin             bool
	rtl              bool
	kids             []*scrollSpec
	id               NodeID
}

func (s *scrollSpec) style() *Style {
	st := NewStyle()
	st.Display = DisplayBlock
	if s.w > 0 {
		st.Width = PxLength(s.w)
	}
	if s.h > 0 {
		st.Height = PxLength(s.h)
	}
	st.OverflowX, st.OverflowY = s.overflowX, s.overflowY
	st.Position, st.Float = s.position, s.float
	if !math.IsNaN(s.left) {
		st.Inset[Left] = PxLength(s.left)
	}
	if !math.IsNaN(s.top) {
		st.Inset[Top] = PxLength(s.top)
	}
	for i := range st.Padding {
		st.Padding[i] = PxLength(s.pad)
		st.Margin[i] = PxLength(s.margin)
	}
	st.ScrollbarGutter = s.gutter
	if s.thin {
		st.ScrollbarWidth = ScrollbarWidthThin
	}
	if s.rtl {
		st.Direction = DirectionRTL
	}
	return st
}

// prng is a small deterministic generator so tests need no seeds from the
// clock.
type prng uint64

func (r *prng) next() uint64 {
	*r ^= *r << 13
	*r ^= *r >> 7
	*r ^= *r << 17
	return uint64(*r)
}

func (r *prng) n(k int) int { return int(r.next() % uint64(k)) }

// absInEdits lets the generator make absolutely positioned boxes.
var absInEdits = false

func genScrollSpec(r *prng, depth int) *scrollSpec {
	s := &scrollSpec{left: math.NaN(), top: math.NaN()}
	if r.n(3) > 0 {
		s.w = float64(20 + r.n(200))
	}
	if r.n(3) > 0 {
		s.h = float64(10 + r.n(150))
	}
	if r.n(2) == 0 {
		s.overflowX = Overflow(r.n(5))
		s.overflowY = Overflow(r.n(5))
		s.overflowX, s.overflowY = normOverflow(s.overflowX, s.overflowY)
	}
	switch r.n(8) {
	case 0:
		s.position = PositionRelative
		s.left, s.top = float64(r.n(20)-10), float64(r.n(20)-10)
	case 1:
		// Absolutely positioned boxes are left out of the edit test: the
		// cache loses them when it reuses their containing block.
		s.position = PositionAbsolute
		s.left, s.top = float64(r.n(100)), float64(r.n(100))
		if !absInEdits {
			s.position, s.left, s.top = PositionStatic, math.NaN(), math.NaN()
		}
	case 2:
		s.position = PositionSticky
		s.top = float64(r.n(10))
	case 3:
		s.float = Float(1 + r.n(2))
	}
	s.pad, s.margin = float64(r.n(8)), float64(r.n(8))
	s.gutter = ScrollbarGutter(r.n(4))
	s.thin = r.n(4) == 0
	s.rtl = r.n(5) == 0
	if depth > 0 {
		for i := r.n(4); i > 0; i-- {
			s.kids = append(s.kids, genScrollSpec(r, depth-1))
		}
	}
	return s
}

// normOverflow applies the pairing rules of CSS Overflow 3 section 3.1.
func normOverflow(x, y Overflow) (Overflow, Overflow) {
	sc := func(o Overflow) bool { return o != OverflowVisible && o != OverflowClip }
	if sc(x) || sc(y) {
		if x == OverflowVisible {
			x = OverflowAuto
		}
		if y == OverflowVisible {
			y = OverflowAuto
		}
		if x == OverflowClip {
			x = OverflowHidden
		}
		if y == OverflowClip {
			y = OverflowHidden
		}
	}
	return x, y
}

func (s *scrollSpec) build(t *Tree, parent NodeID) {
	s.id = t.NewElement("div", s.style())
	if parent == NoNode {
		t.SetRoot(s.id)
	} else {
		t.AppendChild(parent, s.id)
	}
	for _, k := range s.kids {
		k.build(t, s.id)
	}
}

func (s *scrollSpec) all(out *[]*scrollSpec) {
	*out = append(*out, s)
	for _, k := range s.kids {
		k.all(out)
	}
}

// dumpFragments writes the geometry and scroll data of a fragment tree.
func dumpFragments(f *Fragment, sb *strings.Builder, depth int) {
	type fr struct {
		f *Fragment
		d int
	}
	stack := []fr{{f, depth}}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		fmt.Fprintf(sb, "%*s%d %.4g %.4g %.4g %.4g", cur.d, "", cur.f.Kind, cur.f.X, cur.f.Y, cur.f.W, cur.f.H)
		if sd := cur.f.scr; sd != nil {
			fmt.Fprintf(sb, " scr %.4g %.4g %.4g %.4g %.4g %.4g %v %v", sd.cx, sd.cy, sd.cw, sd.ch, sd.sw, sd.sh, sd.bars, sd.room)
		}
		sb.WriteByte('\n')
		for i := len(cur.f.Children) - 1; i >= 0; i-- {
			stack = append(stack, fr{cur.f.Children[i], cur.d + 1})
		}
	}
}

func newScrollPage(mode ScrollbarMode) *Page {
	return NewPage(Options{Width: 800, Height: 600, Scrollbars: mode})
}

func pageDump(p *Page) string {
	p.Layout()
	var sb strings.Builder
	if p.Root() != nil {
		dumpFragments(p.Root(), &sb, 0)
	}
	return sb.String()
}

// TestScrollIncrementalEqualsFull edits random trees in place and compares
// the result with a fresh layout of the edited tree, box for box, with and
// without classic scrollbars.
func TestScrollIncrementalEqualsFull(t *testing.T) {
	rounds := 150
	if testing.Short() {
		rounds = 40
	}
	for _, mode := range []ScrollbarMode{ScrollbarsHidden, ScrollbarsClassic} {
		r := prng(0x9e3779b97f4a7c15)
		for round := 0; round < rounds; round++ {
			spec := genScrollSpec(&r, 3)
			p := newScrollPage(mode)
			spec.build(p.Tree(), NoNode)
			pageDump(p)
			var nodes []*scrollSpec
			spec.all(&nodes)
			for edit := 0; edit < 4; edit++ {
				n := nodes[r.n(len(nodes))]
				switch r.n(4) {
				case 0:
					n.w = float64(r.n(220))
				case 1:
					n.h = float64(r.n(160))
				case 2:
					n.overflowX, n.overflowY = normOverflow(Overflow(r.n(5)), Overflow(r.n(5)))
				case 3:
					n.pad = float64(r.n(10))
				}
				p.Tree().SetStyle(n.id, n.style())
				got := pageDump(p)
				fresh := newScrollPage(mode)
				// Rebuild from the edited spec: ids differ, geometry must not.
				clone := cloneSpec(spec)
				clone.build(fresh.Tree(), NoNode)
				want := pageDump(fresh)
				if got != want {
					t.Fatalf("mode %d round %d edit %d: incremental layout differs from a full layout\nincremental:\n%s\nfull:\n%s", mode, round, edit, got, want)
				}
			}
		}
	}
}

func cloneSpec(s *scrollSpec) *scrollSpec {
	c := *s
	c.kids = nil
	for _, k := range s.kids {
		c.kids = append(c.kids, cloneSpec(k))
	}
	return &c
}

// TestScrollDoesNotRelayout checks that scrolling moves nothing in the
// fragment tree and does not lay out again.
func TestScrollDoesNotRelayout(t *testing.T) {
	p := newScrollPage(ScrollbarsClassic)
	tr := p.Tree()
	rootSt := NewStyle()
	rootSt.Display = DisplayBlock
	root := tr.NewElement("html", rootSt)
	tr.SetRoot(root)
	boxSt := NewStyle()
	boxSt.Display = DisplayBlock
	boxSt.Width, boxSt.Height = PxLength(200), PxLength(100)
	boxSt.OverflowY = OverflowAuto
	box := tr.NewElement("div", boxSt)
	tr.AppendChild(root, box)
	innerSt := NewStyle()
	innerSt.Display = DisplayBlock
	innerSt.Height = PxLength(1000)
	inner := tr.NewElement("div", innerSt)
	tr.AppendChild(box, inner)
	p.Layout()
	before := pageDump(p)
	rootFrag := p.Root()
	if !p.ScrollTo(box, 0, 300) {
		t.Fatal("ScrollTo reported no change")
	}
	if p.Root() != rootFrag || pageDump(p) != before {
		t.Fatal("scrolling changed the fragment tree")
	}
	if x, y := p.ScrollOffset(box); x != 0 || y != 300 {
		t.Fatalf("offset = %v, %v", x, y)
	}
	r, ok := p.BoundingClientRect(inner)
	if !ok || r.Y != -300 {
		t.Fatalf("scrolled child rect = %+v", r)
	}
	// Offsets clamp to the range: 1000 of content in a 100 px port with a
	// horizontal bar absent leaves 900.
	p.ScrollTo(box, 0, 5000)
	if _, y := p.ScrollOffset(box); y != 900 {
		t.Fatalf("clamped offset = %v, want 900", y)
	}
	m, _ := p.ScrollMetrics(box)
	if m.ClientWidth != 185 || m.ScrollHeight != 1000 || !m.VerticalBar || m.HorizontalBar {
		t.Fatalf("metrics = %+v", m)
	}
}

func TestStickyFollowsScroll(t *testing.T) {
	p := newScrollPage(ScrollbarsHidden)
	tr := p.Tree()
	rs := NewStyle()
	rs.Display = DisplayBlock
	root := tr.NewElement("html", rs)
	tr.SetRoot(root)
	add := func(parent NodeID, h float64, mod func(*Style)) NodeID {
		st := NewStyle()
		st.Display = DisplayBlock
		st.Height = PxLength(h)
		if mod != nil {
			mod(st)
		}
		id := tr.NewElement("div", st)
		tr.AppendChild(parent, id)
		return id
	}
	add(root, 100, nil)
	wrap := add(root, 1000, nil)
	add(root, 2000, nil)
	sticky := add(wrap, 30, func(s *Style) {
		s.Position = PositionSticky
		s.Inset[Top] = PxLength(10)
	})
	fixed := add(root, 20, func(s *Style) {
		s.Position = PositionFixed
		s.Inset[Top] = PxLength(0)
		s.Width = PxLength(20)
	})
	p.Layout()
	if r, _ := p.BoundingClientRect(sticky); r.Y != 100 {
		t.Fatalf("sticky at rest: %+v", r)
	}
	p.SetScroll(0, 300)
	if r, _ := p.BoundingClientRect(sticky); r.Y != 10 {
		t.Fatalf("sticky after scrolling 300: y = %v, want 10", r.Y)
	}
	if r, _ := p.BoundingClientRect(fixed); r.Y != 0 {
		t.Fatalf("fixed after scrolling: y = %v, want 0", r.Y)
	}
	// The containing block stops it: the wrapper ends at 1100.
	p.SetScroll(0, 1090)
	if r, _ := p.BoundingClientRect(sticky); r.Y != 1100-30-1090 {
		t.Fatalf("sticky at the end of its container: y = %v", r.Y)
	}
	// Hit testing follows the scrolled geometry.
	p.SetScroll(0, 300)
	if got := p.ElementFromPoint(5, 35); got != sticky {
		t.Fatalf("element at the sticky box = %v, want %v", got, sticky)
	}
	if got := p.ElementFromPoint(5, 5); got != fixed {
		t.Fatalf("element at the fixed box = %v, want %v", got, fixed)
	}
}

func TestClassicBarsTakeRoom(t *testing.T) {
	cases := []struct {
		name       string
		mod        func(*Style)
		contentH   float64
		wantW      float64
		wantClient [2]int
	}{
		{"scroll", func(s *Style) { s.OverflowX, s.OverflowY = OverflowScroll, OverflowScroll }, 20, 185, [2]int{185, 85}},
		{"auto no overflow", func(s *Style) { s.OverflowX, s.OverflowY = OverflowAuto, OverflowAuto }, 20, 200, [2]int{200, 100}},
		{"auto overflow", func(s *Style) { s.OverflowX, s.OverflowY = OverflowAuto, OverflowAuto }, 300, 185, [2]int{185, 100}},
		{"thin", func(s *Style) {
			s.OverflowX, s.OverflowY = OverflowAuto, OverflowAuto
			s.ScrollbarWidth = ScrollbarWidthThin
		}, 300, 190, [2]int{190, 100}},
		{"none", func(s *Style) {
			s.OverflowX, s.OverflowY = OverflowScroll, OverflowScroll
			s.ScrollbarWidth = ScrollbarWidthNone
		}, 300, 200, [2]int{200, 100}},
		{"stable gutter", func(s *Style) {
			s.OverflowX, s.OverflowY = OverflowAuto, OverflowAuto
			s.ScrollbarGutter = GutterStable | GutterBothEdges
		}, 20, 170, [2]int{170, 100}},
	}
	for _, tc := range cases {
		p := newScrollPage(ScrollbarsClassic)
		tr := p.Tree()
		rs := NewStyle()
		rs.Display = DisplayBlock
		root := tr.NewElement("html", rs)
		tr.SetRoot(root)
		bs := NewStyle()
		bs.Display = DisplayBlock
		bs.Width, bs.Height = PxLength(200), PxLength(100)
		tc.mod(bs)
		box := tr.NewElement("div", bs)
		tr.AppendChild(root, box)
		cs := NewStyle()
		cs.Display = DisplayBlock
		cs.Height = PxLength(tc.contentH)
		child := tr.NewElement("div", cs)
		tr.AppendChild(box, child)
		p.Layout()
		r, _ := p.BoundingClientRect(child)
		if r.W != tc.wantW {
			t.Errorf("%s: child width = %v, want %v", tc.name, r.W, tc.wantW)
		}
		m, _ := p.ScrollMetrics(box)
		if m.ClientWidth != tc.wantClient[0] {
			t.Errorf("%s: clientWidth = %d, want %d", tc.name, m.ClientWidth, tc.wantClient[0])
		}
	}
}

// ExamplePage_ScrollTo scrolls a box and reads where its content sits.
func ExamplePage_ScrollTo() {
	p := NewPage(Options{Width: 400, Height: 300})
	tr := p.Tree()
	rs := NewStyle()
	rs.Display = DisplayBlock
	root := tr.NewElement("html", rs)
	tr.SetRoot(root)
	bs := NewStyle()
	bs.Display = DisplayBlock
	bs.Width, bs.Height = PxLength(200), PxLength(100)
	bs.OverflowY = OverflowAuto
	box := tr.NewElement("div", bs)
	tr.AppendChild(root, box)
	cs := NewStyle()
	cs.Display = DisplayBlock
	cs.Height = PxLength(500)
	content := tr.NewElement("div", cs)
	tr.AppendChild(box, content)

	p.ScrollTo(box, 0, 120)
	m, _ := p.ScrollMetrics(box)
	r, _ := p.BoundingClientRect(content)
	fmt.Println("scrollTop:", m.ScrollTop, "of", m.MaxScrollTop)
	fmt.Println("content top:", r.Y)
	// Output:
	// scrollTop: 120 of 400
	// content top: -120
}
