package onerender

import "math"

// Rows of a long table laid out alone.
//
// A table of many rows that gains, loses or changes a few rows lays out only
// those rows again when the columns keep the widths they had. Every row of
// the table is laid out at the width of its columns and is as tall as its
// tallest cell (CSS 2.2 section 17.5.3), so a row that came out as before
// stays as it was and moves by the change of height of the rows above it. The
// column widths come from the widest cells of each column (section 17.5.2.2),
// or in a fixed table from the first row (section 17.5.2.1); they stay as they
// were while no changed cell is wider than the widest of its column and every
// column still has a cell that is.
//
// The shape this applies to is the plain one: separated borders, row groups
// that are plain tbody boxes, cells that span nothing, and no caption, column,
// percentage or specified height in the way. Anything else lays the table out
// whole, which gives the same answer.

const (
	// minAloneRows is the number of rows from which a table is kept for a
	// layout of its changed rows alone.
	minAloneRows = 64
	// maxAloneRows bounds the rows one such layout makes again.
	maxAloneRows = 2048
)

// tblKeep is what the last layout of a table leaves for the next.
type tblKeep struct {
	tb   *Box
	st   *Style
	tver uint64
	m    *tblModel
	// The flow the table was laid out in.
	cbX, cbW float64
	dir      Direction
	fixed    bool
	// cons are the column constraints of an automatic table, and for each
	// column how many cells have the widest minimum, the widest maximum and
	// any width at all.
	cons             []colCons
	minN, maxN, cntN []int32
	// The natural heights of the rows, the shared baselines of their cells.
	rowH, rowBase []float64
	hasBase       []bool
	gfrag         []*Fragment
	spare         []tblRow
}

// tblAlone is a layout of the rows of a table that changed.
type tblAlone struct {
	k *tblKeep
	m *tblModel
	// cells are the cells of the rows made again, and rows those rows, in
	// order; oldRow gives for every row its place in the last layout, or -1
	// for a row made again.
	cells  []int
	rows   []int
	oldRow []int32
}

// plainSpans reports whether a cell spans nothing: the colspan and rowspan
// attributes are absent or 1 (HTML Standard, forming a table).
func (c *layoutCtx) plainSpans(cb *Box) bool {
	if !c.isTag(cb, "td", "th") {
		return true
	}
	if v, ok := c.attrInt(cb.Node, "colspan"); ok && v != 1 {
		return false
	}
	if v, ok := c.attrInt(cb.Node, "rowspan"); ok && v != 1 {
		return false
	}
	return true
}

// aloneRowOK reports whether a row box has the plain shape a layout of rows
// alone handles.
func (c *layoutCtx) aloneRowOK(rb *Box) bool {
	st := rb.Style
	if rb.OutOfFlow || st.Display != DisplayTableRow || st.Visible == VisibilityCollapse || st.Height.Kind != LengthAuto && st.Height.Kind != LengthPx || rowIsCB(rb) {
		return false
	}
	for _, cb := range rb.Children {
		if cb.OutOfFlow || cb.Style.Display != DisplayTableCell || cb.Style.Position != PositionStatic || c.isIsland(cb) || !c.plainSpans(cb) {
			return false
		}
	}
	return true
}

// tableKeepable reports whether the table b, just laid out as m says, has the
// plain shape.
func (c *layoutCtx) tableKeepable(b *Box, m *tblModel, in *flowIn) bool {
	st := b.Style
	if !in.plainFlow() || m.collapse || len(m.caps) != 0 || len(m.colGrps) != 0 || len(m.groups) == 0 || len(m.rows) < minAloneRows || m.ncols == 0 ||
		st.Height.Kind != LengthAuto || st.MinHeight.Kind != LengthAuto || st.AspectRatio > 0 || st.Position != PositionStatic ||
		st.WritingMode != WritingModeHorizontalTb || b.Atomic || b.OutOfFlow || b == c.p.rootBox || isAbsContainingBlock(st) ||
		b.Parent != nil && (b.Parent.Style.IsFlexContainer() || b.Parent.Style.Display == DisplayTableCell) {
		return false
	}
	for j := range m.cols {
		if cc := &m.cols[j]; cc.box != nil || cc.grp != nil || cc.collapsed || cc.fixed >= 0 || cc.pct >= 0 {
			return false
		}
	}
	if len(b.Children) != len(m.groups) {
		return false
	}
	end := 0
	for gi := range m.groups {
		g := &m.groups[gi]
		gb := g.box
		if gb != b.Children[gi] || gb.OutOfFlow || gb.Style.Display != DisplayTableRowGroup || gb.Style.Height.Kind != LengthAuto || g.collapsed ||
			rowIsCB(gb) || g.r0 != end || g.r1-g.r0 != len(gb.Children) {
			return false
		}
		end = g.r1
	}
	if end != len(m.rows) {
		return false
	}
	for r := range m.rows {
		row := &m.rows[r]
		if row.group < 0 || row.collapsed || row.zero || row.pctH >= 0 || len(row.cells) != len(row.box.Children) || len(row.cells) > m.ncols ||
			!c.aloneRowOK(row.box) || row.memo.f == nil {
			return false
		}
		for _, ci := range row.cells {
			cl := &m.cells[ci]
			if cl.rs != 1 || cl.cs != 1 || cl.hidden || cl.pctDep || cl.softDep {
				return false
			}
		}
	}
	return true
}

