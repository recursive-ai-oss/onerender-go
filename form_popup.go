package onerender

import (
	"math"
	"strconv"
)

// The popups of the date, time, colour and datalist controls: a calendar, a
// time list, a palette with a hex entry, and a list of suggestions. HTML
// leaves the pickers to the user agent (HTML Standard section 4.10.5.1.7 and
// following, "may show a user interface"); the page draws them in the top
// layer in the display list, and they take the pointer and the keyboard as
// the drop-down of a select does. A popup is made again from the control's
// state whenever it is painted, hit or keyed, so it never goes stale.

// popOp is what pressing a cell of a popup does.
type popOp uint8

const (
	opNone popOp = iota
	opPrev
	opNext
	opDay
	opMonth
	opHour
	opMinute
	opAMPM
	opClear
	opToday
	opSwatch
	opItem
)

// popCell is one thing in a popup: a button, a day, a row.
type popCell struct {
	r     Rect // relative to the popup's box
	text  string
	text2 string // a second, quieter text at the end of a row
	op    popOp
	arg   int64
	sel   bool // the chosen one
	cur   bool // where the keyboard is
	dis   bool
	dim   bool // outside the month shown
	left  bool // text sits at the start of the cell
	sw    Color
	hasSw bool
}

// popup is a popup's box and its cells.
type popup struct {
	box   Rect
	cells []popCell
}

// popState is what an open popup remembers.
type popState struct {
	view int64 // the month a calendar shows (months since 1970-01), or the year of a month grid
	cur  int64 // where the keyboard is: a day, a month index, a swatch, a row
	col  int   // the column of a time list the keyboard is in
	hot  int   // the cell under the pointer, -1 for none
	hex  string
	orig string // the value the picker opened on
	// first is the first row a time list column shows once the user has
	// scrolled it (scrolled says so); before that a column is centred on its
	// chosen value as far as it scrolls.
	first    [3]int
	scrolled [3]bool
	// dragY is where a touch drag over a time list last was, dragCol the
	// column it scrolls (-1 for none) and dragMoved whether it has moved.
	dragY     float64
	dragCol   int
	dragMoved bool
	// wheelAcc carries the part of a row a pixel wheel has not yet scrolled.
	wheelAcc float64
}

// hasPopup reports whether the control can open a popup now.
func (p *Page) hasPopup(id NodeID, c *ctl) bool {
	if c == nil || p.Disabled(id) {
		return false
	}
	switch {
	case c.dt != nil, c.kind == ckColor:
		return c.kind == ckColor || !p.tree.attrBool(id, "readonly")
	case c.kind == ckText:
		return len(p.datalistOptions(id, c)) > 0
	}
	return false
}

// openPopup opens the popup of a control, if it has one.
func (p *Page) openPopup(id NodeID, c *ctl) {
	if !p.hasPopup(id, c) {
		return
	}
	if c.dt != nil && p.hostPicksDate(id, c) {
		return
	}
	in := p.in()
	c.pop = &popState{hot: -1, orig: c.value, dragCol: -1}
	in.open = id
	st := c.pop
	switch {
	case c.dt != nil:
		s := c.dt
		s.today = in.today
		days, ok := dtSelectedDays(s)
		if !ok {
			days = daysFromCivil(s.today[0], s.today[1], s.today[2])
		}
		switch s.kind {
		case dtMonth:
			y := int64(s.v[fYear])
			if s.v[fYear] < 1 {
				y = int64(s.today[0])
			}
			st.view = y
			st.cur = (y-1970)*12 + int64(max(s.v[fMonth], 1)-1)
		default:
			y, m, _ := civilFromDays(days)
			st.view = int64(y-1970)*12 + int64(m-1)
			st.cur = days
		}
		if s.kind == dtLocal {
			st.col = -1
		}
	case c.kind == ckColor:
		st.cur = 0
		for i, h := range p.paletteFor(id) {
			if h == c.value {
				st.cur = int64(i)
			}
		}
	default:
		st.cur = -1
	}
	p.tree.mark(id, dirtyAttrs)
}

// closePopup closes any open popup.
func (p *Page) closePopup() {
	if in := p.in(); in.open != NoNode {
		in.open = NoNode
	}
}

// dtSelectedDays is the day the date fields name, when they name one.
func dtSelectedDays(s *dtState) (int64, bool) {
	switch s.kind {
	case dtDate, dtLocal:
		y, m, d := s.v[fYear], s.v[fMonth], s.v[fDay]
		if y >= 1 && m >= 1 && d >= 1 && d <= daysInMonth(y, m) {
			return daysFromCivil(y, m, d), true
		}
	case dtWeek:
		y, w := s.v[fYear], s.v[fWeek]
		if y >= 1 && w >= 1 && w <= weeksInYear(y) {
			return week1Monday(y) + int64(w-1)*7, true
		}
	}
	return 0, false
}

// popMetrics are the sizes a popup is drawn with, from the control's text.
type popMetrics struct {
	row, col, pad float64
	line          float64
}

func (p *Page) popMetricsOf(st *Style) popMetrics {
	line, _, _ := p.lineBox(st)
	row := math.Round(line + 13)
	return popMetrics{row: row, col: row + 4, pad: 8, line: line}
}

