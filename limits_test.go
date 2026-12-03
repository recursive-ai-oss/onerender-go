package onerender

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func blockStyle() *Style {
	st := NewStyle()
	st.Display = DisplayBlock
	return st
}

func TestTreeNodeLimit(t *testing.T) {
	p := NewPage(Options{Limits: Limits{MaxTreeNodes: 100}})
	tr := p.Tree()
	st := blockStyle()
	root := tr.NewElement("div", st)
	tr.SetRoot(root)
	refused := 0
	for i := 0; i < 500; i++ {
		id := tr.NewElement("div", st)
		if id == NoNode {
			refused++
			continue
		}
		tr.AppendChild(root, id)
	}
	if tr.Live() != 100 || refused != 401 {
		t.Errorf("live %d, refused %d; want 100 and 401", tr.Live(), refused)
	}
	if got := p.DiagnosticReport().Count(DiagLimitExceeded); got == 0 {
		t.Error("no limit-exceeded diagnostic")
	}
	// A NoNode handle is accepted everywhere and does nothing.
	tr.AppendChild(root, NoNode)
	tr.SetText(NoNode, "x")
	tr.Remove(NoNode)
	// Freeing makes room again.
	last := tr.LastChild(root)
	tr.Remove(last)
	tr.Free(last)
	if tr.NewElement("div", st) == NoNode {
		t.Error("a freed node did not make room")
	}
}

func TestTreeDepthLimit(t *testing.T) {
	p := NewPage(Options{Limits: Limits{MaxTreeDepth: 50}})
	tr := p.Tree()
	st := blockStyle()
	root := tr.NewElement("div", st)
	tr.SetRoot(root)
	cur, added := root, 0
	for i := 0; i < 200; i++ {
		n := tr.NewElement("div", st)
		tr.AppendChild(cur, n)
		if tr.Parent(n) != cur {
			break
		}
		cur = n
		added++
	}
	if added != 50 {
		t.Errorf("added %d levels, want 50", added)
	}
	// A subtree built from the bottom up is refused where it would pass the
	// limit, and the depth counted is the whole subtree's.
	var bottom NodeID
	refused := 0
	for i := 0; i < 60; i++ {
		n := tr.NewElement("div", st)
		if bottom != NoNode {
			tr.AppendChild(n, bottom)
			if tr.Parent(bottom) != n {
				refused++
			}
		}
		bottom = n
	}
	if refused != 1 { // the 52nd node does not fit over a chain of 51
		t.Errorf("%d attachments refused in a bottom-up chain of 60, want 1", refused)
	}
	var small NodeID
	for i := 0; i < 20; i++ {
		n := tr.NewElement("div", st)
		if small != NoNode {
			tr.AppendChild(n, small)
		}
		small = n
	}
	tr.AppendChild(root, small)
	if tr.Parent(small) != root {
		t.Error("a 20 deep subtree was refused")
	}
}

// Building a very deep tree from the top down must take linear time: the
// cycle check in InsertBefore once walked the whole ancestor chain for each
// appended leaf.
func TestDeepChainBuildsInLinearTime(t *testing.T) {
	p := NewPage(Options{})
	tr := p.Tree()
	st := blockStyle()
	root := tr.NewElement("div", st)
	tr.SetRoot(root)
	cur := root
	start := time.Now()
	const n = 400_000
	for i := 0; i < n; i++ {
		c := tr.NewElement("div", st)
		tr.AppendChild(cur, c)
		cur = c
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("building %d levels took %v", n, d)
	}
	if tr.Live() != n+1 {
		t.Errorf("live %d", tr.Live())
	}
}

func TestTreeTextLimit(t *testing.T) {
	p := NewPage(Options{Limits: Limits{MaxTreeText: 1000}})
	tr := p.Tree()
	root := tr.NewElement("div", blockStyle())
	tr.SetRoot(root)
	n := 0
	for i := 0; i < 10; i++ {
		if id := tr.NewText(strings.Repeat("x", 200)); id != NoNode {
			tr.AppendChild(root, id)
			n++
		}
	}
	if n != 5 {
		t.Errorf("%d text nodes of 200 bytes under a 1000 byte limit, want 5", n)
	}
	first := tr.FirstChild(root)
	tr.SetText(first, strings.Repeat("y", 900)) // would take the total past 1000
	if len(tr.Text(first)) != 200 {
		t.Error("SetText went past the text limit")
	}
	tr.SetText(first, "") // shrinking always works and makes room
	if tr.NewText(strings.Repeat("z", 150)) == NoNode {
		t.Error("shrinking a text node did not make room")
	}
}

