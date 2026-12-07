package onerender

import (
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
