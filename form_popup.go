package onerender

import (
	"math"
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
	opSecond
	opTitle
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
	look  popLook
	today bool // the day or month the host calls today
}

// popup is a popup's box and its cells.
type popup struct {
	box        Rect
	cells      []popCell
	borderless bool
}

// popState is what an open popup remembers.
type popState struct {
	view int64 // the month a calendar shows (months since 1970-01), or the year of a month grid
	cur  int64 // where the keyboard is: a day, a month index, a swatch, a row
	col  int   // the column of a time list the keyboard is in
	hot  int   // the cell under the pointer, -1 for none
	hex  string
	orig string // the value the picker opened on
	// first is the row each column of a time list shows first.
	first [4]int
	// months says a calendar shows the list of months in place of the days.
	months bool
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
		if s.kind == dtTime || s.kind == dtLocal {
			p.openTimeList(id, c)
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
// under the control and extends past the viewport, as a browser's does. It
// starts on a whole pixel.
func (p *Page) placePopup(r Rect, w, h float64) Rect {
	vw, vh := p.Viewport()
	y := r.Y + r.H
	if y+h > vh && r.Y >= h {
		y = r.Y - h
	}
	x := math.Min(r.X, math.Max(0, vw-w))
	return Rect{math.Round(x), math.Round(y), w, h}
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
		pu = p.dtPopup(id, c)
		w, h = pu.box.W, pu.box.H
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
	if c.dt != nil {
		q.paintDatePopup(id, c, pu, st)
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
	case opTitle:
		ps.months, ps.hot = !ps.months, -1
		p.tree.mark(id, dirtyAttrs)
	case opPrev, opNext:
		d := int64(1)
		if cell.op == opPrev {
			d = -1
		}
		if ps.months {
			d *= 12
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
		if ps.months {
			// The calendar goes to the month chosen, the keyboard to the same
			// day of it.
			_, _, d := civilFromDays(ps.cur)
			y, m := calendarView(cell.arg)
			ps.cur = daysFromCivil(y, m, min(d, daysInMonth(y, m)))
			ps.view, ps.months, ps.hot = cell.arg, false, -1
			p.tree.mark(id, dirtyAttrs)
			break
		}
		y := 1970 + int(floorDiv(cell.arg, 12))
		s.v[fYear], s.v[fMonth] = y, int(cell.arg-floorDiv(cell.arg, 12)*12)+1
		p.fieldsChanged(id, c)
		p.closePopup()
	case opHour, opMinute, opSecond, opAMPM:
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
	for i, col := range p.timeColumns(id, c) {
		if col.op == op {
			s.v[col.field], c.pop.col = v, i
		}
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
	if ps.months && k.Key != "Tab" {
		// Keys work the days: any one leaves the month list, and Escape does
		// no more than that.
		ps.months, ps.hot = false, -1
		p.tree.mark(id, dirtyAttrs)
		if k.Key == "Escape" {
			return true
		}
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
		ps.col = min(ps.col+1, len(p.timeColumns(id, c))-1)
	case "ArrowUp", "ArrowDown":
		d := 1
		if k.Key == "ArrowUp" {
			d = -1
		}
		cols := p.timeColumns(id, c)
		ps.col = min(max(ps.col, 0), len(cols)-1)
		col := cols[ps.col]
		n := len(col.values)
		// The lists go round; an empty field takes the first value.
		i := indexOfInt(col.values, s.v[col.field])
		if i < 0 {
			i = 0
		} else {
			i = (i + d + n) % n
		}
		showTimeRow(ps, ps.col, i, n, d)
		p.dtSetTimeField(id, c, col.op, col.values[i])
	case "Enter", " ":
		p.closePopup()
	default:
		return false
	}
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
	for i, tc := range p.timeColumns(id, c) {
		for _, ce := range pu.cells {
			if ce.op == tc.op && x >= pu.box.X+ce.r.X && x < pu.box.X+ce.r.X+ce.r.W {
				return id, c, i, true
			}
		}
	}
	return NoNode, nil, 0, false
}

// scrollTimeList turns a column of the open time popup by rows (positive is
// down). A column long enough to scroll goes round.
func (p *Page) scrollTimeList(id NodeID, c *ctl, col, rows int) {
	ps := c.pop
	n := len(p.timeColumns(id, c)[col].values)
	if n <= timeListRows {
		return
	}
	ps.first[col], ps.hot = ((ps.first[col]+rows)%n+n)%n, -1
	p.tree.mark(id, dirtyAttrs)
}

// wheelYears scrolls the years of an open month grid: a year for each notch,
// which is 100 px or three lines.
func (p *Page) wheelYears(x, y, dy float64, mode WheelMode) bool {
	id, c, pu, _, inside := p.pickerCellAt(x, y)
	if c == nil || !inside || c.dt == nil || c.dt.kind != dtMonth {
		return false
	}
	ps := c.pop
	switch mode {
	case WheelLine:
		ps.wheelAcc += dy / 3
	case WheelPage:
		ps.wheelAcc += dy
	default:
		ps.wheelAcc += dy / 100
	}
	for ; ps.wheelAcc >= 1; ps.wheelAcc-- {
		for _, ce := range pu.cells {
			if ce.op == opNext && ps.view < dtMaxYear {
				p.popupPress(id, c, ce)
			}
		}
	}
	for ; ps.wheelAcc <= -1; ps.wheelAcc++ {
		for _, ce := range pu.cells {
			if ce.op == opPrev && ps.view > 1 {
				p.popupPress(id, c, ce)
			}
		}
	}
	return true
}

// pickerWheel scrolls the list under a wheel turn and reports whether the
// popup took the turn (a turn over its list is never the page's).
func (p *Page) pickerWheel(x, y, dy float64, mode WheelMode) bool {
	if p.wheelYears(x, y, dy, mode) {
		return true
	}
	id, c, col, ok := p.timeListAt(x, y)
	if !ok {
		return false
	}
	if dy == 0 {
		return true
	}
	ps := c.pop
	switch mode {
	case WheelLine:
		ps.wheelAcc += dy
	case WheelPage:
		ps.wheelAcc += dy * timeListRows
	default:
		ps.wheelAcc += dy / timeCellH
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
		// Content follows the finger: dragging up shows later rows.
		if rows := int((ps.dragY - y) / timeCellH); rows != 0 {
			ps.dragY -= float64(rows) * timeCellH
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
