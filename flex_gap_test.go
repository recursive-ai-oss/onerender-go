package onerender

import "testing"

// A flex shorthand whose basis is a bare non-zero number is invalid as a whole
// (Flexbox 1 section 7.1.1), so the item keeps its width and stretches.
func TestFlexShorthandWithUnitlessBasisIsDropped(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:400px;height:80px"><span id=a style="width:50px;margin:10px 0;flex:0 0 4">one</span></div>`, 800)
	wantRect(t, p, "a", 0, 10, 50, 60)
}

// flow-start and flow-end act as flex-start and flex-end in a flex container
// (CSS Box Alignment 3 section 5).
func TestFlexFlowStartFlowEnd(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:80px;height:80px;justify-content:flow-end"><i id=a style="display:block;width:20px;height:20px"></i></div>`+
		`<div style="display:flex;flex-direction:column;width:80px;height:80px;justify-content:flow-end"><i id=b style="display:block;width:20px;height:20px"></i></div>`+
		`<div style="display:flex;width:80px;height:80px;align-items:flow-end"><i id=c style="display:block;width:20px;height:20px"></i></div>`, 800)
	wantRect(t, p, "a", 60, 0, 20, 20)
	wantRect(t, p, "b", 0, 140, 20, 20)
	wantRect(t, p, "c", 0, 220, 20, 20)
}

// A negative flex-basis or flex-shrink is invalid and leaves the initial value
// (Flexbox 1 sections 7.2.2 and 7.2.3).
func TestFlexNegativeBasisAndShrinkAreDropped(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:100px;height:20px"><div id=a style="flex-basis:-50px;width:30px"></div><div id=b style="width:50px"></div></div>`+
		`<div style="display:flex;width:100px;height:20px"><div id=c style="width:100px;flex-shrink:-2"></div><div id=d style="width:100px;flex-shrink:-3"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 30, 20)
	wantRect(t, p, "c", 0, 20, 50, 20)
	wantRect(t, p, "d", 50, 20, 50, 20)
}

// Text that is only white space makes no flex item, even where white-space
// keeps it (CSS Flexbox 1 section 4), so it takes no share of the free space.
func TestFlexPreservedBlankTextMakesNoItem(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:200px;white-space:pre;justify-content:space-around"><div id=a style="width:30px;height:10px"></div> 	</div>`, 800)
	wantRect(t, p, "a", 85, 0, 30, 10)
}

// A table cell that clips and spans rows clips at the height of the span.
func TestRowspanCellClipsAtSpanHeight(t *testing.T) {
	l := paintPage2(t, `<table style="border-spacing:0"><tr><td id=c rowspan=2 style="padding:0;overflow:hidden"><div style="width:50px;height:30px"></div></td><td style="padding:0"><div style="width:10px;height:100px"></div></td></tr><tr><td style="padding:0"><div style="width:10px;height:100px"></div></td></tr></table>`)
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemPushClipRect {
			if it.Rect.H != 200 {
				t.Errorf("clip %v, want height 200", it.Rect)
			}
			return
		}
	}
	t.Fatal("no clip")
}

func paintPage2(t *testing.T, body string) *DisplayList {
	_, l := paintPage(t, "<!doctype html><style>"+flexTestCSS+"</style><body>"+body+"</body>")
	return l
}

// A percentage height inside an item of a column container with an indefinite
// height has nothing to resolve against: the item's size comes from its
// content, and flexing it to a number does not make it definite (CSS Flexbox
// 1 section 9.8).
func TestFlexColumnItemFromContentIsIndefiniteForPercentages(t *testing.T) {
	for _, basis := range []string{"flex:1 1 content", "flex:1 1", "flex:1 1 0%"} {
		p := flexPage(t, `<div style="display:flex;flex-direction:column"><div style="`+basis+`;height:100px;min-height:0"><div style="height:100px;width:100px"></div><div id=r style="height:100%;width:100px"></div></div></div>`, 800)
		if r := rectOf(t, p, "r"); r.H != 0 {
			t.Errorf("%s: percentage height resolved to %v, want 0", basis, r.H)
		}
	}
	// With a definite container height the percentage resolves.
	p := flexPage(t, `<div style="display:flex;flex-direction:column;height:100px"><div style="flex:1 1 content;min-height:0"><div id=r style="height:50%;width:10px"></div></div></div>`, 800)
	wantRect(t, p, "r", 0, 0, 10, 50)
}