// placePopup puts a popup of size w by h under the control, or above it when
// there is no room below and room above. A popup that fits neither way stays
// under the control and extends past the viewport, as a browser's does.
func (p *Page) placePopup(r Rect, w, h float64) Rect {
	vw, vh := p.Viewport()
	y := r.Y + r.H
	if y+h > vh && r.Y >= h {
		y = r.Y - h
	}
	x := math.Min(r.X, math.Max(0, vw-w))
	return Rect{x, y, w, h}
}

// buildPopup makes the popup of the open control.
func (p *Page) buildPopup(id NodeID) (popup, bool) {
	c := p.control(id)
	if c == nil || c.pop == nil || !p.tree.valid(id) {
		return popup{}, false
	}
	r, ok := p.BoundingClientRect(id)
	st := p.tree.nodes[id].style
	if !ok || st == nil {
		return popup{}, false
	}
	m := p.popMetricsOf(st)
	var pu popup
	var w, h float64
	switch {
	case c.dt != nil:
		w, h, pu.cells = p.dtPopupCells(id, c, m)
	case c.kind == ckColor:
		w, h, pu.cells = p.colorPopupCells(id, c, m)
	case c.kind == ckText:
		w, h, pu.cells = p.listPopupCells(id, c, m, r.W)
	default:
		return popup{}, false
	}
	if len(pu.cells) == 0 {
		return popup{}, false
	}
	pu.box = p.placePopup(r, w, h)
	return pu, true
}

func (m popMetrics) cell(x, y, w, h float64) Rect { return Rect{m.pad + x, m.pad + y, w, h} }

// dtPopupCells lays out the calendar, the month grid or the time list.
func (p *Page) dtPopupCells(id NodeID, c *ctl, m popMetrics) (w, h float64, cells []popCell) {
	s := c.dt
	ps := c.pop
	switch s.kind {
	case dtMonth:
		return p.monthGridCells(id, c, m)
	case dtTime:
		w, h, cells = p.timeCells(id, c, m, 0, 0)
		return w + 2*m.pad, h + 2*m.pad, cells
	}
	// a calendar of seven columns
	cw := m.col
	vy := int(1970 + floorDiv(ps.view, 12))
	vm := int(ps.view-floorDiv(ps.view, 12)*12) + 1
	cells = append(cells,
		popCell{r: m.cell(0, 0, cw, m.row), text: "\u2039", op: opPrev, dis: !dtMonthInRange(vy, vm-1)},
		popCell{r: m.cell(cw, 0, 5*cw, m.row), text: monthNames[vm-1] + " " + strconv.Itoa(vy)},
		popCell{r: m.cell(6*cw, 0, cw, m.row), text: "\u203a", op: opNext, dis: !dtMonthInRange(vy, vm+1)},
	)
	for i, n := range [...]string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa"} {
		cells = append(cells, popCell{r: m.cell(float64(i)*cw, m.row, cw, m.row), text: n, dim: true})
	}
	first := daysFromCivil(vy, vm, 1)
	start := first - int64(weekdayOf(first))
	selDay, hasSel := dtSelectedDays(s)
	for i := 0; i < 42; i++ {
		d := start + int64(i)
		_, dm, dd := civilFromDays(d)
		cell := popCell{
			r: m.cell(float64(i%7)*cw, m.row*float64(2+i/7), cw, m.row), text: strconv.Itoa(dd),
			op: opDay, arg: d, dim: dm != vm, dis: !p.dtDayAllowed(id, s.kind, d), cur: d == ps.cur,
		}
		if hasSel {
			if s.kind == dtWeek {
				cell.sel = d >= selDay && d < selDay+7
			} else {
				cell.sel = d == selDay
			}
		}
		cells = append(cells, cell)
	}
	fy := m.row * 8
	cells = append(cells,
		popCell{r: m.cell(0, fy, 3*cw, m.row), text: "Clear", op: opClear, left: true},
		popCell{r: m.cell(4*cw, fy, 3*cw, m.row), text: "Today", op: opToday},
	)
	w, h = 7*cw+2*m.pad, 9*m.row+2*m.pad
	if s.kind == dtLocal {
		tw, _, tc := p.timeCells(id, c, m, 7*cw+m.pad, m.row*2)
		cells = append(cells, tc...)
		w += tw + m.pad
	}
	return w, h, cells
}

// dtMonthInRange reports whether month m of year y (m may be 0 or 13, for the
// neighbours) is a month a calendar can show.
func dtMonthInRange(y, m int) bool {
	if m < 1 {
		y, m = y-1, 12
	}
	if m > 12 {
		y, m = y+1, 1
	}
	return y >= 1 && y <= dtMaxYear
}

// dtDayAllowed reports whether a day lies inside the min and max of a
// control.
func (p *Page) dtDayAllowed(id NodeID, k dtKind, day int64) bool {
	if day < 0 && daysFromCivil(1, 1, 1) > day {
		return false
	}
	if y, _, _ := civilFromDays(day); y < 1 || y > dtMaxYear {
		return false
	}
	mn, mx, hasMin, hasMax := dtBounds(p.tree, id, k)
	lo, hi := day*msPerDay, day*msPerDay+msPerDay-1
	if k == dtWeek {
		// a week stands for its Monday
		lo = (day - int64((weekdayOf(day)+6)%7)) * msPerDay
		hi = lo
	}
	if hasMin && hi < mn || hasMax && lo > mx {
		return false
	}
	return true
}

