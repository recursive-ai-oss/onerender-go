package onerender

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
)

// A vertical-rl root stacks its blocks from the right edge, and lines run
// down the viewport's height.
func TestVerticalRootRL(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl"><body style="margin:0"><div id=a style="width:30px;height:100px;margin-right:5px"></div><div id=b style="width:20px"></div></body></html>`, 400, 300)
	wantRect(t, p, "a", 365, 0, 30, 100)
	wantRect(t, p, "b", 345, 0, 20, 300)
}

func TestVerticalRootLR(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-lr"><body style="margin:0"><div id=a style="width:30px;height:100px;margin-right:5px"></div><div id=b style="width:20px"></div></body></html>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 30, 100)
	wantRect(t, p, "b", 35, 0, 20, 300)
}

// A vertical box in a horizontal page is as wide as its lines are tall.
func TestVerticalChildOfHorizontal(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=v style="writing-mode:vertical-rl;font:20px/20px Liberation Sans">ab<br>cd<br>ef</div><p id=h>x</p></body>`, 400, 300)
	wantRect(t, p, "v", 0, 0, 60, 22.24609375)
}

// incVertical mixes the vertical writing modes into the generated documents:
// after any edit the incremental layout must equal a full one.
var incVertical = []string{
	"writing-mode:vertical-rl", "writing-mode:vertical-lr", "writing-mode:horizontal-tb", "writing-mode:sideways-lr",
	"writing-mode:vertical-rl;width:80px;height:140px", "writing-mode:vertical-lr;display:inline-block",
}

func TestIncrementalVertical(t *testing.T) {
	for _, b := range []int64{6000, 16000, 26000} {
		incrementalMode(t, b, true, incMode{extra: incVertical, root: true})
	}
}

// A vertical box in a horizontal container of unknown height takes its line
// length from the initial containing block, so resizing the viewport's height
// changes it.
func TestVerticalIslandFollowsViewportHeight(t *testing.T) {
	src := `<body style="margin:0">x<section style="writing-mode:vertical-lr;display:inline-block;width:120px"><div style="writing-mode:horizontal-tb"><b style="writing-mode:vertical-lr">a longer run of words that wraps onto several lines of the vertical box</b></div></section></body>`
	doc := parseHTML(t, src)
	fonts := loadTestFonts(t)
	inc := NewPage(Options{Width: 480, Height: 360, Fonts: fonts})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	inc.SetViewport(391, 120)
	inc.Layout()
	full := NewPage(Options{Width: 391, Height: 120, Fonts: fonts})
	if err := full.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	full.Layout()
	if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
		t.Fatal(firstDiff(a, b))
	}
}

// A box that has its own frame measures its width in the frame of its
// container, so dropping the container's horizontal mode must measure again.
func TestVerticalIslandFollowsContainerMode(t *testing.T) {
	src := `<body><ul style="writing-mode:vertical-rl"><div><div style="writing-mode:horizontal-tb"><div style="writing-mode:sideways-lr">epsilon zeta eta</div></div></div></ul></body>`
	remove := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.RemoveAttribute(nodeAt(d, []int{1, 0, 0, 0}), "style")
	}
	if diff := editDiff(t, src, remove); diff != "" {
		t.Fatal(diff)
	}
}

// A flex item's automatic minimum is its min-content size, which counts the
// first line's text-indent: the word cannot shrink below word plus indent
// (CSS Text 3 section 7.1, CSS Flexbox 1 section 4.5).
func TestTextIndentInMinContent(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:flex;width:80px;font:20px/1 Liberation Sans"><span id=a style="text-indent:10px">wide</span><span id=b style="flex:none;width:30px">x</span></div></body>`, 400, 300)
	r := rectOf(t, p, "a")
	if r.W < 51.1 {
		t.Errorf("flex item narrower than word plus indent: %v", r)
	}
}

// The room a vertical box takes along its container's block axis comes from
// the nearest scroll container above it (Writing Modes 4 section 7.3.1), so
// dropping that container's height must lay the box out again even though the
// boxes between are unchanged.
func TestVerticalIslandFollowsAncestorLimit(t *testing.T) {
	src := `<body>a<ul style="overflow:hidden;height:25px">a<li><div>a<div style="width:120px;writing-mode:vertical-lr">epsilon zeta eta</div></div></li></ul></body>`
	remove := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.RemoveAttribute(nodeAt(d, []int{1, 1}), "style")
	}
	if diff := editDiff(t, src, remove); diff != "" {
		t.Fatal(diff)
	}
}

// A vertical box that gives its horizontal child room along the box's block
// axis through its physical width: dropping that width must lay the child out
// again, and the box's own height follows the child's (Writing Modes 4
// section 7.3.1).
func TestVerticalIslandFollowsContainerWidth(t *testing.T) {
	src := `<style>.c1{width:60px}</style><body style="margin:8px"><li class="c1" style="writing-mode:vertical-lr;display:inline-block"><div style="display:flow-root;writing-mode:horizontal-tb"><section><section>epsilon zeta eta</section></section></div></li></body>`
	drop := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, []int{1, 0}), "class", "c3")
	}
	if diff := editDiff(t, src, drop); diff != "" {
		t.Fatal(diff)
	}
}