// tableKeepSave notes what the layout of the table just made, when the table
// has the plain shape, for a later layout of its changed rows alone.
func (c *layoutCtx) tableKeepSave(b *Box, m *tblModel, in *flowIn, fixed bool, cons []colCons, ts *tableScratch, gf []*Fragment) {
	if b.cold != nil {
		b.cold.trows = nil
	}
	if len(m.rows) < minAloneRows || c.hintGen != 0 || !c.tableKeepable(b, m, in) {
		return
	}
	k := &tblKeep{tb: b, st: b.Style, tver: b.ver, m: m, cbX: in.cbX, cbW: in.cbW, dir: in.dir, fixed: fixed}
	k.rowH = append([]float64(nil), ts.rowH[:len(m.rows)]...)
	k.rowBase = append([]float64(nil), ts.rowBase[:len(m.rows)]...)
	k.hasBase = append([]bool(nil), ts.hasBase[:len(m.rows)]...)
	k.gfrag = append([]*Fragment(nil), gf...)
	for gi := range m.groups {
		m.groups[gi].ver = m.groups[gi].box.ver
	}
	for r := range m.rows {
		row := &m.rows[r]
		row.ver, row.kver = row.box.ver, row.box.kver
	}
	if !fixed {
		k.cons = append([]colCons(nil), cons...)
		k.minN = make([]int32, m.ncols)
		k.maxN = make([]int32, m.ncols)
		k.cntN = make([]int32, m.ncols)
		for i := range m.cells {
			cl := &m.cells[i]
			cl.km, cl.kx = cl.mn, cl.mx
			k.count(cl, 1)
		}
	}
	b.cdw().trows = k
}

// count adds d to the counts of the column cl is in, for the widths counted
// for it.
func (k *tblKeep) count(cl *tblCell, d int32) {
	j := cl.col
	k.cntN[j] += d
	if cl.km == k.cons[j].min {
		k.minN[j] += d
	}
	if cl.kx == k.cons[j].max {
		k.maxN[j] += d
	}
}