// A stretched item obeys its max-height, also in a writing mode where that
// limit is the inline size (section 9.4 step 11).
func TestFlexStretchObeysMaxHeightInVerticalItem(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;height:110px"><div id=i style="writing-mode:vertical-lr;max-height:100px;line-height:0"><div style="display:inline-block;width:50px;height:55px"></div><div style="display:inline-block;width:50px;height:55px"></div></div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// The flex base size of an item is its content size, which ignores min-height
// (section 9.2 step 3); that holds for tables too.
func TestFlexBaseSizeIgnoresMinHeight(t *testing.T) {
	for _, disp := range []string{"block", "table"} {
		p := flexPage(t, `<div style="display:flex;flex-direction:column;height:200px"><div id=i style="display:`+disp+`;min-height:80px;flex:1 0 auto;width:100px"><div style="display:table-cell"><div style="height:1px"></div></div></div><div style="flex:1 0 1px"></div></div>`, 800)
		if r := rectOf(t, p, "i"); r.H != 100 {
			t.Errorf("%s item height %v, want 100", disp, r.H)
		}
	}
}

// The specified height of a table does not set its automatic minimum size, and
// a flex-basis smaller than that height shrinks it.
func TestFlexTableItemTakesFlexBasis(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;width:100px"><div id=i style="display:table;width:100px;height:500px;flex:0 0 100px"></div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// In a row container the main size of an item in a vertical writing mode is its
// block size, which its own width must not turn into a minimum.
func TestFlexOrthogonalItemMainSize(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;height:100px"><div id=i style="writing-mode:vertical-lr;width:500px;flex:0 0 100px"></div></div>`, 800)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// A single-line row container of a set height stretches an item that has a
// ratio; the item's width then follows the stretched height, also in the
// intrinsic width of an inline-flex container.
func TestInlineFlexWidthFollowsStretchedRatioItem(t *testing.T) {
	p := flexPage(t, `<div id=c style="display:inline-flex;height:100px"><div id=i style="aspect-ratio:1;align-self:stretch"></div></div>`, 800)
	wantRect(t, p, "c", 0, 0, 100, 100)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// A canvas with size containment keeps the ratio of its bitmap.
func TestCanvasSizeContainmentKeepsRatio(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;align-items:flex-start"><canvas id=i width=20 height=20 style="contain:size;width:100px"></canvas></div>`, 800, 600)
	wantRect(t, p, "i", 0, 0, 100, 100)
}

// Positioned descendants of flex items paint in the order of the items, not
// the order of the markup (CSS Flexbox 1 section 4.1).
func TestFlexItemOrderDecidesPositionedPaintOrder(t *testing.T) {
	_, l := paintPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;position:relative;height:100px;width:100px"><div style="order:2"><div style="position:absolute;inset:0;background:green"></div></div><div style="order:1"><div style="position:absolute;inset:0;background:red"></div></div></div>`)
	last := Color{}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect {
			last = it.Paint.Color
		}
	}
	if last.G < 0.4 || last.R > 0.1 {
		t.Errorf("topmost fill is %+v, want green", last)
	}
}

// An absolutely positioned child is not a flex item, so its order does not
// change where it paints.
func TestFlexOrderDoesNotMoveAbsolutelyPositionedChildren(t *testing.T) {
	_, l := paintPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;position:relative;height:100px;width:100px"><div style="position:absolute;order:10;width:100px;height:100px;background:red"></div><div style="position:absolute;order:5;width:100px;height:100px;background:green"></div></div>`)
	last := Color{}
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect {
			last = it.Paint.Color
		}
	}
	if last.G < 0.4 || last.R > 0.1 {
		t.Errorf("topmost fill is %+v, want green", last)
	}
}

// A horizontal scrollbar takes its room from the flex container's padding
// box, so a stretched item is shorter by the bar (CSS Overflow 3 section 3.4).
func TestFlexItemsStretchWithinScrollbarRoom(t *testing.T) {
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<!doctype html><body style="margin:0"><div style="display:flex;overflow:scroll;width:70px;height:70px"><div id=g style="margin-bottom:10px"></div></div>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	wantRect(t, p, "g", 0, 0, 0, 45)
}

// The end padding of a flex container's scrollable overflow follows an item
// where layout put it, not where position: relative moved it.
func TestFlexRelativeItemDoesNotPushEndPadding(t *testing.T) {
	p := flexPage(t, `<div id=c style="display:flex;overflow:auto;padding:10px;width:60px;height:60px"><div style="position:relative;right:-10px;bottom:-10px;flex-shrink:0;width:60px;height:60px"></div></div>`, 800)
	m, ok := p.ScrollMetrics(byID(t, p, "c"))
	if !ok || m.ScrollWidth > 80 || m.ScrollHeight > 80 {
		t.Errorf("scroll size %dx%d, want at most 80x80", m.ScrollWidth, m.ScrollHeight)
	}
}

// A table that is a flex item has the baseline of its first row, so
// align-self: baseline lines it up with a sibling's text.
func TestFlexTableItemBaseline(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;align-items:baseline;font-size:10px;line-height:10px;height:100px"><div id=a style="font-size:20px;line-height:20px">abc</div><div id=b style="display:table">base</div><div id=c>base</div></div>`, 800)
	if rb, rc := rectOf(t, p, "b"), rectOf(t, p, "c"); rb.Y != rc.Y {
		t.Errorf("table at y=%v, a block with the same text at y=%v", rb.Y, rc.Y)
	}
}

// A canvas without width and height attributes has no ratio under size
// containment, so its minimum sizes decide its box.
func TestContainedCanvasWithoutAttributesHasNoRatio(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><canvas id=i style="contain:size;min-width:25px;min-height:35px;width:min-content;height:min-content;float:left"></canvas>`, 800, 600)
	wantRect(t, p, "i", 0, 0, 25, 35)
}

// A column item whose height follows from its ratio and the container's
// width has a definite height for its children's percentages.
func TestColumnItemWithRatioHasDefiniteHeight(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;width:100px"><div id=a style="aspect-ratio:1/1"><div id=b style="height:100%"></div></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 100, 100)
	wantRect(t, p, "b", 0, 0, 100, 100)
}

// Off the left-right axis, justify-content: right acts as end of the
// container's writing mode, not as start (CSS Box Alignment 3 section 6.1).
func TestJustifyRightInVerticalRowReverseActsAsEnd(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;flex-direction:row-reverse;writing-mode:vertical-lr;height:200px;justify-content:right"><div id=a style="width:20px;flex:0 10px"></div></div>`, 800, 600)
	wantRect(t, p, "a", 0, 190, 20, 10)
}

// In a right-to-left column container every item, whatever its own writing
// mode and direction, starts at the container's cross start, which is the
// bottom of a vertical container (observed in browsers).
func TestFlexIslandItemFollowsContainerDirectionOnCrossAxis(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;flex-direction:column;writing-mode:vertical-lr;direction:rtl;height:100px;width:100px"><span id=a style="display:block;writing-mode:vertical-rl;direction:ltr;width:10px;height:6px"></span><span id=b style="display:block;writing-mode:vertical-lr;direction:rtl;width:10px;height:6px"></span></div>`, 800, 600)
	ra := rectOf(t, p, "a")
	rb := rectOf(t, p, "b")
	if ra.Y+ra.H != 100 || rb.Y+rb.H != 100 {
		t.Errorf("a=%+v b=%+v", ra, rb)
	}
}

// A canvas with no size attributes takes a CSS size that happens to equal
// the default bitmap size as a CSS size.
func TestCanvasCSSSizeEqualToDefaultBitmapSize(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;flex-direction:column;height:200px;float:left"><canvas id=a style="width:20px;min-height:0;border:1px solid;height:150px;flex:1 4 auto"></canvas><canvas id=b style="width:20px;min-height:0;border:1px solid;height:100px;flex:1 3 auto"></canvas></div>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 22, 116)
	wantRect(t, p, "b", 0, 116, 22, 84)
}

// The baseline of a column container with several lines in a horizontal
// writing mode is the baseline of its first item's text, not its border edge
// (CSS Flexbox 1 section 8.5).
func TestMultiLineColumnBaselineIsFirstItemText(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0;font:12px/12px serif"><span id=m style="display:inline-block;width:1px;height:0"></span><div id=c style="display:inline-flex;flex-direction:column;flex-wrap:wrap;width:40px;height:40px"><div style="height:20px">b</div><div style="height:20px">c</div><div style="height:20px">d</div></div>`, 800, 600)
	m, c := rectOf(t, p, "m"), rectOf(t, p, "c")
	if near(c.Y+20, m.Y) || !near(c.Y+10, m.Y) {
		t.Errorf("container top %v, marker baseline %v: want the first item's text baseline on the line's baseline", c.Y, m.Y)
	}
}

// An editable flex container with no items still reserves one line along its
// block axis, in a vertical writing mode as in a horizontal one.
func TestEmptyEditableFlexContainerHasALine(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div id=a contenteditable style="display:flex;writing-mode:vertical-rl;height:100px;font:20px/1 serif"></div><div id=b style="display:flex;writing-mode:vertical-rl;height:100px;font:20px/1 serif"></div>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 20, 100)
	wantRect(t, p, "b", 0, 100, 0, 100)
}