// In a right-to-left vertical block container the over-constrained margin that
// gives way is the one at the inline start, the bottom edge, for boxes of the
// other flow and of horizontal mode alike (CSS 2.2 section 10.3.3). The
// expected offsets are those browsers give.
func TestVerticalRTLContainerPlacesOtherModesAtTheBottom(t *testing.T) {
	box := func(id, style string) string {
		return `<div id=c` + id + ` style="writing-mode:vertical-lr;direction:rtl;height:150px;width:150px"><div id=` + id + ` style="border:2px solid;` + style + `">p b c</div></div>`
	}
	p := newTestPage(t, `<body style="margin:0;font:12px Liberation Sans">`+
		box("a", "writing-mode:vertical-rl;height:6px;margin:11px 13px 17px 7px")+
		box("b", "writing-mode:horizontal-tb;width:30px;height:30px;margin:5px")+
		box("c", "writing-mode:horizontal-tb;width:6px;margin:11px 13px 17px 7px")+
		box("d", "writing-mode:vertical-lr;height:6px;margin:11px 13px 17px 7px"), 800, 800)
	for _, w := range []struct {
		id string
		y  float64
	}{{"a", 123}, {"b", 111}, {"c", 87}, {"d", 123}} {
		got := rectOf(t, p, w.id).Y - rectOf(t, p, "c"+w.id).Y
		if got != w.y {
			t.Errorf("%s: y offset %v, want %v", w.id, got, w.y)
		}
	}
}

// TestIncrementalVerticalSeeds runs the vertical-mode property over the number
// of seeds ONERENDER_VERTICAL_SEEDS names, from ONERENDER_VERTICAL_FIRST.
func TestIncrementalVerticalSeeds(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("ONERENDER_VERTICAL_SEEDS"))
	if n == 0 {
		t.Skip("set ONERENDER_VERTICAL_SEEDS to run")
	}
	first, _ := strconv.Atoi(os.Getenv("ONERENDER_VERTICAL_FIRST"))
	for s := first; s < first+n; s++ {
		t.Run(strconv.Itoa(s), func(t *testing.T) {
			runIncremental(t, 100000+int64(s), 14, true, incMode{extra: incVertical, root: true})
		})
	}
}

// A box whose own mode equals the one its container had is laid out in its
// container's frame; when the container's mode changes to another flow, it
// has a frame of its own, and the reverse, so the box's layout must be done
// again though neither it nor anything below it changed.
func TestVerticalIslandFollowsContainerModeChange(t *testing.T) {
	src := `<body><div style="writing-mode:vertical-rl"><div style="writing-mode:sideways-lr"><div style="box-sizing:border-box;width:100px;padding:10px;margin:10px">epsilon zeta eta</div></div></div></body>`
	set := func(mode string) func(*onehtml.Editor, *onehtml.Document) {
		return func(ed *onehtml.Editor, d *onehtml.Document) {
			_ = ed.SetAttribute(nodeAt(d, []int{1, 0}), "style", "writing-mode:"+mode)
		}
	}
	if diff := editDiff(t, src, set("sideways-lr")); diff != "" {
		t.Fatal(diff)
	}
	if diff := editDiff(t, strings.Replace(src, "vertical-rl", "sideways-lr", 1), set("vertical-rl")); diff != "" {
		t.Fatal(diff)
	}
}

// A block that kept its inputs while its container became a box with a frame
// of its own (an inline-block now, so its children are not boxes of another
// frame any longer) must not reuse the layout it had as one: its margins now
// collapse through its parent.
func TestVerticalLayoutCacheSeesTheFrame(t *testing.T) {
	src := `<body><div><ul style="writing-mode:sideways-lr"><section style="writing-mode:vertical-rl"><section style="margin:4px;padding:2px">gamma</section></section></ul></div></body>`
	set := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, []int{1, 0, 0}), "style", "display:inline-block;writing-mode:vertical-rl")
	}
	if diff := editDiff(t, src, set); diff != "" {
		t.Fatal(diff)
	}
}

// The room a box of another mode has along its container's block axis comes
// from the container's size, so an inline box that becomes an inline-block of
// a fixed width must measure the box inside it again although a rebuild kept
// that box and what it cached (Writing Modes 4 section 7.3.1).
func TestVerticalIslandMeasureFollowsParentSize(t *testing.T) {
	src := `<body><div style="writing-mode:vertical-lr"><b><span style="writing-mode:horizontal-tb">a longer run of words that wraps</span></b></div></body>`
	set := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, []int{1, 0, 0}), "style", "display:inline-block;width:120px")
	}
	if diff := editDiff(t, src, set); diff != "" {
		t.Fatal(diff)
	}
}

// incVerticalRegressions are seeds of the vertical-mode property (the numbers
// ONERENDER_VERTICAL_FIRST counts from) that once failed.
var incVerticalRegressions = []int{2044, 2474, 3098, 3781, 4397}

func TestIncrementalVerticalRegressions(t *testing.T) {
	for _, s := range incVerticalRegressions {
		t.Run(strconv.Itoa(s), func(t *testing.T) {
			runIncremental(t, 100000+int64(s), 14, true, incMode{extra: incVertical, root: true})
		})
	}
}
