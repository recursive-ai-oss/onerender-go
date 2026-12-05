package onerender

import "testing"

// textPos finds the first text fragment with the given text on any page and
// returns its page and its top offset inside the page area.
func textPos(pd *PagedDocument, text string) (page int, y float64, ok bool) {
	for i, pb := range pd.Pages {
		var found bool
		var walk func(f *Fragment, top float64)
		walk = func(f *Fragment, top float64) {
			for _, c := range f.Children {
				if found {
					return
				}
				if c.Kind == FragText && c.Text == text {
					page, y, found = i, top+c.Y, true
					return
				}
				walk(c, top+c.Y)
			}
		}
		walk(pb.Content, 0)
		if found {
			return page, y, true
		}
	}
	return 0, 0, false
}

const flexPageCSS = `<style>@page{size:300px 200px;margin:0}body{margin:0;font:10px/10px sans-serif}
.f{display:flex;flex-wrap:wrap}.i{contain:size;box-sizing:border-box;width:25%;height:40px}</style>`

// An item of a flex line that the page end would cut starts the next page,
// while the items that end before it stay (CSS Flexbox 1 section 12).
func TestPagedFlexLinePushesCutItem(t *testing.T) {
	_, pd := paginateHTML(t, flexPageCSS+`<div style="height:100px"></div><div class=f>
<div class=i style="margin-top:20px">a</div><div class=i>b</div>
<div class=i style="margin-top:20px;height:100px">c</div></div><div>after</div>`, 300, 200, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	pa, _, _ := textPos(pd, "a")
	pb, _, _ := textPos(pd, "b")
	pc, yc, _ := textPos(pd, "c")
	if pa != 0 || pb != 0 || pc != 1 {
		t.Errorf("items on pages %d %d %d, want 0 0 1", pa, pb, pc)
	}
	if yc > 10 {
		t.Errorf("pushed item text at %v, want at the top of the page", yc)
	}
	// The line grew by what the item was pushed down, so what follows it
	// starts below the item.
	pf, yf, _ := textPos(pd, "after")
	if pf != 1 || yf < 80 {
		t.Errorf("following block at page %d y %v, want page 1 below the pushed item", pf, yf)
	}
}

// Items of a later flex line that start below the page end begin the next
// page while the items of the line that fit stay on this one.
func TestPagedFlexLineKeepsFittingItems(t *testing.T) {
	_, pd := paginateHTML(t, flexPageCSS+`<div class=f>
<div class=i style="width:100%;height:150px">x</div>
<div class=i>b</div><div class=i style="height:140px">d</div><div class=i style="margin-top:100px">c</div></div>`, 300, 200, [4]float64{})
	pb, _, _ := textPos(pd, "b")
	pd2, _, _ := textPos(pd, "d")
	pc, _, _ := textPos(pd, "c")
	if pb != 0 || pd2 != 1 || pc != 1 {
		t.Errorf("items on pages %d %d %d, want 0 1 1", pb, pd2, pc)
	}
}

// A forced break before an item of the first line of a flex container breaks
// before the line: breaks do not fall between items that share a line.
func TestPagedFlexForcedBreakOnItemBreaksBeforeLine(t *testing.T) {
	_, pd := paginateHTML(t, flexPageCSS+`<div style="height:20px"></div><div class=f>
<div class=i>a</div><div class=i style="break-before:page">b</div></div>`, 300, 200, [4]float64{})
	pa, _, _ := textPos(pd, "a")
	pb, _, _ := textPos(pd, "b")
	if pa != 1 || pb != 1 {
		t.Errorf("items on pages %d %d, want both on 1", pa, pb)
	}
}

// A table row taller than its content breaks inside its spare room, with the
// content vertically centred or not.
func TestPagedTableRowBreaksInSpareRoom(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{size:300px 100px;margin:0}body{margin:0;font:10px/10px sans-serif}td{padding:0}</style>
<table style="border-collapse:collapse"><tr style="height:40px"><td>r0</td></tr><tr style="height:40px"><td>r1</td></tr><tr style="height:40px"><td>r2</td></tr></table>`, 300, 100, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	var last *Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		for _, c := range f.Children {
			if c.Kind == FragBox && c.Box != nil && c.Box.Style.Display == DisplayTableRow {
				last = c
			}
			walk(c)
		}
	}
	walk(pd.Pages[0].Content)
	// Rows 0 and 1 end at 80: row 2 has 20px on the first page.
	if last == nil {
		t.Fatalf("no row on the first page")
	}
	if last.H < 19 || last.H > 21 {
		t.Errorf("last row of the first page is %v high, want 20", last.H)
	}
}

// A repeated header does not take the border spacing above it again.
func TestPagedRepeatedHeaderTakesNoTopSpacing(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{size:300px 100px;margin:0}body{margin:0;font:10px/10px sans-serif}td,th{padding:0;height:30px}</style>
<table style="border-collapse:separate;border-spacing:0 4px"><thead><tr><th>H</th></tr></thead><tr><td>a</td></tr><tr><td>b</td></tr><tr><td>c</td></tr><tr><td>d</td></tr></table>`, 300, 100, [4]float64{})
	if len(pd.Pages) < 2 {
		t.Fatalf("%d pages, want several", len(pd.Pages))
	}
	var head *Fragment
	var walk func(f *Fragment)
	walk = func(f *Fragment) {
		for _, c := range f.Children {
			if head == nil && c.Kind == FragBox && c.Box != nil && c.Box.Style.Display == DisplayTableHeaderGroup {
				head = c
			}
			walk(c)
		}
	}
	walk(pd.Pages[1].Content)
	if head == nil {
		t.Fatalf("second page has no repeated header")
	}
	var table *Fragment
	var find func(f *Fragment)
	find = func(f *Fragment) {
		for _, c := range f.Children {
			if table == nil && c.Kind == FragBox && c.Box != nil && c.Box.Style.Display == DisplayTable {
				table = c
			}
			find(c)
		}
	}
	find(pd.Pages[1].Content)
	if table == nil || head.Y != 0 {
		t.Errorf("repeated header at %v in its table, want 0", head.Y)
	}
}

// Positioned boxes inside a box of no height are placed once by the page
// layer, not drawn again with the box that holds them.
func TestPagedPositionedBoxInEmptyBoxShownOnce(t *testing.T) {
	_, pd := paginateHTML(t, `<style>@page{size:300px 100px;margin:0}body{margin:0;font:10px/10px sans-serif}</style>
<div style="height:150px"></div><div style="position:relative"><div style="position:absolute;top:0">mark</div></div>`, 300, 100, [4]float64{})
	n := 0
	for _, pb := range pd.Pages {
		var walk func(f *Fragment)
		walk = func(f *Fragment) {
			for _, c := range f.Children {
				if c.Kind == FragText && c.Text == "mark" {
					n++
				}
				walk(c)
			}
		}
		walk(pb.Content)
	}
	if n != 1 {
		t.Errorf("positioned box's text is on the pages %d times, want once", n)
	}
}