// Items aligned by their first baseline and items aligned by their last
// baseline form two groups that do not influence each other: the first group
// sits at the cross start, the second at the cross end.
func TestFirstAndLastBaselineItemsShareNoBaseline(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0;font:14px/16px serif"><div style="display:flex;height:50px"><div id=a style="align-self:baseline">one</div><div id=b style="align-self:last baseline">two<br>lines</div></div>`, 800, 600)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if !near(ra.Y, 0) || !near(rb.Y+rb.H, 50) {
		t.Errorf("a=%v b=%v, want a at the top and b at the bottom", ra, rb)
	}
}

// A text field in a column container brings its own content height to the
// container, as it does in a row.
func TestColumnContainerSizesToTextField(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div id=c style="display:flex;flex-direction:column"><input id=i></div><div id=r style="display:flex"><input id=j></div>`, 800, 600)
	c, r := rectOf(t, p, "c"), rectOf(t, p, "r")
	if c.H < 10 || !near(c.H, r.H) {
		t.Errorf("column container is %v high, row container %v", c.H, r.H)
	}
}

// A listbox select in a column container is as tall as in a block container.
func TestColumnContainerSizesToListbox(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="display:flex;flex-direction:column;width:100px"><select id=s multiple><option>test</option></select></div><div style="width:100px"><select id=r multiple style="width:100%"><option>test</option></select></div>`, 800, 600)
	s, r := rectOf(t, p, "s"), rectOf(t, p, "r")
	if s.H < 40 || !near(s.H, r.H) {
		t.Errorf("column item is %v high, block item %v", s.H, r.H)
	}
}

// A positioned child of a flex container with a safe alignment is only moved
// to the start where it would leave its containing block; when that block is
// an ancestor wider than the container, the child stays centred on it.
func TestSafeCenterStaticPositionChecksContainingBlock(t *testing.T) {
	p := newScriptPage(t, `<!doctype html><body style="margin:0"><div style="position:relative;width:200px"><div style="display:flex;flex-direction:column;height:50px;width:50px;margin-left:100px"><div id=a style="position:absolute;align-self:safe center;width:60px;height:40px"></div></div></div>`, 800, 600)
	wantRect(t, p, "a", 95, 0, 60, 40)
}

// In a column container, justify-content: right is not on the left-right
// axis and acts as start, like left.
func TestJustifyRightInColumnActsAsStart(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;height:100px;justify-content:right"><div id=a style="height:10px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 800, 10)
}