func TestDiagnosticReportIsBounded(t *testing.T) {
	var b diagBag
	for i := 0; i < 1000; i++ {
		b.add(DiagInvalidValue, fmt.Sprint("v", i))
	}
	b.add(DiagMissingGlyph, "g")
	r := b.report()
	if r.Capacity != 256 || len(r.Entries) != 256 || r.Dropped != 745 || r.Total() != 1001 {
		t.Errorf("capacity %d, kept %d, dropped %d", r.Capacity, len(r.Entries), r.Dropped)
	}
	if r.Count(DiagInvalidValue) != 1000 || r.Count(DiagMissingGlyph) != 1 {
		t.Errorf("counts invalid %d glyph %d", r.Count(DiagInvalidValue), r.Count(DiagMissingGlyph))
	}
	for i := 0; i < 10000; i++ {
		b.once(DiagUnsupported, fmt.Sprint("u", i))
	}
	if len(b.seen) > 4096 {
		t.Errorf("the once set grew to %d", len(b.seen))
	}
	if DiagnosticKind(9).String() == "" {
		t.Error("unknown kind has no name")
	}
}

func TestMissingResourceDiagnostic(t *testing.T) {
	p := newTestPage(t, `<body><img src="a.png" width=10 height=10><div style="width:5px;height:5px;background:url(b.png)"></div>`, 200, 100)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := p.DiagnosticReport().Count(DiagMissingResource); got != 2 {
		t.Errorf("missing-resource diagnostics = %d, want 2 (%v)", got, p.Diagnostics())
	}
	p.Layout()
	if got := p.DiagnosticReport().Count(DiagMissingResource); got != 2 {
		t.Errorf("a repeat noted the same url again: %d", got)
	}
}

func TestCheckViewportAndClamping(t *testing.T) {
	for _, tc := range []struct {
		w, h, dpr float64
		ok        bool
	}{
		{800, 600, 1, true},
		{1e9, 1e9, 64, true},
		{1e9 + 1, 600, 1, false},
		{0, 600, 1, false},
		{800, -1, 1, false},
		{math.NaN(), 600, 1, false},
		{800, 600, 0, false},
		{800, 600, 0.001, false},
		{800, 600, 65, false},
		{800, 600, math.Inf(1), false},
		{math.Inf(1), 600, 1, false},
	} {
		err := CheckViewport(tc.w, tc.h, tc.dpr)
		if (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrInvalidArgument)) {
			t.Errorf("CheckViewport(%v, %v, %v) = %v", tc.w, tc.h, tc.dpr, err)
		}
	}
	p := NewPage(Options{Width: math.Inf(1), Height: math.NaN(), DevicePixelRatio: 1000})
	if w, h := p.Viewport(); w != MaxViewport || h != 720 || p.DevicePixelRatio() != MaxDevicePixelRatio {
		t.Errorf("NewPage kept %v x %v at %v", w, h, p.DevicePixelRatio())
	}
	p.Resize(math.Inf(1), 100, 0.0001)
	if w, h := p.Viewport(); w != MaxViewport || h != 100 || p.DevicePixelRatio() != MinDevicePixelRatio {
		t.Errorf("Resize kept %v x %v at %v", w, h, p.DevicePixelRatio())
	}
}

// manyBlocks is a document of n paragraphs.
func manyBlocks(n int) string {
	return "<body>" + strings.Repeat("<p>lorem ipsum dolor sit amet</p>", n)
}

func TestLayoutContextCancels(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, manyBlocks(20000))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.LayoutContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("before: %v", err)
	}
	// Cancelled part way: a deadline shorter than the layout takes.
	ctx, cancel = context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)
	if err := p.LayoutContext(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	// The page recovers: a later layout with a live context equals a fresh one.
	if err := p.LayoutContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	fresh := newTestPage(t, manyBlocks(20000), 400, 300)
	if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
		t.Errorf("layout after a cancelled one differs from a fresh page:\n%s", firstDiff(a, b))
	}
}

func TestLayoutContextStopsMidway(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, manyBlocks(60000))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(5*time.Millisecond, cancel)
	start := time.Now()
	err := p.LayoutContext(ctx)
	if err == nil {
		t.Skip("layout finished before the cancel")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("a cancelled layout ran %v", d)
	}
}

func TestPaintAndPaginateContext(t *testing.T) {
	p := newTestPage(t, manyBlocks(200), 400, 300)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l := NewDisplayList()
	if err := p.PaintContext(ctx, l, PaintOptions{}); !errors.Is(err, context.Canceled) || l.Len() != 0 {
		t.Errorf("PaintContext before cancel: %v, %d items", err, l.Len())
	}
	if _, err := p.PaginateContext(ctx, PagedOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("PaginateContext before cancel: %v", err)
	}
	if err := p.PaintContext(context.Background(), l, PaintOptions{}); err != nil || l.Len() == 0 {
		t.Errorf("PaintContext after a cancelled call: %v, %d items", err, l.Len())
	}
}

