package onerender

import (
	"fmt"
	"testing"
)

// A row gap that lies between the last rows of a fragment and rows a forced
// break moved on is cut off with the break and carries no rule (CSS
// Fragmentation 3 section 5.2).
func TestGridRowGapBeforeForcedBreakHasNoRule(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><style>
.m{height:100px;width:320px;columns:3;column-fill:auto;column-gap:10px}
.g{display:grid;grid-template-columns:repeat(2,1fr);grid-template-rows:repeat(4,50px);column-gap:10px;row-gap:20px;row-rule:solid 10px rgb(255,0,0)}
</style><div class=m><div class=g><div></div><div></div><div></div><div></div><div></div><div style="break-before:column"></div><div></div><div></div></div></div></body>`, 800, 600)
	got := listRects(t, p, 1, 0, 0)
	want := []string{"0,55,100,10", "220,55,100,10"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("row rules = %v, want %v", got, want)
	}
}

// A column rule runs through a row gap that is the last content of a column.
func TestGridColumnRuleRunsThroughLastGapOfColumn(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><style>
.m{columns:2;column-fill:auto;height:330px;width:870px;column-gap:10px}
.g{display:grid;grid-template-columns:repeat(4,1fr);gap:10px;width:430px;height:430px;column-rule:5px solid rgb(0,0,255);column-rule-break:normal;row-rule:5px solid rgb(255,0,0);row-rule-break:normal}
</style><div class=m><div class=g><div style="grid-column:1/3;grid-row:1"></div><div style="grid-column:3;grid-row:1/3"></div><div style="grid-row:2/4"></div><div style="grid-column:2/4;grid-row:3"></div><div style="grid-column:2;grid-row:2"></div><div style="grid-column:4;grid-row:1/4"></div><div style="grid-column:1/4;grid-row:4"></div><div style="grid-column:4;grid-row:4"></div></div></div></body>`, 900, 400)
	got := listRects(t, p, 0, 0, 1)
	// The first column ends at 330, the end of the gap after the third row;
	// the rule between the first two columns of tracks runs to there.
	found := false
	for _, r := range got {
		found = found || r == "103,110,5,220"
	}
	if !found {
		t.Errorf("column rules = %v, want one at 103,110 running to 330", got)
	}
}

// Space that align-content leaves between flex lines is decorated in a
// fragmented container too.
func TestFragmentedFlexDecoratesSpaceBetweenLines(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><style>
.m{columns:2;height:87px;column-width:140px;width:290px;column-gap:10px}
.f{width:140px;display:flex;flex-wrap:wrap;row-rule:5px solid rgb(255,215,0);height:180px;align-content:space-between}
.f div{width:70px;height:50px}
</style><div class=m><div class=f><div></div><div></div><div></div><div></div><div></div><div></div></div></div></body>`, 400, 200)
	got := listRects(t, p, 1, 215.0/255, 0)
	want := []string{"0,55,140,5", "150,33,140,5"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("row rules = %v, want %v", got, want)
	}
}

// An item whose percentage height depends on an intrinsically sized row does
// not share baselines (CSS Grid 2 section 6.6): it is placed by its fallback
// alignment.
func TestGridCyclicPercentItemSkipsBaselineGroup(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><style>
.g{display:grid;grid-template-columns:50px 50px;align-items:baseline;font:20px/1 sans-serif}
</style><div class=g><div id=a style="height:100px">x<br>y</div><div id=b style="height:50%;padding-top:30px">z</div></div></body>`, 400, 300)
	if r := rectOf(t, p, "a"); r.Y != 0 {
		t.Errorf("item beside the percent-height item y = %g, want 0 (no shared baseline)", r.Y)
	}
}
