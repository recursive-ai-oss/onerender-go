package onerender

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The editable face of the date and time inputs (HTML Standard sections
// 4.10.5.1.7 to 4.10.5.1.11). The control shows the value as fields in the
// order of the en-US format: month, day and year, hour, minute and AM/PM, a
// month and year, a week and year. Browsers draw them so, and edit them a
// field at a time; the fields hold what the user typed even while the whole
// is not a valid date, and the value is the empty string until it is.

type dtFieldKind uint8

const (
	fMonth dtFieldKind = iota
	fDay
	fYear
	fHour
	fMinute
	fSecond
	fMilli
	fAMPM
	fWeek
	fCount
)

// dtSeg is one piece of the face: a literal, or a field.
type dtSeg struct {
	lit   string
	field dtFieldKind
	isFld bool
}

var monthNames = [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

func segLit(s string) dtSeg      { return dtSeg{lit: s} }
func segFld(f dtFieldKind) dtSeg { return dtSeg{field: f, isFld: true} }

func dtDateSegs(ios bool) []dtSeg {
	if ios {
		return []dtSeg{segFld(fMonth), segLit(" "), segFld(fDay), segLit(", "), segFld(fYear)}
	}
	return []dtSeg{segFld(fMonth), segLit("/"), segFld(fDay), segLit("/"), segFld(fYear)}
}

func dtTimeSegs(sec, ms, ios bool) []dtSeg {
	s := []dtSeg{segFld(fHour), segLit(":"), segFld(fMinute)}
	if sec || ms {
		s = append(s, segLit(":"), segFld(fSecond))
	}
	if ms {
		s = append(s, segLit("."), segFld(fMilli))
	}
	if ios {
		// Safari writes a narrow no-break space before AM and PM.
		return append(s, segLit("\u202f"), segFld(fAMPM))
	}
	return append(s, segLit(" "), segFld(fAMPM))
}

// dtLayout lists the pieces of the face of a type. A time shows seconds, and
// milliseconds, only when its step or value needs them.
func dtLayout(k dtKind, sec, ms, ios bool) []dtSeg {
	switch k {
	case dtDate:
		return dtDateSegs(ios)
	case dtMonth:
		return []dtSeg{segFld(fMonth), segLit(" "), segFld(fYear)}
	case dtWeek:
		return []dtSeg{segLit("Week "), segFld(fWeek), segLit(", "), segFld(fYear)}
	case dtTime:
		return dtTimeSegs(sec, ms, ios)
	case dtLocal:
		if ios {
			return append(append(dtDateSegs(true), segLit(" at ")), dtTimeSegs(sec, ms, true)...)
		}
		return append(append(dtDateSegs(false), segLit(", ")), dtTimeSegs(sec, ms, false)...)
	}
	return nil
}

// dtState is the state of a date or time control: what is in each field, the
// field being edited and the digits typed into it so far.
type dtState struct {
	kind dtKind
	ios  bool // the face is written as Safari on iOS writes it
	// android is set for the face of Chrome for Android: the value as plain
	// text, no editable fields, and the host's picker for a tap.
	android bool
	v       [fCount]int // -1 for an empty field
	cur     int         // index among the fields of the layout
	onBtn   bool        // the picker button, after the last field, has the focus
	buf     string      // what has been typed into the current field
	sec     bool        // the face has a seconds field
	ms      bool        // and a milliseconds field
	sig     string      // the layout the face nodes were made for
	segs    []dtSeg
	fields  []int // part index of each field, in order
	today   [3]int
	// lim holds the fields of the minimum and the maximum (-1 where the
	// control has none or the field does not apply); the arrows keep the
	// fields inside them where the range allows no other choice.
	lim [2][fCount]int
	// editH is the height of the editing area, gap the space after it and
	// ind the size of the picker button.
	editH, gap, ind float64
}

func newDtState(k dtKind) *dtState {
	s := &dtState{kind: k, today: [3]int{1970, 1, 1}}
	s.clear()
	return s
}

func (s *dtState) clear() {
	for i := range s.v {
		s.v[i] = -1
	}
	s.buf = ""
}

// fieldList is the fields of the layout in order.
func (s *dtState) fieldList() []dtFieldKind {
	var out []dtFieldKind
	for _, g := range dtLayout(s.kind, s.sec, s.ms, s.ios) {
		if g.isFld {
			out = append(out, g.field)
		}
	}
	return out
}

func (s *dtState) curField() dtFieldKind {
	fl := s.fieldList()
	if len(fl) == 0 {
		return fMonth
	}
	s.cur = min(max(s.cur, 0), len(fl)-1)
	return fl[s.cur]
}

// rawBounds returns the least and greatest value the field can take now,
// whatever the control's minimum and maximum say.
func (s *dtState) rawBounds(f dtFieldKind) (lo, hi int) {
	switch f {
	case fMonth:
		return 1, 12
	case fDay:
		if s.v[fMonth] >= 1 && s.v[fYear] >= 1 {
			return 1, daysInMonth(s.v[fYear], s.v[fMonth])
		}
		if s.v[fMonth] >= 1 {
			return 1, daysInMonth(2000, s.v[fMonth])
		}
		return 1, 31
	case fYear:
		return 1, dtMaxYear
	case fHour:
		return 1, 12
	case fMinute, fSecond:
		return 0, 59
	case fMilli:
		return 0, 999
	case fAMPM:
		return 0, 1
	case fWeek:
		if s.v[fYear] >= 1 {
			return 1, weeksInYear(s.v[fYear])
		}
		return 1, 53
	}
	return 0, 0
}

// bounds returns the least and greatest value the arrow keys give the field:
// the field's own range, narrowed by the minimum and maximum when they leave
// one year (and for the day, one month) to choose from.
func (s *dtState) bounds(f dtFieldKind) (lo, hi int) {
	lo, hi = s.rawBounds(f)
	mn, mx := &s.lim[0], &s.lim[1]
	if s.kind == dtTime {
		return
	}
	if f == fYear {
		if mn[fYear] > 0 {
			lo = max(lo, mn[fYear])
		}
		if mx[fYear] > 0 {
			hi = min(hi, mx[fYear])
		}
		return
	}
	if mn[fYear] <= 0 || mn[fYear] != mx[fYear] {
		return
	}
	switch f {
	case fMonth:
		if mn[fMonth] > 0 && mx[fMonth] > 0 {
			lo, hi = max(lo, mn[fMonth]), min(hi, mx[fMonth])
		}
	case fWeek:
		if mn[fWeek] > 0 && mx[fWeek] > 0 {
			lo, hi = max(lo, mn[fWeek]), min(hi, mx[fWeek])
		}
	case fDay:
		if mn[fMonth] > 0 && mn[fMonth] == mx[fMonth] && mn[fDay] > 0 && mx[fDay] > 0 {
			lo, hi = max(lo, mn[fDay]), min(hi, mx[fDay])
		}
	}
	if lo > hi {
		return s.rawBounds(f)
	}
	return
}

// setLimits reads the minimum and maximum attributes into the limits.
func (s *dtState) setLimits(min, max string) {
	for i, v := range [2]string{min, max} {
		for f := range s.lim[i] {
			s.lim[i][f] = -1
		}
		v = sanitizeDateTime(s.kind, v)
		if v == "" || s.kind == dtTime {
			continue
		}
		t := newDtState(s.kind)
		t.load(v)
		s.lim[i] = t.v
	}
}

// timeMs is the time of day the time fields make.
func (s *dtState) timeMs() int64 {
	h := int64(s.v[fHour] % 12)
	if s.v[fAMPM] == 1 {
		h += 12
	}
	ms := h*3600000 + int64(s.v[fMinute])*60000
	if s.sec || s.ms {
		ms += int64(s.v[fSecond]) * 1000
	}
	if s.ms {
		ms += int64(s.v[fMilli])
	}
	return ms
}

// value returns the value string the fields make, "" while they do not make
// a valid one.
func (s *dtState) value() string {
	for _, f := range s.fieldList() {
		lo, hi := s.rawBounds(f)
		if s.v[f] < lo || s.v[f] > hi {
			return ""
		}
	}
	switch s.kind {
	case dtDate:
		return dtFormat(dtDate, daysFromCivil(s.v[fYear], s.v[fMonth], s.v[fDay])*msPerDay)
	case dtMonth:
		return dtFormat(dtMonth, int64(s.v[fYear]-1970)*12+int64(s.v[fMonth]-1))
	case dtWeek:
		return dtFormat(dtWeek, (week1Monday(s.v[fYear])+int64(s.v[fWeek]-1)*7)*msPerDay)
	case dtTime:
		return dtFormat(dtTime, s.timeMs())
	case dtLocal:
		return dtFormat(dtLocal, daysFromCivil(s.v[fYear], s.v[fMonth], s.v[fDay])*msPerDay+s.timeMs())
	}
	return ""
}

func (s *dtState) setDate(days int64) {
	y, m, d := civilFromDays(days)
	s.v[fYear], s.v[fMonth], s.v[fDay] = y, m, d
}

func (s *dtState) setTime(ms int64) {
	h := int(ms / 3600000)
	s.v[fAMPM] = h / 12
	s.v[fHour] = h % 12
	if s.v[fHour] == 0 {
		s.v[fHour] = 12
	}
	s.v[fMinute] = int(ms / 60000 % 60)
	s.v[fSecond] = int(ms / 1000 % 60)
	s.v[fMilli] = int(ms % 1000)
}

// load puts a value into the fields; a value that does not parse empties
// them.
func (s *dtState) load(v string) {
	s.clear()
	n, ok := dtParse(s.kind, v)
	if !ok {
		return
	}
	switch s.kind {
	case dtDate:
		s.setDate(n / msPerDay)
	case dtMonth:
		y := 1970 + floorDiv(n, 12)
		s.v[fYear], s.v[fMonth] = int(y), int(n-floorDiv(n, 12)*12)+1
	case dtWeek:
		y, w := weekOfDay(n / msPerDay)
		s.v[fYear], s.v[fWeek] = y, w
	case dtTime:
		s.setTime(n)
	case dtLocal:
		d := floorDiv(n, msPerDay)
		s.setDate(d)
		s.setTime(n - d*msPerDay)
	}
}

// fieldText is what a field shows: its number padded, a month's name, or
// the placeholder of an empty field.
func (s *dtState) fieldText(f dtFieldKind) string {
	v := s.v[f]
	if v < 0 {
		switch f {
		case fMonth:
			if s.kind == dtMonth {
				return "---------"
			}
			return "mm"
		case fDay:
			return "dd"
		case fYear:
			if s.kind == dtMonth || s.kind == dtWeek {
				return "----"
			}
			return "yyyy"
		case fMilli:
			return "---"
		}
		return "--"
	}
	switch f {
	case fMonth:
		if s.kind == dtMonth && v >= 1 && v <= 12 {
			return monthNames[v-1]
		}
		if s.ios && v >= 1 && v <= 12 {
			return monthNames[v-1][:3]
		}
		return pad(v, 2)
	case fDay, fHour:
		if s.ios || s.android && f == fHour {
			return strconv.Itoa(v)
		}
		return pad(v, 2)
	case fMinute, fSecond, fWeek:
		return pad(v, 2)
	case fYear:
		return pad(v, 4)
	case fMilli:
		return pad(v, 3)
	case fAMPM:
		if v == 1 {
			return "PM"
		}
		return "AM"
	}
	return ""
}

// text is the whole face as one string.
func (s *dtState) text() string {
	out := ""
	if s.android && s.value() == "" {
		// Chrome for Android shows nothing for an empty or incomplete field.
		return ""
	}
	for _, g := range dtLayout(s.kind, s.sec, s.ms, s.ios) {
		if g.isFld {
			out += s.fieldText(g.field)
		} else {
			out += g.lit
		}
	}
	return out
}

// ---- typing -------------------------------------------------------------------

// dtDigits is how many digits a field takes before it is complete.
func dtDigits(f dtFieldKind) int {
	switch f {
	case fYear:
		return 6
	case fMilli:
		return 3
	case fAMPM:
		return 0
	}
	return 2
}

// leave finishes the current field: a number below the field's least (a lone
// zero in a month or day) is dropped.
func (s *dtState) leave() {
	s.onBtn = false
	f := s.curField()
	if lo, _ := s.rawBounds(f); s.v[f] >= 0 && s.v[f] < lo {
		s.v[f] = -1
	}
	s.buf = ""
}

// moveTo makes field i current.
func (s *dtState) moveTo(i int) {
	s.leave()
	s.cur = min(max(i, 0), len(s.fieldList())-1)
}

// typeRune handles a typed character; it reports whether the field took it.
func (s *dtState) typeRune(r rune) bool {
	f := s.curField()
	switch f {
	case fAMPM:
		switch r {
		case 'a', 'A':
			s.v[fAMPM] = 0
		case 'p', 'P':
			s.v[fAMPM] = 1
		default:
			return false
		}
		return true
	case fMonth:
		if s.kind == dtMonth && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return s.typeMonthName(r)
		}
	}
	if r < '0' || r > '9' {
		return false
	}
	lo, hi := s.rawBounds(f)
	// Typing is not limited by the other fields: a day of 31 in February is
	// typed as such and leaves the value empty and invalid.
	switch f {
	case fDay:
		hi = 31
	case fWeek:
		hi = 53
	}
	nb := s.buf + string(r)
	v, _ := strconv.Atoi(nb)
	switch {
	case f == fYear && (v > hi || len(nb) > dtDigits(f)):
		// The digit starts a new number.
		nb = string(r)
		v = int(r - '0')
	case v > hi && f != fMilli:
		// A number past the field's greatest becomes the greatest and
		// finishes the field.
		s.buf, s.v[f] = strconv.Itoa(hi), hi
		s.advanceUnlessMonth()
		return true
	case len(nb) > dtDigits(f):
		nb = string(r)
		v = int(r - '0')
	}
	s.buf, s.v[f] = nb, v
	// The field is complete when no further digit could make a valid number.
	if len(nb) >= dtDigits(f) || v*10 > hi && f != fYear {
		if v >= lo {
			s.advanceUnlessMonth()
		} else {
			s.buf = ""
		}
	}
	return true
}

func monthHasPrefix(name, p string) bool {
	return len(name) >= len(p) && asciiLower(name[:len(p)]) == asciiLower(p)
}

func (s *dtState) typeMonthName(r rune) bool {
	pick := func(p string) (first, n int) {
		for i, name := range monthNames {
			if monthHasPrefix(name, p) {
				if n == 0 {
					first = i + 1
				}
				n++
			}
		}
		return
	}
	nb := s.buf + string(r)
	m, n := pick(nb)
	if m == 0 {
		nb = string(r)
		m, n = pick(nb)
	}
	if m == 0 {
		return true
	}
	s.buf, s.v[fMonth] = nb, m
	if n == 1 {
		s.advanceUnlessMonth()
	}
	return true
}

// advanceUnlessMonth moves on from a complete field, except the month field
// of a month input, which stays current: what is typed next goes on into it
// (observed in browsers).
func (s *dtState) advanceUnlessMonth() {
	if s.kind == dtMonth && s.curField() == fMonth {
		s.buf = ""
		return
	}
	s.advance()
}

// advance completes the current field and moves to the next one, if any.
func (s *dtState) advance() {
	s.buf = ""
	if s.cur+1 < len(s.fieldList()) {
		s.cur++
	}
}

// stepField moves the current field one up or down, wrapping at its ends.
// An empty field starts at its least value going up and its greatest going
// down; an empty year starts at today's.
func (s *dtState) stepField(d int) {
	f := s.curField()
	s.buf = ""
	lo, hi := s.bounds(f)
	v := s.v[f]
	if rl, _ := s.rawBounds(f); v < rl {
		// A zero typed into a field that has no zero is no value yet.
		v = -1
	}
	switch {
	case v < 0 && f == fYear:
		v = s.today[0]
	case v < 0 && d > 0:
		v = lo
	case v < 0:
		v = hi
	case v+d > hi:
		v = lo
	case v+d < lo:
		v = hi
	default:
		v += d
	}
	s.v[f] = v
	s.fixDay()
}

// fixDay keeps the day and week inside their month and year.
func (s *dtState) fixDay() {
	if _, hi := s.rawBounds(fDay); s.v[fDay] > hi {
		s.v[fDay] = hi
	}
	if _, hi := s.rawBounds(fWeek); s.v[fWeek] > hi {
		s.v[fWeek] = hi
	}
}

// clearField empties the current field.
func (s *dtState) clearField() {
	s.v[s.curField()] = -1
	s.buf = ""
}

// ---- the page's part ----------------------------------------------------------

// SetToday sets the date the pickers call today: the date they open on, and
// the year an empty year field steps to. The default is 1970-01-01, since the
// page has no clock. Only the calendar date of t, as it reads in t's own
// location, is used; a year outside 1 to 275760 is ignored.
func (p *Page) SetToday(t time.Time) {
	y, m, d := t.Date()
	if y < 1 || y > dtMaxYear {
		return
	}
	p.in().today = [3]int{y, int(m), d}
}

// dtSecondsNeeded reports whether the face needs fields below the minute: the
// step is not a whole number of minutes, or the value has seconds.
func dtSecondsNeeded(t *Tree, id NodeID, k dtKind, value string) (sec, ms bool) {
	if k != dtTime && k != dtLocal {
		return
	}
	if step, any := dtStep(t, id, k); !any {
		sec = step%60000 != 0
		ms = step%1000 != 0
	}
	if n, ok := dtParse(k, value); ok {
		n -= floorDiv(n, msPerDay) * msPerDay
		sec = sec || n%60000 != 0
		ms = ms || n%1000 != 0
	}
	return sec || ms, ms
}

// syncDateFace keeps the nodes that draw a date or time control in line with
// its state.
func (p *Page) syncDateFace(id NodeID, c *ctl) {
	t := p.tree
	s := c.dt
	st := t.nodes[id].style
	if st == nil {
		return
	}
	if s.android {
		p.syncAndroidDateFace(id, c)
		return
	}
	segs := dtLayout(s.kind, s.sec, s.ms, s.ios)
	sig := strconv.Itoa(int(s.kind))
	if s.sec {
		sig += "s"
	}
	if s.ms {
		sig += "m"
	}
	valid := sig == s.sig && len(c.parts) == len(segs)
	for _, n := range c.parts {
		if !t.valid(n) || t.nodes[n].parent != id {
			valid = false
		}
	}
	if !valid {
		for _, n := range c.parts {
			if t.valid(n) {
				t.Remove(n)
				t.Free(n)
			}
		}
		c.parts = c.parts[:0]
		s.fields = s.fields[:0]
		for i, g := range segs {
			var n NodeID
			if g.isFld {
				n = t.newElem("span", inheritedStyle(st))
				kid := t.newTxt("")
				t.nodes[kid].synth = true
				t.AppendChild(n, kid)
				s.fields = append(s.fields, i)
			} else {
				n = t.newTxt(g.lit)
			}
			t.nodes[n].synth = true
			t.AppendChild(id, n)
			c.parts = append(c.parts, n)
		}
		s.sig, s.segs = sig, segs
	}
	s.cur = min(max(s.cur, 0), max(len(s.fields)-1, 0))
	focused := p.in().focus == id && !p.Disabled(id)
	for fi, pi := range s.fields {
		g := segs[pi]
		n := c.parts[pi]
		fs := inheritedStyle(st)
		fs.Display = DisplayInline
		if !s.ios {
			fs.Padding[EdgeLeft], fs.Padding[EdgeRight] = PxLength(1), PxLength(1)
		}
		if g.field == fAMPM && (s.kind == dtTime || s.kind == dtLocal) && !s.ios {
			// the space before AM/PM is drawn 0.2em wide (observed in browsers)
			em := 0.2
			if p.dtMonoFace(st) {
				em = 0.3 // a monospaced font gives the space 0.3 em
			}
			fs.Margin[EdgeLeft] = PxLength(em*st.FontSize - p.measureString(st, " "))
		}
		if focused && fi == s.cur && !s.onBtn {
			fs.BackgroundColor = selectionFill
			fs.Color = rgb8(255, 255, 255)
			// a dark control highlights the field in light blue under black
			// digits (observed in browsers)
			if !s.ios && !p.forcedOn(st) && usedDarkScheme(st.ColorScheme, p.opts.DarkScheme) {
				fs.BackgroundColor, fs.Color = rgb8(0x99, 0xc8, 0xff), rgb8(0, 0, 0)
			}
		}
		t.SetStyle(n, fs)
		if k := t.nodes[n].first; k != NoNode {
			t.SetText(k, s.fieldText(g.field))
		}
	}
}

// syncAndroidDateFace keeps the one text node that shows the value of a date
// or time control on Android in line with the control's state.
func (p *Page) syncAndroidDateFace(id NodeID, c *ctl) {
	t := p.tree
	s := c.dt
	text := s.text()
	if len(c.parts) == 1 && t.valid(c.parts[0]) && t.nodes[c.parts[0]].parent == id && s.sig == "android" {
		t.SetText(c.parts[0], text)
		return
	}
	for _, n := range c.parts {
		if t.valid(n) {
			t.Remove(n)
			t.Free(n)
		}
	}
	n := t.newTxt(text)
	t.nodes[n].synth = true
	t.AppendChild(id, n)
	c.parts = append(c.parts[:0], n)
	s.fields, s.segs, s.sig = s.fields[:0], nil, "android"
}

// refreshDateControl brings a date or time control up to date with its
// attributes: the value it takes from the markup, the fields it shows and the
// room they need.
func (p *Page) refreshDateControl(id NodeID, c *ctl, line float64, st *Style) {
	t := p.tree
	s := c.dt
	s.today = p.in().today
	if !c.dirty {
		// The fields hold what the user typed; they are read from the markup
		// only when the markup's value changes.
		v, _ := t.Attr(id, "value")
		if nv := sanitizeDateTime(s.kind, v); nv != c.value || c.parts == nil {
			c.value = nv
			s.load(nv)
		}
	}
	s.sec, s.ms = dtSecondsNeeded(t, id, s.kind, c.value)
	mn, _ := t.Attr(id, "min")
	mx, _ := t.Attr(id, "max")
	s.setLimits(mn, mx)
	p.syncDateFace(id, c)
	// The face is its editing area, as wide as the fields and separators
	// need at their widest, and the picker button. Browsers size the year for
	// the longest year the maximum allows (six digits when there is none)
	// and a month field for "mm" or the longest month name.
	yearDigits := 6
	if s.ios {
		yearDigits = 4 // Safari sizes the pill for a year of four digits
	}
	if mx, ok := t.Attr(id, "max"); ok {
		if v := sanitizeDateTime(s.kind, mx); v != "" {
			yearDigits = max(4, strings.IndexByte(v, '-'))
		}
	}
	zm := st.effZoom()
	measure := func(segs []dtSeg) float64 {
		w := 0.0
		for _, g := range segs {
			if !g.isFld {
				w += p.measureString(st, g.lit)
				continue
			}
			if !s.ios {
				w += float64(dtFieldPad * zm)
			}
			switch g.field {
			case fMonth:
				if s.kind == dtMonth || s.ios {
					// The widest month name, whatever the value (a face does not
					// change width as the month does); Safari writes three
					// letters in a date.
					best := 0.0
					for _, n := range monthNames {
						if s.kind != dtMonth {
							n = n[:3]
						}
						best = max(best, p.measureString(st, n))
					}
					w += best
				} else {
					w += max(p.measureString(st, "mm"), p.measureString(st, "00"))
				}
			case fYear:
				w += p.measureString(st, strings.Repeat("0", yearDigits))
			case fMilli:
				w += p.measureString(st, "000")
			case fAMPM:
				w += max(p.measureString(st, "AM"), p.measureString(st, "PM"))
			default:
				w += p.measureString(st, "00")
			}
		}
		return w
	}
	if s.android {
		// The content is 10 em wide, 15 em for datetime-local, and one line
		// plus 2 px high: Chrome for Android sizes the face by the font, not
		// by what the value says, and has no picker button.
		ems := 10.0
		if s.kind == dtLocal {
			ems = 15
		}
		s.editH = line + float64(2*zm)
		s.gap, s.ind = 0, 0
		c.autoW, c.autoH, c.center = ems*st.FontSize, s.editH, true
		return
	}
	w := measure(dtLayout(s.kind, s.sec, s.ms, s.ios))
	if s.ios {
		// Safari's pill is as wide as the widest text of its kind, with no
		// room for a picker button.
		if em := iosPillEm(s, st); em > 0 {
			// The pill's width is the whole box: take off the padding of half
			// an em and a pixel and the border pixel on both sides.
			w = em*st.FontSize - st.FontSize - float64(4*zm)
		}
		s.editH = line + float64(2*zm)
		s.gap, s.ind = 0, 0
		c.autoW, c.autoH, c.center = w, s.editH, true
		return
	}
	if p.dtMonoFace(st) && (s.kind == dtTime || s.kind == dtLocal) {
		w = dtMonoFaceWidth(s.kind, st.FontSize, float64(zm), w,
			measure(dtTimeSegs(false, false, false)), measure(dtTimeSegs(s.sec, s.ms, false)), measure(dtDateSegs(false)))
	} else {
		switch s.kind {
		case dtTime:
			w = math.Floor(w)
		case dtLocal:
			// browsers measure the separators of the combined face a little
			// narrower than the sum of the two parts
			w = math.Floor(w - 0.3)
			if p.measureString(st, "0") < 0.53*st.FontSize {
				// Observed in browsers for a face with narrow digits (Carlito at
				// 12 to 20px; Liberation Sans digits are 0.556 em): two pixels
				// wider than that sum.
				w += 2
			}
		default:
			w = math.Ceil(w - 0.05)
		}
	}
	s.editH = line + float64(2*zm) // the editing area is two pixels taller than a line
	// The sizes of the face are those of an unzoomed control, zoomed with it.
	s.gap, s.ind = dtGapAndIndicator(s.kind, s.editH/zm, st.FontSize/zm)
	s.gap, s.ind = float64(s.gap*zm), float64(s.ind*zm)
	c.autoW = w + s.gap + s.ind
	c.autoH = max(s.editH, s.ind)
	c.center = true
}

// iosPillEm is the width, in font sizes, that Safari on iOS gives the pill of
// a date input kind when the face is set in the system font and shows no
// seconds: 86, 61, 102, 94 and 151 px at 11 px (date, time, month, week,
// datetime-local), as measured in Safari. The system font is not available
// here, so the stand-in font's own widths would miss these by up to three
// pixels; a page that names a font of its own gets that font's measured text
// instead. It returns 0 where the measured text is used.
func iosPillEm(s *dtState, st *Style) float64 {
	if s.sec || s.ms || len(st.FontFamily) != 1 || asciiLower(st.FontFamily[0]) != "system-ui" {
		return 0
	}
	switch s.kind {
	case dtDate:
		return 86.0 / 11
	case dtTime:
		return 61.0 / 11
	case dtMonth:
		return 102.0 / 11
	case dtWeek:
		return 94.0 / 11
	case dtLocal:
		return 151.0 / 11
	}
	return 0
}

// dtMonoFace reports whether the control's text is set in a monospaced font,
// as the date and time inputs are unless the page names a family. Observed in
// browsers: such a face gives the space before AM/PM 0.3 em and a time face
// is wider than the sum of its parts by a pixel.
func (p *Page) dtMonoFace(st *Style) bool {
	return p.measureString(st, "i") == p.measureString(st, "W")
}

// dtMonoFaceWidth is the width of the editing area of a time or
// datetime-local face in a monospaced font. Observed in browsers from 10 to
// 32px: a time face is 4.5 font sizes and seven pixels wide, floored, plus what
// seconds and milliseconds add; a datetime-local face is its date part, its
// time part and a separator of 1.2 font sizes, floored. raw is the measured
// width of the face, base and withSec those of the time part without and with
// its seconds, date that of the date part.
func dtMonoFaceWidth(k dtKind, fs, zm, raw, base, withSec, date float64) float64 {
	time := 4.5*fs + float64(7*zm) + (withSec - base)
	if k == dtTime {
		return math.Floor(time + 1e-6)
	}
	sep := raw - date - withSec
	return math.Floor(date + time + sep - 0.01)
}

// dtFieldPad is the room a field adds to its text, one pixel on each side.
const dtFieldPad = 2

// dtGapAndIndicator is the space between the editing area and the picker
// button, and the button's size: the font size plus four pixels (observed in
// browsers at 13.33, 16 and 20 px). A time input leaves eight pixels and has a larger
// clock button.
func dtGapAndIndicator(k dtKind, editH, fs float64) (gap, ind float64) {
	if k == dtTime {
		// the clock button: 1.05 times the font size and six pixels
		// (observed in browsers from 10 to 32 px)
		return 8, 1.05*fs + 6
	}
	return 0, fs + 4
}

// dtIndicatorW is the room at the end of a date or time control for its
// picker button.
const dtIndicatorW = 20

// fieldsChanged is what an edit of the fields does: when the value they make
// differs from the control's value, it becomes the value, and input and
// change events say so (browsers fire change at once on these controls).
func (p *Page) fieldsChanged(id NodeID, c *ctl) {
	nv := c.dt.value()
	if nv != c.value {
		c.value = nv
		c.dirty = true
		p.touchControl(id, c)
		p.dispatchTrusted(id, "input", true, false, nil)
		p.dispatchTrusted(id, "change", true, false, nil)
		return
	}
	p.touchControl(id, c)
}

// dateKey handles a key on a date or time control and reports whether it used
// the key.
func (p *Page) dateKey(id NodeID, c *ctl, k KeyInput) bool {
	s := c.dt
	in := p.in()
	s.today = in.today
	in.caretT = in.now
	plain := k.Modifiers&(ModControl|ModAlt|ModMeta) == 0
	if in.open == id && p.pickerKey(id, c, k) {
		return true
	}
	if s.android {
		// There are no editable fields; the keys that open a picker do.
		switch {
		case k.Key == "F4", k.Key == "ArrowDown" && k.Modifiers&ModAlt != 0, plain && (k.Key == " " || k.Key == "Enter"):
			p.openPopup(id, c)
			return true
		}
		return false
	}
	if k.Key == "F4" || k.Key == "ArrowDown" && k.Modifiers&ModAlt != 0 {
		p.openPopup(id, c)
		return true
	}
	edit := !p.tree.attrBool(id, "readonly")
	if s.onBtn && k.Key != " " && k.Key != "Enter" {
		return plain // the button takes no field input
	}
	switch k.Key {
	case "ArrowLeft":
		s.moveTo(s.cur - 1)
	case "ArrowRight":
		s.moveTo(s.cur + 1)
	case "ArrowUp", "ArrowDown":
		if !plain {
			return false
		}
		if edit {
			d := 1
			if k.Key == "ArrowDown" {
				d = -1
			}
			s.stepField(d)
			p.fieldsChanged(id, c)
		}
		return true
	case "Backspace", "Delete":
		if edit {
			s.clearField()
			p.fieldsChanged(id, c)
		}
	case "Enter":
		// Enter in a field submits the form; on the picker button it is the
		// button's
		if !plain || s.onBtn {
			return false
		}
		p.implicitSubmit(id)
		return true
	case " ":
		p.openPopup(id, c)
		return true
	default:
		if plain && utf8.RuneCountInString(k.Key) == 1 {
			if r, _ := utf8.DecodeRuneInString(k.Key); edit && s.typeRune(r) {
				p.fieldsChanged(id, c)
			}
			return true
		}
		return false
	}
	p.touchControl(id, c)
	return true
}

// fieldTab moves between the fields with Tab and reports whether it did: at
// the last field (or the first, going back) Tab leaves the control.
func (p *Page) fieldTab(shift bool) bool {
	in := p.in()
	c := p.control(in.focus)
	if c == nil || c.dt == nil {
		return false
	}
	s := c.dt
	if s.android {
		return false
	}
	switch {
	case shift && s.onBtn:
		// back from the picker button to the last field
		s.onBtn = false
	case shift && s.cur > 0:
		s.moveTo(s.cur - 1)
	case !shift && s.onBtn:
		s.leave()
		return false
	case !shift && s.cur+1 < len(s.fieldList()):
		s.moveTo(s.cur + 1)
	case !shift:
		// after the last field the picker button is a stop of its own
		s.leave()
		s.onBtn = true
	default:
		s.leave()
		return false
	}
	if in.open == in.focus {
		in.open = NoNode
	}
	p.touchControl(in.focus, c)
	return true
}

// pressDate handles a primary press on a date or time control: on the picker
// button it opens or closes the popup, elsewhere it makes the field under the
// pointer the current one.
func (p *Page) pressDate(id NodeID, c *ctl, hit NodeID, in PointerInput) {
	st := p.in()
	r, ok := p.BoundingClientRect(id)
	if !ok {
		return
	}
	if ir, ok := p.facePart(id, c, ControlPartPickerIndicator); ok && in.X >= ir.X && in.X < ir.X+ir.W || !ok && in.X >= r.X+r.W-dtIndicatorW-2 {
		// A press on the button while the picker is open leaves it open
		// (observed in browsers).
		p.openPopup(id, c)
		return
	}
	s := c.dt
	if s.android {
		// A tap anywhere on the face goes to the picker.
		p.openPopup(id, c)
		return
	}
	best, bestD := s.cur, -1.0
	for fi, pi := range s.fields {
		if pi >= len(c.parts) {
			continue
		}
		fr, ok := p.BoundingClientRect(c.parts[pi])
		if !ok {
			continue
		}
		d := 0.0
		switch {
		case in.X < fr.X:
			d = fr.X - in.X
		case in.X >= fr.X+fr.W:
			d = in.X - (fr.X + fr.W)
		}
		if bestD < 0 || d < bestD {
			best, bestD = fi, d
		}
	}
	s.moveTo(best)
	st.caretT = st.now
	p.touchControl(id, c)
}

// pressList handles a primary press on a text input that has suggestions:
// on its arrow it opens or closes them. It reports whether it used the press.
func (p *Page) pressList(id NodeID, c *ctl, in PointerInput) bool {
	if len(p.datalistOptions(id, c)) == 0 {
		return false
	}
	r, ok := p.BoundingClientRect(id)
	if !ok || in.X < r.X+r.W-listArrowW-2 {
		return false
	}
	if p.in().justClosed != id {
		p.openPopup(id, c)
	}
	return true
}

// listArrowW is the width of the arrow at the end of an input with
// suggestions.
const listArrowW = 18

// closePopupOf closes the popup of a control when it is the one open.
func (p *Page) closePopupOf(id NodeID) {
	if in := p.in(); id != NoNode && in.open == id {
		in.open = NoNode
	}
}

// dateValidity adds the validity flags of a date or time control: typed fields
// that make no value are bad input; a value can be out of range or off the
// step (HTML Standard section 4.10.5.3).
func (p *Page) dateValidity(id NodeID, c *ctl, add func(ValidityFlags)) {
	s := c.dt
	if c.value == "" {
		for _, f := range s.fieldList() {
			if s.v[f] >= 0 {
				add(ValidityBadInput)
				return
			}
		}
		return
	}
	v, ok := dtParse(s.kind, c.value)
	if !ok {
		return
	}
	under, over, stepBad := dtConstraints(p.tree, id, s.kind, v)
	if under {
		add(ValidityRangeUnderflow)
	}
	if over {
		add(ValidityRangeOverflow)
	}
	if stepBad {
		add(ValidityStepMismatch)
	}
}
