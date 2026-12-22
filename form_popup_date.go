package onerender

import (
	"math"
	"strconv"
)

// The popups of the date and time controls, laid out and drawn as Chrome draws
// its own: the sizes, positions and colours here were measured on its pixels.
// They are fixed: neither the font of the control nor its size changes them.
// Chrome shows nothing of the hovered state or of the month list behind the
// calendar's title to a screenshot, so those two follow its general look.

// popLook is how a cell of a date or time popup is drawn. Cells of the colour
// and suggestion popups are lookPlain.
type popLook uint8

const (
	lookPlain   popLook = iota
	lookTitle           // the month button of a calendar, with its caret
	lookUp              // the arrow to the earlier month
	lookDown            // the arrow to the later month
	lookWeekday         // a weekday initial, or the heading of the week numbers
	lookDay             // a day or a week number
	lookTime            // a row of a time list
	lookMonth           // a month of a month grid
	lookLink            // Clear, Today and their like
	lookYear            // the heading of the year over a month grid
	lookThumb           // the scroll thumb beside the years
	lookTrack           // the scroll track either side of the thumb, not drawn
	lookRule            // the line beside the week numbers
	lookSplit           // the line between a calendar and its time list
)

// Sizes of the popups, in CSS px, relative to the popup's box.
const (
	calWidth    = 218 // a calendar with its border
	weekColumn  = 48  // what the week numbers add
	calHeight   = 281
	calCell     = 28
	localHeight = 282
	timeCellW   = 52
	timeCellH   = 36
	timePitch   = 56 // from one column of a time list to the next
	timeHeight  = 260
	monthWidth  = 232
	monthHeight = 182
	// timeListRows is how many rows of a time list column show at once.
	timeListRows = 7
)

// dtPopup lays out the calendar, the month grid or the time list of a date or
// time control. The box it returns has its size but no position yet.
func (p *Page) dtPopup(id NodeID, c *ctl) popup {
	var pu popup
	switch c.dt.kind {
	case dtMonth:
		pu.box.W, pu.box.H = monthWidth, monthHeight
		pu.cells = p.monthGridCells(id, c)
	case dtTime:
		n := len(p.timeColumns(id, c))
		pu.box.W, pu.box.H = float64(n*timePitch+4), timeHeight
		pu.cells = p.timeCells(id, c, 4, 4)
	case dtLocal:
		// The calendar and the time list share one unbordered box.
		n := len(p.timeColumns(id, c))
		pu.borderless = true
		pu.box.W, pu.box.H = float64(calWidth+n*timePitch+6), localHeight
		pu.cells = p.calendarCells(id, c)
		pu.cells = append(pu.cells, popCell{r: Rect{calWidth - 1, 1, 1, calHeight - 2}, look: lookSplit})
		pu.cells = append(pu.cells, p.timeCells(id, c, calWidth+4, 15)...)
	default:
		pu.box.W, pu.box.H = calWidth, calHeight
		if c.dt.kind == dtWeek {
			pu.box.W += weekColumn
		}
		pu.cells = p.calendarCells(id, c)
	}
	return pu
}

// pickerFont is the style popup text is set in.
func pickerFont(size float64, bold bool) *Style {
	s := NewStyle()
	s.FontFamily = []string{"system-ui"}
	s.FontSize = size
	if bold {
		s.FontWeight = 700
	}
	return s
}

// linkCell places a text button of a popup's footer. The text starts at x, or
// ends there when end is true.
func (p *Page) linkCell(x, y float64, end bool, text string, op popOp, dis bool) popCell {
	w := p.measureString(pickerFont(12, false), text)
	if end {
		x -= w
	}
	return popCell{r: Rect{x - 3, y, w + 6, 20}, text: text, op: op, look: lookLink, dis: dis}
}

// calendarView is the year and month a calendar shows.
func calendarView(view int64) (y, m int) {
	return int(1970 + floorDiv(view, 12)), int(view-floorDiv(view, 12)*12) + 1
}