func TestPaginateTruncated(t *testing.T) {
	src := "<body>" + strings.Repeat(`<div style="break-after:page">x</div>`, 20)
	for _, tc := range []struct {
		max       int
		pages     int
		truncated bool
	}{{0, 20, false}, {50, 20, false}, {20, 20, false}, {10, 10, true}, {1, 1, true}} {
		p := newTestPage(t, src, 400, 300)
		d, err := p.PaginateContext(context.Background(), PagedOptions{Width: 400, Height: 300, MaxPages: tc.max})
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Pages) != tc.pages || d.Truncated != tc.truncated {
			t.Errorf("MaxPages %d: %d pages, truncated %v; want %d, %v", tc.max, len(d.Pages), d.Truncated, tc.pages, tc.truncated)
		}
	}
}

func TestLayoutWorkLimitDegradesGracefully(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), Limits: Limits{MaxLayoutWork: 50}})
	if err := p.LoadDocument(parseHTML(t, manyBlocks(500))); err != nil {
		t.Fatal(err)
	}
	if err := p.LayoutContext(context.Background()); err != nil {
		t.Fatalf("the work limit is not an error: %v", err)
	}
	if p.DiagnosticReport().Count(DiagLimitExceeded) == 0 {
		t.Error("no limit-exceeded diagnostic after the work limit")
	}
	if p.work > 60 {
		t.Errorf("%d box layouts under a limit of 50", p.work)
	}
}

func TestDisplayListLimits(t *testing.T) {
	l := NewDisplayList()
	// Mask layers: 16 in a mask, the 17th is a limit.
	if err := l.PushMask(1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 16; i++ {
		if err := l.PushMaskLayer(ItemID(10+i), MaskAlpha, MaskCompositeAdd); err != nil {
			t.Fatalf("layer %d: %v", i, err)
		}
		l.PopMaskLayer()
	}
	if err := l.PushMaskLayer(99, MaskAlpha, MaskCompositeAdd); !errors.Is(err, ErrLimit) {
		t.Errorf("17th mask layer: %v", err)
	}
	// Filter operations: 32 and a blur of 4096 are fine; one more is a limit.
	l = NewDisplayList()
	ops := make([]FilterOp, 33)
	if err := l.PushFilter(1, ops[:32]); err != nil {
		t.Errorf("32 filter ops: %v", err)
	}
	if err := l.PushFilter(2, ops); !errors.Is(err, ErrLimit) {
		t.Errorf("33 filter ops: %v", err)
	}
	if err := l.PushFilter(3, []FilterOp{{Kind: FilterBlur, A: 4096}}); err != nil {
		t.Errorf("blur 4096: %v", err)
	}
	if err := l.PushFilter(4, []FilterOp{{Kind: FilterBlur, A: 4097}}); !errors.Is(err, ErrLimit) {
		t.Errorf("blur 4097: %v", err)
	}
	if err := l.PushFilter(5, nil); !errors.Is(err, ErrListStructure) {
		t.Errorf("empty filter chain: %v", err)
	}
	// Tag strings: counted over the whole list.
	l = NewDisplayList()
	l.strings = ListMaxStrings - 2
	if err := l.BeginTag(1, TagData{Role: TagFigure, Alt: "a", Link: "b"}); err != nil {
		t.Errorf("tag at the string limit: %v", err)
	}
	if err := l.BeginTag(2, TagData{Role: TagFigure, Lang: "en"}); !errors.Is(err, ErrLimit) {
		t.Errorf("tag past the string limit: %v", err)
	}
	// CloseScopes leaves a valid list.
	l = NewDisplayList()
	l.PushClipRect(1, Rect{W: 1, H: 1})
	l.PushGroup(2, 0.5, BlendNormal)
	if err := l.CloseScopes(); err != nil || l.Validate() != nil || l.OpenDepth() != 0 {
		t.Errorf("CloseScopes: %v %v depth %d", err, l.Validate(), l.OpenDepth())
	}
}

func TestPaintNestingPastTheScopeLimitIsNoted(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("<style>.q{overflow:hidden;border-radius:4px;padding:1px}</style><body>")
	for i := 0; i < 1000; i++ {
		sb.WriteString("<div class=q>")
	}
	sb.WriteString("x")
	sb.WriteString(strings.Repeat("</div>", 1000))
	p := newTestPage(t, sb.String(), 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	if p.DiagnosticReport().Count(DiagLimitExceeded) == 0 {
		t.Error("no limit-exceeded diagnostic for 1000 nested clips")
	}
	if l.OpenDepth() != 0 {
		t.Errorf("open depth %d after paint", l.OpenDepth())
	}
}
