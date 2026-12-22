package onerender

import "testing"

// A box that may not be broken and does not fit the columns of one page is
// pushed past them, and the pagination has to carry that to the next pass.
func TestPaginateColumnsAroundTallUnbreakableBox(t *testing.T) {
	for _, src := range []string{
		`<div style="columns:2"><div style="break-inside:avoid;height:1300px">`,
		`<div style="column-count:2"><div style="break-inside:avoid-column"><div style="height:1500px">`,
		`<div style="columns:2"><p style="height:1500px"></p><p style="height:1500px">`,
	} {
		p := newTestPage(t, "<!DOCTYPE html><body>"+src, 800, 600)
		if d := p.Paginate(PagedOptions{}); len(d.Pages) < 2 {
			t.Errorf("%s: %d pages, want at least 2", src, len(d.Pages))
		}
	}
}
