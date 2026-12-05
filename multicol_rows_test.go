package onerender

import "testing"

func TestColumnHeightAndWrapMakeRows(t *testing.T) {
	// CSS Multi-column 2: column-height sets the height of every row of
	// columns, column-wrap: wrap starts a new row after the last column, and
	// the row gap separates the rows.
	p := newTestPage(t, `<style>body{margin:0}</style><div id=m style="columns:2;column-height:25px;column-wrap:wrap;gap:4px 0;column-fill:auto;width:100px"><div id=c style="height:160px"></div></div>`, 800, 600)
	// 160px in columns of 25px is seven columns: four rows of two.
	wantRect(t, p, "m", 0, 0, 100, 4*25+3*4)
}

func TestColumnHeightWithNoWrapKeepsOneRow(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div id=m style="columns:2;column-height:100px;column-wrap:nowrap;gap:0;width:50px;height:400px"><div id=c style="height:400px"></div></div>`, 800, 600)
	// Four columns of 25px side by side, overflowing to the right.
	frags := p.fragIndex()[byID(t, p, "c")]
	if len(frags) != 4 {
		t.Fatalf("content has %d pieces, want 4", len(frags))
	}
	for i, fr := range frags {
		if !near(fr.f.H, 100) || !near(fr.f.W, 25) {
			t.Errorf("piece %d is %vx%v, want 25x100", i, fr.f.W, fr.f.H)
		}
	}
}

func TestForcedColumnBreakEndsABoxWhereItFalls(t *testing.T) {
	// CSS Fragmentation 3 section 5.1: a box cut by a forced break ends at
	// the break and does not fill the column.
	p := newTestPage(t, `<style>body{margin:0}</style><div style="columns:2;column-height:50px;column-wrap:wrap;width:100px;column-gap:0"><div id=w><div id=a style="height:5px"></div><div id=b style="break-before:column;height:5px"></div><div style="break-before:column;height:5px"></div></div></div>`, 800, 600)
	if r := rectOf(t, p, "w"); r.H > 6 && r.H < 50 {
		t.Errorf("wrapper %v", r)
	}
	frags := p.fragIndex()[byID(t, p, "w")]
	if len(frags) != 3 {
		t.Fatalf("wrapper has %d pieces, want 3", len(frags))
	}
	if h := frags[0].f.H; !near(h, 5) {
		t.Errorf("first piece is %v tall, want 5", h)
	}
}

func TestMulticolBaselineIsTheFirstColumnLine(t *testing.T) {
	// A multi-column container aligns on the baseline of its first line in
	// any column: the first column holds none here, the second a line.
	p := newTestPage(t, `<style>body{margin:0;font:20px/20px Liberation Sans}</style><div style="display:flex;align-items:baseline"><div id=a style="width:50px;height:100px"><br></div><div id=m style="columns:2;height:100px;column-fill:auto"><div style="width:50px;height:100px"></div><br></div></div>`, 800, 600)
	if r := rectOf(t, p, "a"); !near(r.Y, 0) {
		t.Errorf("first item top %v, want 0 (baselines aligned near the top)", r.Y)
	}
}
