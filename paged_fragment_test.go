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
