package onerender

import "testing"

// A row added to a long table leaves the intrinsic widths of the cells around
// it as they were, also when the cells have a height of their own: text does
// not read the height around it, so nothing needs measuring again.
func TestTableRowInsertKeepsCellIntrinsics(t *testing.T) {
	for _, cellH := range []bool{false, true} {
		doc := parseHTML(t, tableRowsPage(500, false, cellH))
		p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		mid := doc.ElementByID("b").FirstChild()
		for range 250 {
			mid = mid.NextSibling()
		}
		ed := doc.Edit()
		if err := ed.InsertHTMLBefore(mid, `<tr><td>new<td>new row<td>1<td>2.50</tr>`); err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		p.ensureBoxes()
		m := p.boxOf[p.NodeOf(cs.New.ElementByID("t"))].cd().tmodel
		stale := 0
		for i := range m.cells {
			if !m.cells[i].box.intr.valid {
				stale++
			}
		}
		if stale != 0 {
			t.Errorf("cell height %v: %d of %d cells lost their intrinsic widths", cellH, stale, len(m.cells))
		}
	}
}
