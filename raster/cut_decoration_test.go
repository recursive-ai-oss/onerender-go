package raster_test

import (
	"image/color"
	"testing"
)

// A rule whose box is as thin as its border still shows its dashes: the line
// is stroked along the middle of the side, from its start.
func TestColumnRuleDashedAsThinAsItsBorder(t *testing.T) {
	at := shot(t, `<div style="width:210px;height:60px;columns:2;column-gap:10px;column-rule:10px dashed #0f0;background:#000;orphans:1;widows:1;font:10px/30px sans-serif;color:#000">a<br>b</div>`)
	found := false
	for y := 0; y < 60; y++ {
		if at(100, y) == lime {
			found = true
		}
	}
	if !found {
		t.Fatal("no dash of the column rule was drawn")
	}
}

// An inset column rule paints as a ridge: two halves of different shade.
func TestColumnRuleInsetPaintsAsRidge(t *testing.T) {
	at := shot(t, `<div style="width:210px;height:60px;columns:2;column-gap:10px;column-rule:10px inset #0f0;background:#000;orphans:1;widows:1;font:10px/30px sans-serif;color:#000">a<br>b</div>`)
	if l, r := at(102, 20), at(107, 20); l == r || l == color4(0, 0, 0) || r == color4(0, 0, 0) {
		t.Fatalf("halves of the rule: %v and %v, want two shades", l, r)
	}
}

// A box cut by a column break is cut as one box: the corners at the cut are
// square and no box shadow is drawn along it (CSS Fragmentation 3 section
// 5.3, CSS Backgrounds 3 section 7.1).
func TestCutBoxHasSquareCornersAndNoShadowAtTheBreak(t *testing.T) {
	at := shot(t, `<div style="columns:2;column-gap:20px;column-fill:auto;width:180px;height:100px;margin:20px 0 0 20px"><div style="width:60px;height:150px;background:#00f;border-radius:30px;box-shadow:0 0 0 10px #f00"></div></div>`)
	// The first piece ends at the break: its bottom-left corner is square.
	if got := at(20, 118); got != blueC {
		t.Errorf("corner at the cut = %v, want the box's own colour", got)
	}
	// No shadow under the cut edge of the first piece.
	if got := at(50, 125); got != white {
		t.Errorf("below the cut = %v, want no shadow", got)
	}
}

func color4(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }

// The marker of a multi-column list item sits at its first line, even when a
// spanner comes before that line.
func TestMarkerOfMulticolItemFollowsFirstLine(t *testing.T) {
	at := shot(t, `<div style="display:list-item;columns:2;column-gap:0;width:150px;margin:0 0 0 50px;font:16px/20px sans-serif"><div style="column-span:all;height:60px"></div>text</div>`)
	dark := func(y0, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := 30; x < 50; x++ {
				if at(x, y) != white {
					return true
				}
			}
		}
		return false
	}
	if dark(0, 60) {
		t.Error("the marker was drawn above the spanner")
	}
	if !dark(60, 80) {
		t.Error("no marker beside the first line")
	}
}
