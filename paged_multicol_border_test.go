package onerender

import "testing"

// A multi-column box the pages cut is drawn like any other box the pages
// cut: its border is open at the cut, so the corners meet as they do for a
// plain box rather than as a closed double ring.
func TestPagedMulticolBorderOpenAtCuts(t *testing.T) {
	src := `<style>html,body{margin:0}div{border:double blue 12px;columns:2;column-gap:0;height:150%}</style><div><p style="height:200%;margin:0"></p></div>`
	_, pd := paginateHTML(t, src, 480, 288, [4]float64{48, 48, 48, 48})
	if len(pd.Pages) < 2 {
		t.Fatalf("%d pages, want at least 2", len(pd.Pages))
	}
	sides := func(page int) [4]float64 {
		l := NewDisplayList()
		if err := pd.PaintPage(l, page, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < l.Len(); i++ {
			if l.Item(i).Kind == ItemBorder {
				d := l.BorderOf(i)
				return [4]float64{d.Sides[0].Width, d.Sides[1].Width, d.Sides[2].Width, d.Sides[3].Width}
			}
		}
		t.Fatalf("page %d paints no border", page)
		return [4]float64{}
	}
	if got := sides(0); got[0] != 12 || got[2] != 0 {
		t.Errorf("first page border widths %v: want top 12 and bottom 0", got)
	}
	if got := sides(len(pd.Pages) - 1); got[0] != 0 || got[2] != 12 {
		t.Errorf("last page border widths %v: want top 0 and bottom 12", got)
	}
}
