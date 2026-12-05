package onerender

import "testing"

// pagedByID returns where the element with the given id paints on the
// pages.
func pagedByID(t *testing.T, p *Page, pd *PagedDocument, id string) []PageFragment {
	t.Helper()
	for n := range p.tree.nodes {
		if v, ok := p.tree.Attr(NodeID(n), "id"); ok && v == id {
			return pd.Fragments(NodeID(n))
		}
	}
	t.Fatalf("no element with id %q", id)
	return nil
}

func TestPagedNoBreakAfterHeaderThatCannotHelp(t *testing.T) {
	// The first row is taller than the room left under the header, and a
	// page of its own would not hold it with the header drawn again either,
	// so breaking after the header gains nothing: the row stays and
	// overflows, and the header repeats above the next row (CSS Tables 3
	// section 3.2; observed in browsers).
	src := `<style>html,body{margin:0}</style><div style="display:table;width:100%"><div id="h" style="background:#eee;display:table-header-group;break-inside:avoid"><div style="height:100px"></div></div>` +
		`<div id="r1" style="background:#eee;display:table-row"><div style="height:530px;contain:size"></div></div><div id="r2" style="background:#eee;display:table-row"><div style="height:100px"></div></div></div>`
	p, pd := paginateHTML(t, src, 600, 600, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	if r := pagedByID(t, p, pd, "r1"); len(r) == 0 || r[0].Page != 0 || r[0].Box.Y != 100 {
		t.Fatalf("first row at %+v, want it on the first page below the header", r)
	}
	h := pagedByID(t, p, pd, "h")
	if len(h) != 2 {
		t.Fatalf("header on %+v, want both pages", h)
	}
	// The part of the first row that runs past the page stays under the
	// header; the second row starts below the header.
	if r := pagedByID(t, p, pd, "r2"); len(r) != 1 || r[0].Page != 1 || r[0].Box.Y != 100 {
		t.Fatalf("second row at %+v, want the second page at 100", r)
	}
}

func TestPagedFooterSitsAtPageEndOverCarriedBox(t *testing.T) {
	// A monolithic box taller than the pages carries on through them; the
	// repeated footer sits at the end of each page over it, and takes no room
	// from it (CSS Fragmentation 3 section 4.1; observed in browsers).
	src := `<style>html,body{margin:0}</style><div style="display:table;width:100%"><div id="f" style="background:#eee;display:table-footer-group;break-inside:avoid"><div style="height:20px"></div></div>` +
		`<div style="contain:size;height:500px"></div>x</div>`
	p, pd := paginateHTML(t, src, 300, 200, [4]float64{})
	f := pagedByID(t, p, pd, "f")
	if len(f) != len(pd.Pages) {
		t.Fatalf("footer on %d of %d pages", len(f), len(pd.Pages))
	}
	for _, fr := range f[:len(f)-1] {
		if fr.Box.Y != 180 {
			t.Fatalf("footer on page %d at %v, want 180", fr.Page, fr.Box.Y)
		}
	}
	if len(pd.Pages) != 3 {
		t.Fatalf("%d pages, want 3: the footer must not shorten the pages the box runs through", len(pd.Pages))
	}
}

func TestPagedClonedBoxCutByCarriedOverflowKeepsOneSetOfEdges(t *testing.T) {
	// A box with box-decoration-break: clone is cut by the pages only because
	// a monolithic box inside it runs on, so its edges are not drawn on every
	// page: the top border stays on the first page and the bottom border on
	// the last (CSS Fragmentation 3 section 5.3; observed in browsers).
	src := `<style>html,body{margin:0}</style><div id="d" style="box-decoration-break:clone;height:300px;border:solid black;border-width:20px 0"><div style="contain:size;height:700px;width:50%;background:#ff0"></div></div>`
	_, pd := paginateHTML(t, src, 200, 300, [4]float64{})
	if len(pd.Pages) < 3 {
		t.Fatalf("%d pages, want at least 3", len(pd.Pages))
	}
	d1 := pd.Pages[1].Content.Children[0].Children[0]
	// The monolithic box starts 20px into the strip and the second page 300px
	// in; a repeated top edge would push it 20px further down.
	if len(d1.Children) == 0 || d1.Children[0].Y != -280 {
		t.Fatalf("what the cloned box holds on the second page is at %v, want -280: its top edge is not drawn again", d1.Children[0].Y)
	}
}

func TestPagedColumnFlexGapCarriesOverBreak(t *testing.T) {
	// The gap between the items of a column flex container is not dropped at
	// a page break: the part the page has no room for starts the next one
	// (CSS Flexbox 1 section 12; observed in browsers).
	src := `<style>html,body{margin:0}.i{height:50px;contain:size}</style><div style="display:flex;flex-direction:column;row-gap:60px"><div class="i"></div><div id="b" class="i"></div></div>`
	p, pd := paginateHTML(t, src, 200, 80, [4]float64{})
	if len(pd.Pages) != 2 {
		t.Fatalf("%d pages, want 2", len(pd.Pages))
	}
	// 50 + 60 = 110: 30px of the gap fit below the first item, 30px are left
	// for the top of the second page.
	if b := pagedByID(t, p, pd, "b"); len(b) != 1 || b[0].Page != 1 || b[0].Box.Y != 30 {
		t.Fatalf("second item at %+v, want the second page at 30", b)
	}
}
