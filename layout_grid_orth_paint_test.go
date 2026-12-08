package onerender

import "testing"

// Items of the other writing mode inside nested subgrids are measured more
// than once while the tracks are sized; none of the fragments those
// measurements leave behind may reach the display list.
func TestOrthogonalSubgridItemsPaint(t *testing.T) {
	modes := []string{"horizontal-tb", "vertical-rl"}
	body := ""
	for _, outer := range modes {
		for _, mid := range modes {
			for _, item := range modes {
				body += `<div style="display:grid;padding:5px;writing-mode:` + outer + `">` +
					`<div style="display:grid;grid-template:subgrid/subgrid;writing-mode:` + mid + `">` +
					`<div style="writing-mode:` + item + `">1234</div></div></div>`
			}
		}
	}
	p := gridPage(t, `<div style="display:grid;font:20px/1 sans-serif;place-items:start">`+body+`</div>`, 800)
	if err := p.Paint(NewDisplayList(), PaintOptions{}); err != nil {
		t.Fatal(err)
	}
}

// A fragment mapped into another writing-mode frame points at the glyph runs
// of the fragment it was made from; freeing that fragment must neither clear
// the list nor hand its runs to the next layout.
func TestMappedFragmentKeepsItsRunsWhenTheSourceIsFreed(t *testing.T) {
	var pl fragPool
	run := &GlyphRun{Glyphs: []uint16{1, 2}}
	src := &Fragment{Runs: []*GlyphRun{run}}
	cp := copyFrag(src)
	pl.release(src)
	if len(cp.Runs) != 1 || cp.Runs[0] != run {
		t.Fatalf("copy lost its runs: %v", cp.Runs)
	}
	if len(pl.runs) != 0 {
		t.Errorf("the pool took %d runs the copy still uses", len(pl.runs))
	}
}
