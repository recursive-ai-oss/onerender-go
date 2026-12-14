package onerender

import "testing"

// The items of an orthogonal subgrid whose columns lie on the parent's rows
// share the baseline group of the parent's row they sit in: the horizontal
// item below hangs on the first baseline of the large text beside it (CSS Grid
// 2 section 9, subgrid alignment).
func TestOrthogonalSubgridItemJoinsParentRowBaselineGroup(t *testing.T) {
	p := newTestPage(t, `<!doctype html><meta charset=utf-8><body style='margin:0'><style>
html,body{font:16px/1 Ahem;padding:0;margin:0}
.grid{display:grid;grid-template-columns:50px 50px;grid-template-rows:auto auto;place-items:baseline start}
.subgrid{display:grid;grid-template-columns:subgrid;grid-row:1/3;grid-column:2;padding-bottom:20px;writing-mode:vertical-lr;place-items:start baseline}
.first{font-size:3em;grid-row:2}
.second{font-size:2em;grid-column:2;writing-mode:horizontal-tb}
</style><div class=grid><div class=first id=a>A</div><div class=subgrid id=s><div class=second id=b>A</div></div></div>`, 800, 600)
	wantRect(t, p, "a", 0, 0, 48, 48)
	wantRect(t, p, "b", 50, 12.8, 32, 32)
}