// monthGridCells lays out the twelve months of a year.
func (p *Page) monthGridCells(id NodeID, c *ctl, m popMetrics) (w, h float64, cells []popCell) {
	s, ps := c.dt, c.pop
	cw := m.col + 8
	y := int(ps.view)
	cells = append(cells,
		popCell{r: m.cell(0, 0, cw, m.row), text: "\u2039", op: opPrev, dis: y <= 1},
		popCell{r: m.cell(cw, 0, 2*cw, m.row), text: strconv.Itoa(y)},
		popCell{r: m.cell(3*cw, 0, cw, m.row), text: "\u203a", op: opNext, dis: y >= dtMaxYear},
	)
	mn, mx, hasMin, hasMax := dtBounds(p.tree, id, dtMonth)
	for i := 0; i < 12; i++ {
		idx := int64(y-1970)*12 + int64(i)
		cells = append(cells, popCell{
			r: m.cell(float64(i%4)*cw, m.row*float64(1+i/4), cw, m.row), text: monthNames[i][:3], op: opMonth, arg: idx,
			sel: s.v[fYear] == y && s.v[fMonth] == i+1, cur: idx == ps.cur, dis: hasMin && idx < mn || hasMax && idx > mx,
		})
	}
	cells = append(cells,
		popCell{r: m.cell(0, m.row*4, 2*cw, m.row), text: "Clear", op: opClear, left: true},
		popCell{r: m.cell(2*cw, m.row*4, 2*cw, m.row), text: "This month", op: opToday},
	)
	return 4*cw + 2*m.pad, 5*m.row + 2*m.pad, cells
}

// timeColumns returns the values of the three columns of a time list: hours,
// minutes (every step) and AM/PM.
func (p *Page) timeColumns(id NodeID) (hours, mins []int, stepMin int) {
	// the order of a 12-hour clock: 12, 1, 2 ... 11
	for h := 0; h < 12; h++ {
		hours = append(hours, (h+11)%12+1)
	}
	stepMin = 1
	if step, any := dtStep(p.tree, id, dtTime); !any && step >= 60000 && step%60000 == 0 {
		stepMin = int(min(step/60000, 60))
	}
	for v := 0; v < 60; v += stepMin {
		mins = append(mins, v)
	}
	return hours, mins, stepMin
}

// timeCells lays out the columns of a time list at an offset. Each column
// shows seven rows around its chosen value.
func (p *Page) timeCells(id NodeID, c *ctl, m popMetrics, ox, oy float64) (w, h float64, cells []popCell) {
	s, ps := c.dt, c.pop
	hours, mins, _ := p.timeColumns(id)
	cols := [][]int{hours, mins, {0, 1}}
	chosen := [3]int{s.v[fHour], s.v[fMinute], s.v[fAMPM]}
	ops := [3]popOp{opHour, opMinute, opAMPM}
	cw := m.col
	const rows = 7
	for ci, vals := range cols {
		si := 0
		for i, v := range vals {
			if v == chosen[ci] {
				si = i
			}
		}
		first := min(max(si-rows/2, 0), max(len(vals)-rows, 0))
		if ps.scrolled[ci] {
			first = min(max(ps.first[ci], 0), max(len(vals)-rows, 0))
		}
		for r := 0; r < rows && first+r < len(vals); r++ {
			v := vals[first+r]
			text := pad(v, 2)
			if ci == 2 {
				text = [...]string{"AM", "PM"}[v]
			}
			cells = append(cells, popCell{
				r: Rect{ox + m.pad + float64(ci)*cw, oy + m.pad + float64(r)*m.row, cw, m.row}, text: text,
				op: ops[ci], arg: int64(v), sel: chosen[ci] == v, cur: ps.col == ci && chosen[ci] == v,
			})
		}
	}
	return 3 * cw, rows * m.row, cells
}

// ---- colour and list popups ---------------------------------------------------

// paletteColors are the swatches of the colour popup: a row of greys, then
// eight hues in four lightnesses.
var paletteColors = func() []string {
	out := []string{"#000000", "#404040", "#606060", "#808080", "#a0a0a0", "#c0c0c0", "#e0e0e0", "#ffffff"}
	hues := [...]int{0, 30, 60, 120, 180, 220, 280, 320}
	for _, l := range [...]int{250, 450, 650, 850} {
		for _, hue := range hues {
			out = append(out, hslHex(hue, 800, l))
		}
	}
	return out
}()