// calendarCells lays out the calendar of a date, week or date and time
// control: six weeks of days from the Sunday on or before the first of the
// month, or the months of the year once the title has been pressed.
func (p *Page) calendarCells(id NodeID, c *ctl) []popCell {
	s, ps := c.dt, c.pop
	vy, vm := calendarView(ps.view)
	left, width := 11.0, float64(calWidth)
	if s.kind == dtWeek {
		left += weekColumn
		width += weekColumn
	}
	first := daysFromCivil(vy, vm, 1)
	mn, mx, hasMin, hasMax := dtBounds(p.tree, id, s.kind)
	// The arrows step by a month, or by a year over the month list.
	prevDis, nextDis := !dtMonthInRange(vy, vm-1), !dtMonthInRange(vy, vm+1)
	if ps.months {
		prevDis, nextDis = vy <= 1, vy >= dtMaxYear
	} else {
		prevDis = prevDis || hasMin && first*msPerDay-1 < mn
		nextDis = nextDis || hasMax && (first+int64(daysInMonth(vy, vm)))*msPerDay > mx
	}
	title := monthNames[vm-1] + " " + strconv.Itoa(vy)
	cells := []popCell{
		{r: Rect{10, 11, p.measureString(pickerFont(12, true), title) + 13, 24}, text: title, op: opTitle, look: lookTitle},
		{r: Rect{width - 71, 11, 28, 24}, op: opPrev, look: lookUp, dis: prevDis},
		{r: Rect{width - 39, 11, 28, 24}, op: opNext, look: lookDown, dis: nextDis},
	}
	today := daysFromCivil(s.today[0], s.today[1], s.today[2])
	footer := []popCell{p.linkCell(22, 252, false, "Clear", opClear, false)}
	text := "Today"
	if s.kind == dtWeek {
		text = "This week"
	}
	footer = append(footer, p.linkCell(width-22, 252, true, text, opToday, !p.dtDayAllowed(id, s.kind, today)))
	if ps.months {
		x := left + float64(width-left-11-calWidth+22)/2
		for i := range 12 {
			idx := int64(vy-1970)*12 + int64(i)
			cells = append(cells, popCell{
				r: Rect{x + float64(i%4*49), float64(46 + i/4*34), 49, 34}, text: monthNames[i][:3], op: opMonth, arg: idx,
				look: lookMonth, sel: idx == ps.view,
			})
		}
		return append(cells, footer...)
	}

	focus := s.kind != dtLocal || ps.col < 0
	for i, n := range [...]string{"S", "M", "T", "W", "T", "F", "S"} {
		cells = append(cells, popCell{r: Rect{left + float64(i*calCell), 46, calCell, calCell}, text: n, look: lookWeekday})
	}
	start := first - int64(weekdayOf(first))
	selDay, hasSel := dtSelectedDays(s)
	// With no value yet, the day the keyboard is on is shown as the choice.
	if !hasSel {
		selDay = ps.cur
		if s.kind == dtWeek {
			y, w := weekOfDay(selDay)
			selDay = week1Monday(y) + int64(w-1)*7
		}
	}
	chosen := func(d int64) bool {
		if s.kind == dtWeek {
			return d >= selDay && d < selDay+7
		}
		return d == selDay
	}
	for i := range 42 {
		d := start + int64(i)
		_, dm, dd := civilFromDays(d)
		cell := popCell{
			r: Rect{left + float64(i%7*calCell), float64(74 + i/7*calCell), calCell, calCell}, text: strconv.Itoa(dd),
			op: opDay, arg: d, look: lookDay, dim: dm != vm, dis: !p.dtDayAllowed(id, s.kind, d), today: d == today,
		}
		cell.sel = !cell.dis && chosen(d)
		cell.cur = focus && d == ps.cur
		if s.kind == dtWeek {
			cell.cur = cell.sel
		}
		cells = append(cells, cell)
	}
	if s.kind == dtWeek {
		// The week numbers come after the days, so that a Monday's own cell
		// is found first. Each picks its week.
		cells = append(cells,
			popCell{r: Rect{11, 46, weekColumn - 1, calCell}, text: "Week", look: lookWeekday},
			popCell{r: Rect{left - 1, 48, 1, 24}, look: lookRule},
			popCell{r: Rect{left - 1, 74, 1, 6 * calCell}, look: lookRule})
		for row := range 6 {
			monday := start + int64(row*7) + 1
			_, w := weekOfDay(monday)
			cell := popCell{
				r: Rect{11, float64(74 + row*calCell), weekColumn - 1, calCell}, text: strconv.Itoa(w),
				op: opDay, arg: monday, look: lookDay, dis: !p.dtDayAllowed(id, s.kind, monday),
			}
			cell.sel = !cell.dis && monday == selDay
			cell.cur = cell.sel
			cells = append(cells, cell)
		}
	}
	return append(cells, footer...)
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

// monthGridCells lays out the twelve months of a year under its heading. The
// scroll track beside them steps to the year before or after.
func (p *Page) monthGridCells(id NodeID, c *ctl) []popCell {
	s, ps := c.dt, c.pop
	y := int(ps.view)
	cells := []popCell{
		{r: Rect{12, 12, 195, 25}, text: strconv.Itoa(y), look: lookYear},
		{r: Rect{207, 12, 24, 51}, op: opPrev, look: lookTrack, dis: y <= 1},
		{r: Rect{208, 63, 4, 30}, look: lookThumb},
		{r: Rect{207, 93, 24, 51}, op: opNext, look: lookTrack, dis: y >= dtMaxYear},
	}
	mn, mx, hasMin, hasMax := dtBounds(p.tree, id, dtMonth)
	allowed := func(idx int64) bool { return !(hasMin && idx < mn || hasMax && idx > mx) }
	now := int64(s.today[0]-1970)*12 + int64(s.today[1]-1)
	named := s.v[fYear] >= 1 && s.v[fMonth] >= 1
	for i := range 12 {
		idx := int64(y-1970)*12 + int64(i)
		cell := popCell{
			r: Rect{12 + math.Round(float64(i%4*146)/3), float64(38 + i/4*34), 48, 34}, text: monthNames[i][:3], op: opMonth, arg: idx,
			look: lookMonth, cur: idx == ps.cur, dis: !allowed(idx), today: idx == now,
		}
		sel := idx == ps.cur
		if named {
			sel = s.v[fYear] == y && s.v[fMonth] == i+1
		}
		cell.sel = sel && !cell.dis
		cells = append(cells, cell)
	}
	return append(cells,
		p.linkCell(21, 154, false, "Clear", opClear, false),
		p.linkCell(monthWidth-21, 154, true, "This month", opToday, !allowed(now)))
}

// ---- the time list ------------------------------------------------------------

// timeColumn is one column of a time list.
type timeColumn struct {
	op     popOp
	field  dtFieldKind
	values []int
}

// timeColumns returns the columns of a control's time list: hours, minutes
// (every step), seconds where the face has them, and AM/PM.
func (p *Page) timeColumns(id NodeID, c *ctl) []timeColumn {
	// the order of a 12-hour clock: 12, 1, 2 ... 11
	hours := make([]int, 12)
	for h := range hours {
		hours[h] = (h+11)%12 + 1
	}
	step, any := dtStep(p.tree, id, dtTime)
	every := func(unit int64) []int {
		by := 1
		if !any && step >= unit && step%unit == 0 {
			by = int(min(step/unit, 60))
		}
		var out []int
		for v := 0; v < 60; v += by {
			out = append(out, v)
		}
		return out
	}
	cols := []timeColumn{{opHour, fHour, hours}, {opMinute, fMinute, every(60000)}}
	if c.dt.sec {
		// Where the step is whole minutes, the seconds of the value are the
		// only choice.
		secs := every(1000)
		if v := c.dt.v[fSecond]; !any && step%60000 == 0 && v >= 0 {
			secs = []int{v}
		}
		cols = append(cols, timeColumn{opSecond, fSecond, secs})
	}
	return append(cols, timeColumn{opAMPM, fAMPM, []int{0, 1}})
}

// openTimeList sets the row each column starts at: the chosen value heads a
// long column, which goes round; a short one keeps a fixed order, its zero
// last, except AM/PM, where the chosen one is first.
func (p *Page) openTimeList(id NodeID, c *ctl) {
	for i, col := range p.timeColumns(id, c) {
		first := max(indexOfInt(col.values, c.dt.v[col.field]), 0)
		if len(col.values) < timeListRows && col.field != fAMPM {
			first = 1 % len(col.values)
		}
		c.pop.first[i] = first
	}
}

// timeCells lays out the columns of a time list from an offset.
func (p *Page) timeCells(id NodeID, c *ctl, ox, oy float64) (cells []popCell) {
	s, ps := c.dt, c.pop
	for ci, col := range p.timeColumns(id, c) {
		n := len(col.values)
		for r := range min(timeListRows, n) {
			v := col.values[(ps.first[ci]+r)%n]
			text := pad(v, 2)
			if col.field == fAMPM {
				text = [...]string{"AM", "PM"}[v]
			}
			sel := s.v[col.field] == v
			cells = append(cells, popCell{
				r: Rect{ox + float64(ci*timePitch), oy + float64(r*timeCellH), timeCellW, timeCellH}, text: text,
				op: col.op, arg: int64(v), look: lookTime, sel: sel, cur: sel && ps.col == ci,
			})
		}
	}
	return cells
}

// showTimeRow scrolls a column the least that brings row i into view, after a
// key has moved down (d above zero) or up.
func showTimeRow(ps *popState, col, i, n, d int) {
	if n <= timeListRows || (i-ps.first[col]+n)%n < timeListRows {
		return
	}
	if d > 0 {
		i = (i - timeListRows + 1 + n) % n
	}
	ps.first[col] = i
}

// ---- painting ------------------------------------------------------------------

// pickerColors are the colours of a date or time popup.
type pickerColors struct {
	bg, edge, text, title, faint, off, offArrow, link    Color
	sel, selText, ring, today, hover, rule, split, thumb Color
	header                                               Color
	// dark changes how a chosen cell is ringed.
	dark bool
}

func (q *painter) pickerColorsOf(st *Style) pickerColors {
	p := q.p
	dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
	k := pickerColors{
		bg: rgb8(255, 255, 255), edge: rgb8(191, 191, 191), text: rgb8(16, 16, 16), title: rgb8(0, 0, 0),
		faint: rgb8(118, 118, 118), off: rgb8(186, 186, 186), offArrow: rgb8(183, 183, 183), link: rgb8(0, 120, 212),
		sel: rgb8(0, 117, 255), selText: rgb8(255, 255, 255), ring: rgb8(16, 16, 16), today: rgb8(118, 118, 118),
		hover: rgb8(232, 232, 232), rule: rgb8(191, 191, 191), split: rgb8(206, 206, 206), thumb: rgb8(216, 216, 216),
		header: rgb8(239, 239, 239),
	}
	if dark {
		k.dark = true
		white := rgb8(255, 255, 255)
		k.bg, k.edge, k.header = rgb8(59, 59, 59), rgb8(133, 133, 133), rgb8(59, 59, 59)
		k.text, k.title, k.faint, k.ring = white, white, white, white
		k.off, k.offArrow = rgb8(118, 118, 118), rgb8(46, 46, 46)
		k.link, k.sel, k.selText = rgb8(153, 200, 255), rgb8(153, 200, 255), rgb8(59, 59, 59)
		k.hover = rgb8(80, 80, 80)
	}
	if p.forcedOn(st) {
		c := func(name string) Color { return p.systemColor(name, dark) }
		k.bg, k.header, k.hover = c("field"), c("field"), c("field")
		k.edge, k.rule, k.split, k.thumb, k.today = c("buttonborder"), c("buttonborder"), c("buttonborder"), c("buttonborder"), c("buttonborder")
		k.dark = false
		k.text, k.title, k.faint, k.ring = c("fieldtext"), c("fieldtext"), c("fieldtext"), c("fieldtext")
		k.off, k.offArrow, k.link = c("graytext"), c("graytext"), c("linktext")
		k.sel, k.selText = c("highlight"), c("highlighttext")
	}
	return k
}

// paintDatePopup paints the open popup of a date or time control.
func (q *painter) paintDatePopup(id NodeID, c *ctl, pu popup, st *Style) {
	k := q.pickerColorsOf(st)
	l := q.l
	l.SetNode(id)
	rad := uniformRadii(2)
	l.FillRoundedRect(q.uid(id, partPopup, 0), pu.box, rad, SolidPaint(k.bg))
	if !pu.borderless {
		edge := k.edge
		if k.dark && c.dt.kind == dtMonth {
			edge = rgb8(191, 191, 191)
		}
		l.DrawBorder(q.uid(id, partPopup, 1), pu.box, rad, solidSides(1, edge))
	}
	plain, bold := pickerFont(12, false), pickerFont(12, true)
	big, bigBold := pickerFont(14, false), pickerFont(14, true)
	for i, cell := range pu.cells {
		r := Rect{pu.box.X + cell.r.X, pu.box.Y + cell.r.Y, cell.r.W, cell.r.H}
		base := 2 + i*4
		hot := c.pop.hot == i && cell.op != opNone && !cell.dis
		col := k.text
		switch {
		case cell.sel:
			col = k.selText
		case cell.dis:
			col = k.off
		case cell.dim:
			col = k.faint
		}
		switch cell.look {
		case lookDay, lookTime, lookMonth:
			switch {
			case cell.sel:
				l.FillRoundedRect(q.uid(id, partPopup, base), r, rad, SolidPaint(k.sel))
			case hot:
				l.FillRoundedRect(q.uid(id, partPopup, base), r, rad, SolidPaint(k.hover))
			}
			// The keyboard's cell has a ring. A dark popup draws it thinner,
			// and rings every chosen row of a time list.
			ring := 2.0
			if k.dark && cell.look != lookTime {
				ring = 1
			}
			if cell.cur || k.dark && cell.sel && cell.look == lookTime {
				l.DrawBorder(q.uid(id, partPopup, base+1), r, rad, solidSides(ring, k.ring))
			} else if cell.today && !cell.sel {
				l.DrawBorder(q.uid(id, partPopup, base+1), r, rad, solidSides(1, k.today))
			}
			regular, strong, down := plain, bold, 19.0
			switch cell.look {
			case lookTime:
				regular, strong, down = big, bigBold, 23
			case lookMonth:
				down = 21
			}
			if cell.sel {
				regular = strong
			}
			q.pickerText(id, base+2, cell.text, regular, r.X+math.Ceil(r.W/2), r.Y+down, col, true)
		case lookWeekday:
			q.pickerText(id, base+2, cell.text, plain, r.X+math.Ceil(r.W/2), r.Y+18, col, true)
		case lookTitle, lookLink, lookUp, lookDown:
			if hot {
				l.FillRoundedRect(q.uid(id, partPopup, base), r, rad, SolidPaint(k.hover))
			}
			switch cell.look {
			case lookTitle:
				q.pickerText(id, base+2, cell.text, bold, r.X+1, r.Y+16, k.title, false)
				cx := r.X + r.W - 4.5
				var b PathBuilder
				b.MoveTo(cx-3.5, r.Y+10)
				b.LineTo(cx+3.5, r.Y+10)
				b.LineTo(cx, r.Y+14)
				b.Close()
				l.FillPath(q.uid(id, partPopup, base+1), b.P, FillNonZero, SolidPaint(k.title))
			case lookLink:
				if !cell.dis {
					col = k.link
				}
				q.pickerText(id, base+2, cell.text, plain, r.X+3, r.Y+12, col, false)
			default:
				col = k.text
				if cell.dis {
					col = k.offArrow
				}
				l.FillPath(q.uid(id, partPopup, base+1), arrowPath(r.X+r.W/2, r.Y+5, cell.look == lookDown), FillNonZero, SolidPaint(col))
			}
		case lookYear:
			l.FillRect(q.uid(id, partPopup, base), r, SolidPaint(k.header))
			l.FillRect(q.uid(id, partPopup, base+1), Rect{r.X, r.Y + r.H - 1, r.W, 1}, SolidPaint(k.split))
			if k.dark {
				l.FillRect(q.uid(id, partPopup, base+3), Rect{r.X, r.Y + r.H, r.W, 1}, SolidPaint(k.ring))
			}
			q.pickerText(id, base+2, cell.text, plain, r.X+8, r.Y+16, col, false)
		case lookThumb:
			l.FillRect(q.uid(id, partPopup, base), r, SolidPaint(k.thumb))
		case lookRule:
			l.FillRect(q.uid(id, partPopup, base), r, SolidPaint(k.rule))
		case lookSplit:
			l.FillRect(q.uid(id, partPopup, base), r, SolidPaint(k.split))
		}
	}
}

// solidSides is a solid border of one width and colour.
func solidSides(w float64, c Color) (s [4]BorderSide) {
	for i := range s {
		s[i] = BorderSide{Style: BorderSolid, Width: w, Color: c}
	}
	return s
}

// arrowPath is the arrow of a calendar, 16 px high from top and centred on x:
// a stem and a head of two strokes at 45 degrees, pointing up or down.
func arrowPath(x, top float64, down bool) Path {
	y := func(v float64) float64 {
		if down {
			v = 16 - v
		}
		return top + v
	}
	var b PathBuilder
	// The head.
	b.MoveTo(x-7.5, y(7.65))
	b.LineTo(x, y(0.15))
	b.LineTo(x+7.5, y(7.65))
	b.LineTo(x+6.85, y(8.3))
	b.LineTo(x, y(1.45))
	b.LineTo(x-6.85, y(8.3))
	b.Close()
	// The stem, from just inside the tip.
	x0, x1, y0, y1 := x-0.53, x+0.53, y(1.2), y(16)
	if down {
		x0, x1 = x1, x0 // wound the same way as the mirrored head
	}
	b.MoveTo(x0, y0)
	b.LineTo(x1, y0)
	b.LineTo(x1, y1)
	b.LineTo(x0, y1)
	b.Close()
	return b.P
}

// pickerText draws one line of popup text on a baseline, centred on x or
// starting there.
func (q *painter) pickerText(owner NodeID, sub int, text string, st *Style, x, base float64, col Color, centred bool) {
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
	if centred {
		x -= w / 2
	}
	_, met, _ := q.p.lineBox(st)
	q.l.DrawGlyphRun(q.uid(owner, partPopup, sub), GlyphRunSpec{
		Face: q.p.runFace(run.Face, st), Size: run.Size, Origin: [2]float64{x, base}, Color: col,
		Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: text,
		Bounds: Rect{x, base - met.ascent, w, met.ascent + met.descent},
	})
}
