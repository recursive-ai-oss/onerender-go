package onerender

import "testing"

// A fixed box can anchor to a box inside fixed boxes nested around it, which
// are placed after it in the same round (CSS Anchor Positioning 1 section 2.3).
func TestAnchorInNestedFixedBoxes(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:fixed"><div style="position:fixed"><div style="position:fixed"><div style="anchor-name:--a;width:30px;height:20px"></div></div></div></div>
<div id=t style="position:fixed;position-anchor:--a;width:anchor-size(width);height:anchor-size(height)"></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 0, 30, 20)
}

// An inline anchor split around a block takes the box of the blocks and of
// the lines around them, and a box that is a block child of the same inline
// containing block finds it (CSS 2.2 section 9.2.1.1).
func TestAnchorInlineSplitAroundBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/1 Ahem"><div style="width:220px"><div style="position:relative">Lorem ipsum
<span style="anchor-name:--a">dolor<div style="width:120px">sit</div>amet</span>
<span id=t style="position:absolute;position-anchor:--a;top:anchor(top);left:anchor(left);width:anchor-size(width);height:anchor-size(height)"></span></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 20, 220, 60)
}

// A block child of a positioned inline box finds an anchor in a sibling block.
func TestAnchorInlineContainingBlockSiblingBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;height:100px"><span style="position:relative"><div><div style="anchor-name:--a;width:50px;height:100px"></div></div>
<div id=t style="position:absolute;position-anchor:--a;left:anchor(right);top:anchor(top);width:50px;height:100px"></div></span></div></body>`, 500, 400)
	wantRect(t, p, "t", 50, 0, 50, 100)
}

// An area beside an anchor outside the grid area that bounds the box is laid
// out from the anchor's edge, not clamped into the area (CSS Grid 2 section
// 9.4 gives the original containing block).
func TestPositionAreaOutsideGridArea(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:grid;grid:150px 100px / 200px 300px;position:relative">
<div style="grid-column:2;grid-row:2;anchor-name:--f"></div>
<div id=t style="position:absolute;grid-column:1;grid-row:1;position-anchor:--f;position-area:top right;width:60px;height:10px"></div></div></body>`, 800, 400)
	wantRect(t, p, "t", 500, 140, 60, 10)
}

// An area that reaches past the containing block next to an anchor outside
// it is the box's alignment container.
func TestPositionAreaPastContainingBlock(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="position:relative;width:100px;height:100px"><div style="position:absolute;left:200px;top:200px;width:100px;height:100px;anchor-name:--a"></div>
<div id=t style="position:absolute;inset:0;position-anchor:--a;position-area:top left;width:50px;height:50px"></div></div></body>`, 800, 600)
	wantRect(t, p, "t", 150, 150, 50, 50)
}

// Boxes in right-to-left text come in visual order; an anchored box still
// finds an anchor that follows it visually.
func TestAnchorRTLLineOrder(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;direction:rtl;display:inline"><div style="position:fixed;top:0;right:0;height:30px;width:40px;anchor-name:--a"></div>
<div id=t style="position:fixed;position-anchor:--a;top:calc(anchor(bottom) + 5px);right:0;width:50px;height:20px"></div></body>`, 800, 400)
	wantRect(t, p, "t", 750, 35, 50, 20)
}

// Of several anchors with one name, the last in tree order is the default
// answer, also when the earlier one is positioned and its fragments are met
// after the later one's, in a column further on (CSS Anchor Positioning 1
// section 2.3).
func TestAnchorNameLastInTreeOrderAcrossColumns(t *testing.T) {
	p := regressPage(t, `<style>.a{anchor-name:--a;width:10px}</style>`+
		`<div style="columns:3;column-fill:auto;column-gap:0;width:300px;height:100px;position:relative"><div style="position:relative">`+
		`<div class=a style="position:absolute;top:220px;height:50px"></div>`+
		`<div class=a id=s style="height:150px"></div>`+
		`<div id=t style="position:absolute;left:anchor(--a left);top:anchor(--a top);width:5px;height:5px"></div>`+
		`</div></div>`, 400, 300)
	// The static anchor starts at the top of the flow; the positioned one is
	// 220px down, in the third column.
	rs := p.Rects(byID(t, p, "t"))
	if len(rs) == 0 || !near(rs[0].Y, 0) {
		t.Fatalf("target = %v, want it at the static anchor's top (0)", rs)
	}
}