// hslHex converts a colour of hue (degrees), saturation and lightness (per
// mille) to #rrggbb with integer arithmetic.
func hslHex(h, s, l int) string {
	c := (1000 - abs(2*l-1000)) * s / 1000 // chroma, per mille
	hp := h * 1000 / 60                    // hue in sixths, per mille
	x := c * (1000 - abs(hp%2000-1000)) / 1000
	var r, g, b int
	switch hp / 1000 {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	mm := l - c/2
	conv := func(v int) string { return pad2hex((v + mm) * 255 / 1000) }
	return "#" + conv(r) + conv(g) + conv(b)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func pad2hex(v int) string {
	const hexd = "0123456789abcdef"
	v = min(max(v, 0), 255)
	return string([]byte{hexd[v>>4], hexd[v&15]})
}

// paletteFor lists the swatches of a colour control: the colours of its
// datalist first, then the palette.
func (p *Page) paletteFor(id NodeID) []string {
	var out []string
	for _, o := range p.datalistOptionsOf(id) {
		if v := sanitizeColor(o.value); v != "" && validSimpleColor(o.value) {
			out = append(out, v)
		}
	}
	return append(out, paletteColors...)
}

func (p *Page) colorPopupCells(id NodeID, c *ctl, m popMetrics) (w, h float64, cells []popCell) {
	ps := c.pop
	pal := p.paletteFor(id)
	const cols = 8
	sz, gap := 22.0, 4.0
	for i, hx := range pal {
		col, _ := cssColor(hx, Color{})
		cells = append(cells, popCell{
			r:  Rect{m.pad + float64(i%cols)*(sz+gap), m.pad + float64(i/cols)*(sz+gap), sz, sz},
			op: opSwatch, arg: int64(i), sw: col, hasSw: true, sel: hx == c.value, cur: int64(i) == ps.cur, text2: hx,
		})
	}
	rows := (len(pal) + cols - 1) / cols
	w = 2*m.pad + cols*(sz+gap) - gap
	text := ps.hex
	if text == "" {
		text = c.value
	}
	cells = append(cells, popCell{r: Rect{m.pad, m.pad + float64(rows)*(sz+gap), w - 2*m.pad, m.row}, text: text, left: true})
	return w, 2*m.pad + float64(rows)*(sz+gap) + m.row, cells
}

func (p *Page) listPopupCells(id NodeID, c *ctl, m popMetrics, width float64) (w, h float64, cells []popCell) {
	opts := p.datalistMatches(id, c)
	w = math.Max(width, 120)
	for i, o := range opts {
		cells = append(cells, popCell{
			r: Rect{1, 1 + float64(i)*(m.line+4), w - 2, m.line + 4}, text: o.value, text2: o.labelIfDifferent(), left: true,
			op: opItem, arg: int64(i), cur: int64(i) == c.pop.cur, sel: false,
		})
	}
	return w, 2 + float64(len(opts))*(m.line+4), cells
}

// ---- painting ------------------------------------------------------------------

// paintPicker paints the open popup of a date, colour or list control.
func (q *painter) paintPicker(id NodeID, c *ctl) {
	p := q.p
	pu, ok := p.buildPopup(id)
	st := p.tree.nodes[id].style
	if !ok || st == nil {
		return
	}
	l := q.l
	l.SetNode(id)
	rad := uniformRadii(2)
	l.FillRoundedRect(q.uid(id, partPopup, 0), pu.box, rad, SolidPaint(rgb8(255, 255, 255)))
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: rgb8(118, 118, 118)}
	}
	l.DrawBorder(q.uid(id, partPopup, 1), pu.box, rad, sides)
	for i, cell := range pu.cells {
		r := Rect{pu.box.X + cell.r.X, pu.box.Y + cell.r.Y, cell.r.W, cell.r.H}
		col := st.Color
		base := 2 + i*4
		hot := c.pop != nil && c.pop.hot == i && cell.op != opNone && !cell.dis
		switch {
		case cell.hasSw:
			l.FillRoundedRect(q.uid(id, partPopup, base), r, uniformRadii(2), SolidPaint(cell.sw))
			if cell.sel || cell.cur {
				l.DrawBorder(q.uid(id, partPopup, base+1), r, uniformRadii(2), [4]BorderSide{
					{Style: BorderSolid, Width: 2, Color: rgb8(25, 103, 210)}, {Style: BorderSolid, Width: 2, Color: rgb8(25, 103, 210)},
					{Style: BorderSolid, Width: 2, Color: rgb8(25, 103, 210)}, {Style: BorderSolid, Width: 2, Color: rgb8(25, 103, 210)},
				})
			}
			continue
		case cell.sel:
			l.FillRoundedRect(q.uid(id, partPopup, base), r, uniformRadii(3), SolidPaint(rgb8(25, 103, 210)))
			col = rgb8(255, 255, 255)
		case hot:
			l.FillRoundedRect(q.uid(id, partPopup, base), r, uniformRadii(3), SolidPaint(rgb8(232, 240, 254)))
		}
		if cell.cur && !cell.sel {
			l.DrawBorder(q.uid(id, partPopup, base+1), r, uniformRadii(3), [4]BorderSide{
				{Style: BorderSolid, Width: 1, Color: rgb8(25, 103, 210)}, {Style: BorderSolid, Width: 1, Color: rgb8(25, 103, 210)},
				{Style: BorderSolid, Width: 1, Color: rgb8(25, 103, 210)}, {Style: BorderSolid, Width: 1, Color: rgb8(25, 103, 210)},
			})
		}
		switch {
		case cell.dis:
			col = rgb8(190, 190, 190)
		case cell.dim && !cell.sel:
			col = rgb8(117, 117, 117)
		}
		q.popupText(id, base+2, cell.text, r, col, st, cell.left)
		if cell.text2 != "" {
			q.popupTextEnd(id, base+3, cell.text2, r, rgb8(117, 117, 117), st)
		}
	}
}