// tableAlonePlan decides whether the table b can be laid out by its changed
// rows alone, and if so updates the model it kept to the rows b has now. It
// returns nil, leaving the table to be laid out whole, otherwise.
func (c *layoutCtx) tableAlonePlan(b *Box, in *flowIn, k *tblKeep) *tblAlone {
	m := k.m
	if m == nil || k.tb != b || b.Style != k.st || b.ver != k.tver || !in.plainFlow() || in.cbX != k.cbX || in.cbW != k.cbW || in.dir != k.dir ||
		k.fixed != (b.Style.Table.Fixed && tableWidthIsDefinite(b.Style, in)) || m.inUse || c.hintGen != 0 || c.p.paged != nil || !c.containedPlain() || len(b.Children) != len(m.groups) ||
		len(m.cells) > 2*len(m.rows)*m.ncols+4096 {
		return nil
	}
	al := &tblAlone{k: k, m: m}
	nOld := len(m.rows)
	// Find the rows that are as they were: same box, nothing marked since.
	total := 0
	for gi := range m.groups {
		g := &m.groups[gi]
		gb := b.Children[gi]
		if gb != g.box || gb.ver != g.ver || gb.OutOfFlow {
			return nil
		}
		total += len(gb.Children)
	}
	oldUsed := make([]bool, nOld)
	rows2 := k.spare[:0]
	if cap(rows2) < total {
		rows2 = make([]tblRow, 0, total+total/8+8)
	}
	oldRow := make([]int32, 0, total)
	var made []int // new indices of the rows made again
	for gi := range m.groups {
		g := &m.groups[gi]
		old := m.rows[g.r0:g.r1]
		kids := b.Children[gi].Children
		p := 0
		for p < len(old) && p < len(kids) && old[p].box == kids[p] {
			p++
		}
		s := 0
		for s < len(old)-p && s < len(kids)-p && old[len(old)-1-s].box == kids[len(kids)-1-s] {
			s++
		}
		for i, rb := range kids {
			oi := -1
			switch {
			case i < p:
				oi = g.r0 + i
			case i >= len(kids)-s:
				oi = g.r0 + len(old) - (len(kids) - i)
			}
			if oi >= 0 {
				or := &m.rows[oi]
				if or.ver != rb.ver || or.kver != rb.kver || !rb.clean() {
					oi = -1
				}
			}
			if oi >= 0 {
				oldUsed[oi] = true
				rows2 = append(rows2, m.rows[oi])
				oldRow = append(oldRow, int32(oi))
				continue
			}
			if !c.aloneRowOK(rb) {
				return nil
			}
			made = append(made, len(rows2))
			row := tblRow{box: rb, group: gi, specH: -1, pctH: -1, ver: rb.ver, kver: rb.kver}
			if h := rb.Style.Height; h.Kind == LengthPx {
				row.specH = math.Max(h.Px, 0)
			}
			rows2 = append(rows2, row)
			oldRow = append(oldRow, -1)
			if len(made) > maxAloneRows {
				return nil
			}
		}
	}
	// The cells of the rows made again, measured as the whole table would.
	var nc []tblCell
	var ncRow []int
	for _, ri := range made {
		rb := rows2[ri].box
		if len(rb.Children) > m.ncols {
			return nil
		}
		for col, cb := range rb.Children {
			cl := tblCell{box: cb, row: ri, col: col, rs: 1, cs: 1, fixedW: -1, pct: -1, maxW: math.Inf(1)}
			if !k.fixed {
				c.measureCell(&cl, 0)
				cl.km, cl.kx = cl.mn, cl.mx
			}
			nc = append(nc, cl)
			ncRow = append(ncRow, ri)
		}
	}
	if k.fixed {
		// The columns come from the first row.
		if len(rows2) == 0 || oldRow[0] != 0 {
			return nil
		}
	} else {
		// The columns keep their widths when no cell that goes is the only
		// one of its column to reach a width and no cell that comes is wider.
		cons, minN, maxN, cntN := k.cons, append([]int32(nil), k.minN...), append([]int32(nil), k.maxN...), append([]int32(nil), k.cntN...)
		tmp := &tblKeep{cons: cons, minN: minN, maxN: maxN, cntN: cntN}
		for r := range oldUsed {
			if oldUsed[r] {
				continue
			}
			for _, ci := range m.rows[r].cells {
				cl := &m.cells[ci]
				if cl.fixedW >= 0 || cl.pct >= 0 {
					return nil
				}
				tmp.count(cl, -1)
			}
		}
		for i := range nc {
			cl := &nc[i]
			if cl.fixedW >= 0 || cl.pct >= 0 || cl.mn > cons[cl.col].min || cl.mx > cons[cl.col].max {
				return nil
			}
			tmp.count(cl, 1)
		}
		for j := range cons {
			if tmp.cntN[j] == 0 || cons[j].min > 0 && tmp.minN[j] == 0 || cons[j].max > 0 && tmp.maxN[j] == 0 {
				return nil
			}
		}
		k.minN, k.maxN, k.cntN = tmp.minN, tmp.maxN, tmp.cntN
	}
	// The model becomes the one a build would make, except for the cells of
	// rows that stand, whose places in the list of cells are kept.
	if b.cold != nil && b.cold.tmodel == m {
		b.cold.tmodel = nil
	}
	base := len(m.cells)
	m.cells = append(m.cells, nc...)
	for i := range nc {
		ri := ncRow[i]
		rows2[ri].cells = append(rows2[ri].cells, base+i)
	}
	k.spare = m.rows[:0]
	m.rows = rows2
	m.stale, m.deps = true, nil
	end := 0
	for gi := range m.groups {
		g := &m.groups[gi]
		g.r0, g.r1 = end, end+len(b.Children[gi].Children)
		end = g.r1
	}
	for _, ri := range made {
		for _, ci := range m.rows[ri].cells {
			m.cells[ci].row = ri
		}
		al.cells = append(al.cells, m.rows[ri].cells...)
	}
	al.rows, al.oldRow = made, oldRow
	return al
}

