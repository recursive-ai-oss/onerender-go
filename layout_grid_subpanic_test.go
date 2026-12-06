package onerender

import "testing"

func TestSubgridOrthogonalAutoFillNames(t *testing.T) {
	newTestPage(t, `<style>
.grid{display:inline-grid;grid-auto-columns:15px;border:1px solid}
.subgrid{display:grid;grid-template-columns:subgrid;grid-column:3/span 4}
.grid>.subgrid>.subgrid{writing-mode:vertical-lr;grid-template-rows:subgrid;grid-template-columns:initial;grid-column:1/span 4;grid-auto-columns:8px;grid-auto-flow:column}
.f{grid-template-columns:subgrid repeat(auto-fill,[y]) [z] [z] [z] [z] [z]}
</style><div class=grid><div class='subgrid f'><div class=subgrid>
<div style="grid-row:y 5"></div><div style="grid-row:y -5"></div></div></div></div>`, 800, 600)
}