// popupText draws text in a cell, centred or at its start, and returns
// nothing when the text has no glyphs.
func (q *painter) popupText(owner NodeID, sub int, text string, r Rect, col Color, st *Style, left bool) {
	run := q.shapeEllipsis(text, st)
	if run == nil || len(run.Glyphs) == 0 {
		return
	}
	xs := make([]float64, len(run.Glyphs))
	cl := make([]int32, len(run.Glyphs))
	w := 0.0
	for k := range run.Glyphs {
		xs[k] = w
		w += run.Advances[k]
		cl[k] = int32(run.Clusters[k])
	}
	_, met, _ := q.p.lineBox(st)
	base := r.Y + (r.H-(met.ascent+met.descent))/2 + met.ascent
	pen := r.X + (r.W-w)/2
	if left {
		pen = r.X + 4
	}
	q.l.DrawGlyphRun(q.uid(owner, partPopup, sub), GlyphRunSpec{
		Face: q.p.runFace(run.Face, st), Size: run.Size, Origin: [2]float64{pen, base}, Color: col,
		Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: text,
		Bounds: Rect{pen, base - met.ascent, w, met.ascent + met.descent},
	})
}

// popupTextEnd draws text at the end of a cell.
func (q *painter) popupTextEnd(owner NodeID, sub int, text string, r Rect, col Color, st *Style) {
	run := q.shapeEllipsis(text, st)
	if run == nil {
		return
	}
	w := 0.0
	for _, a := range run.Advances {
		w += a
	}
	q.popupText(owner, sub, text, Rect{r.X + r.W - w - 8, r.Y, w + 8, r.H}, col, st, true)
}

// ---- pointer ------------------------------------------------------------------

// openPicker returns the control whose own-kind popup is open.
func (p *Page) openPicker() (NodeID, *ctl) {
	in := p.in()
	if in.open == NoNode {
		return NoNode, nil
	}
	c := p.control(in.open)
	if c == nil || c.pop == nil || c.kind == ckSelectMenu {
		return NoNode, nil
	}
	return in.open, c
}

// pickerCellAt returns the cell of the open popup at a point; inside tells
// whether the point is in the popup at all.
func (p *Page) pickerCellAt(x, y float64) (id NodeID, c *ctl, pu popup, cell int, inside bool) {
	id, c = p.openPicker()
	if c == nil {
		return
	}
	var ok bool
	if pu, ok = p.buildPopup(id); !ok {
		return NoNode, nil, popup{}, -1, false
	}
	cell = -1
	if x < pu.box.X || x >= pu.box.X+pu.box.W || y < pu.box.Y || y >= pu.box.Y+pu.box.H {
		return id, c, pu, -1, false
	}
	for i, ce := range pu.cells {
		r := ce.r
		if x >= pu.box.X+r.X && x < pu.box.X+r.X+r.W && y >= pu.box.Y+r.Y && y < pu.box.Y+r.Y+r.H {
			cell = i
		}
	}
	return id, c, pu, cell, true
}

// pickerHover tracks the pointer over an open popup and reports whether it is
// over it.
func (p *Page) pickerHover(x, y float64) bool {
	id, c, _, cell, inside := p.pickerCellAt(x, y)
	if c == nil || !inside {
		return false
	}
	if c.pop.hot != cell {
		c.pop.hot = cell
		p.tree.mark(id, dirtyAttrs)
	}
	return true
}

// pickerPress runs a press on an open popup and reports whether the popup
// took it; a press outside is left to the caller, which closes the popup.
func (p *Page) pickerPress(x, y float64) bool {
	id, c, pu, cell, inside := p.pickerCellAt(x, y)
	if c == nil || !inside {
		return false
	}
	if cell >= 0 && pu.cells[cell].op != opNone && !pu.cells[cell].dis {
		p.popupPress(id, c, pu.cells[cell])
	}
	return true
}

// popupPress does what pressing a cell does.
func (p *Page) popupPress(id NodeID, c *ctl, cell popCell) {
	in := p.in()
	ps := c.pop
	switch cell.op {
	case opPrev, opNext:
		d := int64(1)
		if cell.op == opPrev {
			d = -1
		}
		ps.view += d
		if c.dt != nil && c.dt.kind == dtMonth {
			ps.cur += d * 12
		}
		p.tree.mark(id, dirtyAttrs)
	case opDay:
		s := c.dt
		p.dtPickDay(s, cell.arg)
		p.fieldsChanged(id, c)
		if s.kind != dtLocal {
			p.closePopup()
		}
	case opMonth:
		s := c.dt
		y := 1970 + int(floorDiv(cell.arg, 12))
		s.v[fYear], s.v[fMonth] = y, int(cell.arg-floorDiv(cell.arg, 12)*12)+1
		p.fieldsChanged(id, c)
		p.closePopup()
	case opHour, opMinute, opAMPM:
		p.dtSetTimeField(id, c, cell.op, int(cell.arg))
	case opClear:
		c.dt.clear()
		p.fieldsChanged(id, c)
		p.closePopup()
	case opToday:
		s := c.dt
		td := daysFromCivil(in.today[0], in.today[1], in.today[2])
		if s.kind == dtMonth {
			s.v[fYear], s.v[fMonth] = in.today[0], in.today[1]
		} else {
			p.dtPickDay(s, td)
		}
		p.fieldsChanged(id, c)
		p.closePopup()
	case opSwatch:
		pal := p.paletteFor(id)
		if cell.arg >= 0 && int(cell.arg) < len(pal) {
			p.setColorUser(id, c, pal[cell.arg])
		}
		p.closePopup()
	case opItem:
		opts := p.datalistMatches(id, c)
		if cell.arg >= 0 && int(cell.arg) < len(opts) {
			p.pickSuggestion(id, c, opts[cell.arg].value)
		}
		p.closePopup()
	}
}