// seed copies the heights of the rows that stand from the last layout.
func (al *tblAlone) seed(rowH, rowBase []float64, hasBase []bool) {
	k := al.k
	for r, o := range al.oldRow {
		if o >= 0 {
			rowH[r], rowBase[r], hasBase[r] = k.rowH[o], k.rowBase[o], k.hasBase[o]
		}
	}
}

// tableKeepAfterAlone notes the layout of the changed rows for the next one.
func (c *layoutCtx) tableKeepAfterAlone(b *Box, al *tblAlone, ts *tableScratch, gf []*Fragment) {
	k := al.k
	n := len(al.m.rows)
	k.rowH = append(k.rowH[:0], ts.rowH[:n]...)
	k.rowBase = append(k.rowBase[:0], ts.rowBase[:n]...)
	k.hasBase = append(k.hasBase[:0], ts.hasBase[:n]...)
	c.carryCullInfo(al, k.gfrag, gf)
	copy(k.gfrag, gf)
	k.tver = b.ver
	for gi := range al.m.groups {
		al.m.groups[gi].ver = al.m.groups[gi].box.ver
	}
	c.p.tableRowsAlone++
}

// tableClearFlagsAlone is tableClearFlags for the rows made again.
func (c *layoutCtx) tableClearFlagsAlone(al *tblAlone) {
	m := al.m
	for _, ri := range al.rows {
		r := m.rows[ri].box
		r.dirty, r.sub = false, false
	}
	for i := range m.groups {
		g := m.groups[i].box
		g.dirty, g.sub = false, false
	}
}

// carryCullInfo hands the search information a paint made for the rows of each
// row group (see cullInfo) to the group's new fragment, when this layout is
// the only change since that paint. A row that stands is the fragment it was,
// so what was found out about it holds; only the rows made again, and the
// places where two rows that were not neighbours now meet, are examined. A
// paint after such an edit then finds the visible rows of a table of any
// length without looking at each row.
func (c *layoutCtx) carryCullInfo(al *tblAlone, oldG, newG []*Fragment) {
	pg := c.p
	if len(pg.cullKids) == 0 {
		return
	}
	now := [4]int{pg.layouts, pg.paintGen, pg.editLayouts, pg.recolLayouts}
	m := al.m
	for gi := range m.groups {
		if gi >= len(oldG) || gi >= len(newG) || oldG[gi] == nil || newG[gi] == nil {
			continue
		}
		of, nf := oldG[gi], newG[gi]
		info, have := pg.cullKids[of]
		if !have || !info.ok || len(info.keep) != 0 || info.stamp != [4]int{now[0] - 1, now[1], now[2], now[3]} {
			continue
		}
		g := &m.groups[gi]
		if len(nf.Children) != g.r1-g.r0 || nf.Box != g.box {
			continue
		}
		ok := true
		for r := g.r0; r < g.r1 && ok; r++ {
			ch := nf.Children[r-g.r0]
			fresh := al.oldRow[r] < 0
			if fresh {
				if ch.Kind != FragBox || ch.Box == nil || ch.Box.Style == nil || !cullableBox(ch) {
					ok = false
					break
				}
				if ov := fragOverflow(ch); !clipsContent(ch) && (ov.Y < 0 || ov.Y+ov.H > ch.H) {
					ok = false
					break
				}
			}
			if r == g.r0 || !fresh && al.oldRow[r-1] >= 0 && al.oldRow[r]-al.oldRow[r-1] == 1 {
				continue
			}
			prev := nf.Children[r-1-g.r0]
			if ch.Y < prev.Y || ch.Y+ch.H < prev.Y+prev.H {
				ok = false
			}
		}
		if !ok {
			continue
		}
		pg.cullKids[nf] = cullKidsInfo{stamp: now, ok: true}
		pg.cullCarried++
		if len(pg.cullCarry) < 64 {
			pg.cullCarry = append(pg.cullCarry, nf)
		}
	}
}
