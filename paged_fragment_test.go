package onerender

import "testing"

func TestPagedMulticolContinuesOnNextPage(t *testing.T) {
	// 30 lines of 20px in two columns on 160px pages: the first page holds
	// two full columns and the second balances the rest (CSS Multi-column 1
	// section 9).
	src := `<style>html,body{margin:0}</style><div style="column-count:2;column-gap:20px"><p style="margin:0;line-height:20px">` +
		"ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln<br>ln" + `</p></div>`
	_, pd := paginateHTML(t, src, 300, 200, [4]float64{20, 20, 20, 20})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	h0 := pd.Pages[0].Content.Children[0].Children[0].H
	h1 := pd.Pages[1].Content.Children[0].Children[0].H
	if h0 != 160 || h1 != 140 {
		t.Fatalf("container pieces are %v and %v high, want 160 and 140", h0, h1)
	}
}

func TestPagedMulticolForcedColumnOverflow(t *testing.T) {
	// Three forced columns in a two-column container: the third goes to the
	// next page.
	src := `<style>html,body{margin:0}</style><div style="column-count:2;column-gap:20px"><div style="height:30px">a</div><div style="height:30px;break-before:column">b</div><div style="height:30px;break-before:column">c</div></div>`
	_, pd := paginateHTML(t, src, 300, 200, [4]float64{20, 20, 20, 20})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
}

func TestPagedAbsoluteBoxBreaksAcrossPages(t *testing.T) {
	// A positioned box with a forced break inside is cut into the pages
	// (CSS Position 3 section 3.1; CSS Fragmentation 3 section 3).
	src := `<style>html,body{margin:0}</style><div style="position:absolute">one<div style="break-before:page">two</div></div>`
	_, pd := paginateHTML(t, src, 300, 200, [4]float64{20, 20, 20, 20})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
}

func TestPagedMulticolAvoidInsideTallBlocks(t *testing.T) {
	// A break-inside: avoid block taller than the page is broken anyway, and
	// the next one does not start in the room it leaves (CSS Fragmentation 3
	// section 4.4).
	src := `<style>html,body{margin:0} article{column-count:2;column-gap:0} article>div{width:100%;height:288px;break-inside:avoid;background:green}</style><article><div></div><div></div></article>`
	_, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	art := pd.Pages[0].Content.Children[0].Children[0]
	for _, col := range art.Children {
		t.Logf("column y %v h %v kids %d", col.Y, col.H, len(col.Children))
		for _, k := range col.Children {
			t.Logf("   kid y %v h %v", k.Y, k.H)
		}
	}
}

func TestPagedRootMarginTallerThanPage(t *testing.T) {
	// A margin above the root taller than the first page is cut off at the
	// page's end, so the content starts the second page at its own margin
	// (CSS Fragmentation 3 section 5.2).
	_, pd := paginateHTML(t, `<style>html{margin-top:960px}</style>text`, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	if body := pd.Pages[1].Content.Children[0]; body.Y != 8 {
		t.Fatalf("body on the second page is at %v, want 8", body.Y)
	}
}

func TestPagedFloatMarginBoxMustFit(t *testing.T) {
	// The float's border box fits the first page but its bottom margin does
	// not, so it starts the next page.
	src := `<style>html,body{margin:0}</style><div style="height:144px"></div><div style="float:left;width:192px;height:48px;margin-bottom:96px"></div>`
	_, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
}

func TestPagedInlineBlockOverflowCarriesOn(t *testing.T) {
	// An inline-block taller than the pages shows on each page it reaches.
	src := `<style>html,body{margin:0}</style><div style="display:inline-block;vertical-align:top;width:50px;height:350vh;background:red"></div><br>after`
	_, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 4 {
		t.Fatalf("%d pages, want 4", len(pd.Pages))
	}
	for i := 0; i < 3; i++ {
		if len(pd.Pages[i].Content.Children) == 0 || len(pd.Pages[i].Content.Children[0].Children) == 0 {
			t.Fatalf("page %d shows nothing of the box", i+1)
		}
	}
}

func TestPagedMonolithicAbsoluteOverflowExtendsPages(t *testing.T) {
	// What a box that cannot break holds below its own bottom edge reaches
	// the pages after it (CSS Fragmentation 3 section 4.1).
	src := `<style>html,body{margin:0}</style><div style="position:absolute;contain:size;width:50px;height:192px"><div style="height:576px;background:red"></div></div>`
	_, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) != 3 {
		t.Fatalf("%d pages, want 3", len(pd.Pages))
	}
	painted := false
	for _, k := range pd.Pages[2].Content.Children {
		if k.Box != nil && k.Box.Style.Position == PositionAbsolute {
			painted = true
		}
	}
	if !painted {
		t.Fatalf("the last page does not show the box whose overflow reaches it")
	}
}

func TestPagedViewportUnitsKeepFirstPageSize(t *testing.T) {
	// Pages of different sizes: viewport units stay at the first page's size
	// (observed in browsers).
	src := `<style>@page{size:300px 400px;margin:0} @page small{size:200px} body{margin:0}</style><div style="page:small">x</div><div style="width:100vw;height:100vh"></div>`
	_, pd := paginateHTML(t, src, 300, 400, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	box := pd.Pages[1].Content.Children[0].Children[0]
	if box.W != 200 || box.H != 200 {
		t.Fatalf("box is %vx%v, want 200x200", box.W, box.H)
	}
}

func TestPagedForcedBreakKeepsOnlyNextMargin(t *testing.T) {
	// The bottom margin of the box above a forced break stays above it.
	src := `<style>body{margin:0}</style><div style="margin:50px;height:300px"></div><div style="display:flow-root;break-before:page;height:400px"></div>`
	_, pd := paginateHTML(t, src, 400, 400, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
}

func TestPagedAbsoluteBreaksBesideFlowDoNotCutIt(t *testing.T) {
	// A forced break inside a positioned box continues that box on the next
	// page and adds the page; the in-flow content it overlaps stays whole on
	// the first.
	src := `<style>html,body{margin:0}</style><p>in flow text</p><div style="position:absolute;top:0">one<div style="break-before:page">two</div></div>`
	_, pd := paginateHTML(t, src, 300, 200, [4]float64{20, 20, 20, 20})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	for _, k := range pd.Pages[1].Content.Children {
		if k.Kind == FragLine {
			t.Fatalf("the in-flow line is on the second page")
		}
	}
}