// dtPickDay puts a day into the date fields (the week fields of a week
// input). A date and time with no time yet takes 12:00 AM.
func (p *Page) dtPickDay(s *dtState, day int64) {
	switch s.kind {
	case dtWeek:
		y, w := weekOfDay(day)
		s.v[fYear], s.v[fWeek] = y, w
	default:
		s.setDate(day)
		if s.kind == dtLocal && s.v[fHour] < 0 {
			s.setTime(0)
		}
	}
	s.buf = ""
}

// dtSetTimeField sets one field of the time of a time or date and time
// control; an empty time starts at 12:00 AM.
func (p *Page) dtSetTimeField(id NodeID, c *ctl, op popOp, v int) {
	s := c.dt
	if s.v[fHour] < 0 || s.v[fMinute] < 0 || s.v[fAMPM] < 0 {
		h, mi, ap := s.v[fHour], s.v[fMinute], s.v[fAMPM]
		s.setTime(0)
		if h >= 0 {
			s.v[fHour] = h
		}
		if mi >= 0 {
			s.v[fMinute] = mi
		}
		if ap >= 0 {
			s.v[fAMPM] = ap
		}
	}
	switch op {
	case opHour:
		s.v[fHour] = v
		c.pop.col = 0
	case opMinute:
		s.v[fMinute] = v
		c.pop.col = 1
	case opAMPM:
		s.v[fAMPM] = v
		c.pop.col = 2
	}
	p.fieldsChanged(id, c)
}

// ---- keyboard -----------------------------------------------------------------

// pickerKey handles a key while the popup of a date or time control is open
// and reports whether it used the key.
func (p *Page) pickerKey(id NodeID, c *ctl, k KeyInput) bool {
	ps := c.pop
	if ps == nil {
		return false
	}
	switch k.Key {
	case "Escape":
		if c.dt != nil && c.value != ps.orig {
			// The first Escape puts back the value the picker opened on.
			c.dt.load(ps.orig)
			c.value, c.dirty = c.dt.value(), true
			if c.dt.kind == dtMonth {
				if y, m := c.dt.v[fYear], c.dt.v[fMonth]; y >= 1 && m >= 1 {
					ps.cur = int64(y-1970)*12 + int64(m-1)
				}
			} else if days, ok := dtSelectedDays(c.dt); ok {
				ps.cur = days
				y, m, _ := civilFromDays(days)
				ps.view = int64(y-1970)*12 + int64(m-1)
			}
			p.touchControl(id, c)
			p.dispatchTrusted(id, "input", true, false, nil)
		} else {
			p.closePopup()
		}
		p.tree.mark(id, dirtyAttrs)
		return true
	case "Tab":
		p.closePopup()
		return false
	}
	s := c.dt
	if s == nil {
		return false
	}
	move := func(days int64) {
		ps.cur += days
		y, m, _ := civilFromDays(ps.cur)
		ps.view = int64(y-1970)*12 + int64(m-1)
	}
	moveMonths := func(n int64) {
		y, m, d := civilFromDays(ps.cur)
		mi := int64(y-1970)*12 + int64(m-1) + n
		ny, nm := int(1970+floorDiv(mi, 12)), int(mi-floorDiv(mi, 12)*12)+1
		d = min(d, daysInMonth(ny, nm))
		if ny >= 1 && ny <= dtMaxYear {
			ps.cur = daysFromCivil(ny, nm, d)
			ps.view = mi
		}
	}
	shift := k.Modifiers&ModShift != 0
	switch s.kind {
	case dtDate, dtWeek, dtLocal:
		if s.kind == dtLocal {
			// Control and the horizontal arrows move between the calendar and
			// the time list.
			if k.Modifiers&ModControl != 0 && (k.Key == "ArrowRight" || k.Key == "ArrowLeft") {
				if k.Key == "ArrowRight" {
					ps.col = max(ps.col, 0)
				} else if ps.col <= 0 {
					ps.col = -1
				} else {
					ps.col--
				}
				p.tree.mark(id, dirtyAttrs)
				return true
			}
			if ps.col >= 0 {
				return p.timePickerKey(id, c, k)
			}
		}
		switch k.Key {
		case "ArrowLeft":
			move(-1)
		case "ArrowRight":
			move(1)
		case "ArrowUp":
			move(-7)
		case "ArrowDown":
			move(7)
		case "PageUp":
			moveMonths(map[bool]int64{false: -1, true: -12}[shift])
		case "PageDown":
			moveMonths(map[bool]int64{false: 1, true: 12}[shift])
		case "Home":
			move(-int64(weekdayOf(ps.cur)))
		case "End":
			move(6 - int64(weekdayOf(ps.cur)))
		case "Enter", " ":
			p.pickerCommit(id, c)
			return true
		default:
			return false
		}
		p.pickerLive(id, c)
	case dtMonth:
		switch k.Key {
		case "ArrowLeft":
			ps.cur--
		case "ArrowRight":
			ps.cur++
		case "ArrowUp":
			ps.cur -= 4
		case "ArrowDown":
			ps.cur += 4
		case "PageUp":
			ps.cur -= 12
		case "PageDown":
			ps.cur += 12
		case "Enter", " ":
			p.pickerCommit(id, c)
			return true
		default:
			return false
		}
		// The months run from January of year 1 to December of the last year.
		ps.cur = min(max(ps.cur, int64(1-1970)*12), int64(dtMaxYear-1970)*12+11)
		ps.view = 1970 + floorDiv(ps.cur, 12)
		p.pickerLive(id, c)
	case dtTime:
		return p.timePickerKey(id, c, k)
	}
	p.tree.mark(id, dirtyAttrs)
	return true
}

// pickerLive puts the day or month the keyboard is on into the control, as
// the native pickers do while an arrow key moves: input fires, change waits
// for the choice.
func (p *Page) pickerLive(id NodeID, c *ctl) {
	s, ps := c.dt, c.pop
	if s.kind == dtMonth {
		s.v[fYear], s.v[fMonth] = 1970+int(floorDiv(ps.cur, 12)), int(ps.cur-floorDiv(ps.cur, 12)*12)+1
	} else if s.kind != dtTime && (s.kind != dtLocal || ps.col < 0) && p.dtDayAllowed(id, s.kind, ps.cur) {
		p.dtPickDay(s, ps.cur)
	}
	if nv := s.value(); nv != c.value {
		c.value, c.dirty = nv, true
		p.touchControl(id, c)
		p.dispatchTrusted(id, "input", true, false, nil)
	}
	p.tree.mark(id, dirtyAttrs)
}

// pickerCommit closes the picker on its choice; change fires when the key
// is released if the value differs from the one the picker opened on.
func (p *Page) pickerCommit(id NodeID, c *ctl) {
	in := p.in()
	p.pickerLive(id, c)
	if c.dt.kind == dtLocal {
		return // the time is still to be chosen
	}
	if c.value != c.pop.orig {
		in.chgID, in.chgPending = id, true
	}
	p.closePopup()
	p.tree.mark(id, dirtyAttrs)
}

// timePickerKey handles keys in the columns of a time list: up and down change
// the column's value, left and right change the column.
func (p *Page) timePickerKey(id NodeID, c *ctl, k KeyInput) bool {
	ps, s := c.pop, c.dt
	switch k.Key {
	case "ArrowLeft":
		ps.col = max(ps.col-1, 0)
	case "ArrowRight":
		ps.col = min(ps.col+1, 2)
	case "ArrowUp", "ArrowDown":
		d := 1
		if k.Key == "ArrowUp" {
			d = -1
		}
		hours, mins, stepMin := p.timeColumns(id)
		switch ps.col {
		case 0:
			cur := indexOfInt(hours, s.v[fHour])
			if cur < 0 {
				cur = 0
				d = 0
			}
			p.dtSetTimeField(id, c, opHour, hours[min(max(cur+d, 0), len(hours)-1)])
		case 1:
			cur := indexOfInt(mins, s.v[fMinute])
			if cur < 0 {
				cur, d = 0, 0
			}
			p.dtSetTimeField(id, c, opMinute, mins[min(max(cur+d, 0), len(mins)-1)])
			_ = stepMin
		default:
			v := s.v[fAMPM]
			if v < 0 {
				v = 0
			} else {
				v = 1 - v
			}
			p.dtSetTimeField(id, c, opAMPM, v)
		}
		ps.col = min(max(ps.col, 0), 2)
	case "Enter", " ":
		p.closePopup()
	default:
		return false
	}
	// A key brings the chosen values back into view.
	ps.scrolled = [3]bool{}
	p.tree.mark(id, dirtyAttrs)
	return true
}

func indexOfInt(a []int, v int) int {
	for i, x := range a {
		if x == v {
			return i
		}
	}
	return -1
}

// colorPopupKey handles keys while a colour popup is open.
func (p *Page) colorPopupKey(id NodeID, c *ctl, k KeyInput) bool {
	ps := c.pop
	pal := p.paletteFor(id)
	n := int64(len(pal))
	switch k.Key {
	case "Escape":
		p.closePopup()
	case "Tab":
		p.closePopup()
		return false
	case "ArrowLeft":
		ps.cur = max(ps.cur-1, 0)
	case "ArrowRight":
		ps.cur = min(ps.cur+1, n-1)
	case "ArrowUp":
		ps.cur = max(ps.cur-8, 0)
	case "ArrowDown":
		ps.cur = min(ps.cur+8, n-1)
	case "Backspace":
		if ps.hex != "" {
			ps.hex = ps.hex[:len(ps.hex)-lastRuneSize(ps.hex)]
		}
	case "Enter", " ":
		if ps.hex != "" {
			if v := hexEntry(ps.hex); v != "" {
				p.setColorUser(id, c, v)
				p.closePopup()
			}
			return true
		}
		if ps.cur >= 0 && ps.cur < n {
			p.setColorUser(id, c, pal[ps.cur])
		}
		p.closePopup()
	default:
		if len(k.Key) == 1 && k.Modifiers&(ModControl|ModAlt|ModMeta) == 0 {
			ch := k.Key[0]
			if ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F' || ch == '#' {
				if len(ps.hex) < 7 {
					ps.hex += string(ch)
				}
				break
			}
		}
		return false
	}
	p.tree.mark(id, dirtyAttrs)
	return true
}

// ---- scrolling a time list ---------------------------------------------------

// timeListRows is how many rows of a time list column show at once.
const timeListRows = 7

// timeListAt finds the column of the open time popup under a point.
func (p *Page) timeListAt(x, y float64) (id NodeID, c *ctl, col int, ok bool) {
	id, c = p.openPicker()
	if c == nil || c.dt == nil || (c.dt.kind != dtTime && c.dt.kind != dtLocal) {
		return NoNode, nil, 0, false
	}
	pu, built := p.buildPopup(id)
	if !built || x < pu.box.X || x >= pu.box.X+pu.box.W || y < pu.box.Y || y >= pu.box.Y+pu.box.H {
		return NoNode, nil, 0, false
	}
	for _, ce := range pu.cells {
		if ce.op != opHour && ce.op != opMinute && ce.op != opAMPM {
			continue
		}
		if x >= pu.box.X+ce.r.X && x < pu.box.X+ce.r.X+ce.r.W {
			return id, c, int(ce.op - opHour), true
		}
	}
	return NoNode, nil, 0, false
}

// scrollTimeList moves a column of the open time popup by rows (positive is
// down), reaching every row; it reports whether the list moved.
func (p *Page) scrollTimeList(id NodeID, c *ctl, col, rows int) bool {
	ps := c.pop
	hours, mins, _ := p.timeColumns(id)
	n := [3]int{len(hours), len(mins), 2}[col]
	maxFirst := max(n-timeListRows, 0)
	cur := ps.first[col]
	if !ps.scrolled[col] {
		// Start from where the column is centred now.
		chosen := [3]int{c.dt.v[fHour], c.dt.v[fMinute], c.dt.v[fAMPM]}[col]
		si := 0
		for i, v := range [3][]int{hours, mins, {0, 1}}[col] {
			if v == chosen {
				si = i
			}
		}
		cur = min(max(si-timeListRows/2, 0), maxFirst)
	}
	next := min(max(cur+rows, 0), maxFirst)
	if next == cur {
		return false
	}
	ps.first[col], ps.scrolled[col], ps.hot = next, true, -1
	p.tree.mark(id, dirtyAttrs)
	return true
}

// pickerWheel scrolls the time list under a wheel turn and reports whether
// the popup took the turn (a turn over its list is never the page's).
func (p *Page) pickerWheel(x, y, dy float64, mode WheelMode) bool {
	id, c, col, ok := p.timeListAt(x, y)
	if !ok {
		return false
	}
	if dy == 0 {
		return true
	}
	ps := c.pop
	m := p.popMetricsOf(p.tree.nodes[id].style)
	switch mode {
	case WheelLine:
		ps.wheelAcc += dy
	case WheelPage:
		ps.wheelAcc += dy * timeListRows
	default:
		ps.wheelAcc += dy / m.row
	}
	rows := int(ps.wheelAcc)
	ps.wheelAcc -= float64(rows)
	if rows != 0 {
		p.scrollTimeList(id, c, col, rows)
	}
	return true
}

// pickerTouch follows a finger over the open time popup. A down starts a
// drag on the column under it, a move scrolls that column by whole rows as the
// finger travels, and an up after a drag selects nothing. It reports whether
// the popup holds the touch.
func (p *Page) pickerTouch(action PointerAction, x, y float64) bool {
	id, c := p.openPicker()
	if c == nil || c.dt == nil {
		return false
	}
	ps := c.pop
	switch action {
	case PointerDown:
		ps.dragCol, ps.dragMoved = -1, false
		if _, _, col, ok := p.timeListAt(x, y); ok {
			ps.dragCol, ps.dragY = col, y
			return true
		}
	case PointerMove:
		if ps.dragCol < 0 {
			return false
		}
		m := p.popMetricsOf(p.tree.nodes[id].style)
		// Content follows the finger: dragging up shows later rows.
		if rows := int((ps.dragY - y) / m.row); rows != 0 {
			ps.dragY -= float64(rows) * m.row
			ps.dragMoved = true
			p.scrollTimeList(id, c, ps.dragCol, rows)
		}
		return true
	case PointerUp:
		if ps.dragCol < 0 {
			return false
		}
		moved := ps.dragMoved
		ps.dragCol, ps.dragMoved = -1, false
		if !moved {
			// A tap picks the row it went down on.
			p.pickerPress(x, y)
		}
		return true
	}
	return false
}
