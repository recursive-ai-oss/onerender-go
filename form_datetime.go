package onerender

import (
	"math"
	"strconv"
)

// Dates and times of the date and time input types (HTML Standard section
// 2.3.5, "Dates and times", and sections 4.10.5.1.7 to 4.10.5.1.11 for the
// input types). Every value is held as an integer: months since 1970-01 for a
// month, milliseconds since the epoch (at midnight UTC) for a date, a week
// (its Monday) and a local date and time, milliseconds since midnight for a
// time.

// dtKind is a date and time input type.
type dtKind uint8

const (
	dtNone dtKind = iota
	dtDate
	dtMonth
	dtWeek
	dtTime
	dtLocal
)

func dtKindOf(typ string) dtKind {
	switch typ {
	case "date":
		return dtDate
	case "month":
		return dtMonth
	case "week":
		return dtWeek
	case "time":
		return dtTime
	case "datetime-local":
		return dtLocal
	}
	return dtNone
}

const (
	msPerDay  = 86400000
	msPerWeek = 7 * msPerDay
	// dtMaxYear is the last year a date can hold: the end of the range of
	// time values the web platform's Date object supports.
	dtMaxYear = 275760
)

// isLeapYear reports whether a year of the proleptic Gregorian calendar has
// 366 days.
func isLeapYear(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

// daysInMonth returns the length of month m (1 to 12) of year y.
func daysInMonth(y, m int) int {
	switch m {
	case 2:
		if isLeapYear(y) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// daysFromCivil returns the days from 1970-01-01 to a date of the proleptic
// Gregorian calendar.
func daysFromCivil(y, m, d int) int64 {
	yy := int64(y)
	if m <= 2 {
		yy--
	}
	era := yy / 400
	if yy < 0 && yy%400 != 0 {
		era--
	}
	yoe := yy - era*400
	mp := int64(m+9) % 12
	doy := (153*mp+2)/5 + int64(d) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// civilFromDays is the inverse of daysFromCivil.
func civilFromDays(z int64) (y, m, d int) {
	z += 719468
	era := z / 146097
	if z < 0 && z%146097 != 0 {
		era--
	}
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	yy := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d = int(doy - (153*mp+2)/5 + 1)
	if mp < 10 {
		m = int(mp + 3)
	} else {
		m = int(mp - 9)
	}
	if m <= 2 {
		yy++
	}
	return int(yy), m, d
}

// weekdayOf returns the day of the week of a day count: 0 for Sunday.
func weekdayOf(days int64) int {
	w := (days + 4) % 7
	if w < 0 {
		w += 7
	}
	return int(w)
}

// weeksInYear returns 53 for a week-year that has 53 weeks and 52 for the
// others: those that start on a Thursday, or that are leap years starting on
// a Wednesday (HTML Standard section 2.3.5.8).
func weeksInYear(y int) int {
	jan1 := weekdayOf(daysFromCivil(y, 1, 1))
	if jan1 == 4 || jan1 == 3 && isLeapYear(y) {
		return 53
	}
	return 52
}

// week1Monday returns the day count of the Monday that starts week 1 of a
// week-year: the week with the year's first Thursday has number 1.
func week1Monday(y int) int64 {
	d := daysFromCivil(y, 1, 4)
	return d - int64((weekdayOf(d)+6)%7)
}

// weekOfDay returns the week-year and week number a day belongs to.
func weekOfDay(days int64) (y, w int) {
	cy, _, _ := civilFromDays(days)
	y = cy
	for _, c := range [...]int{cy + 1, cy, cy - 1} {
		if c < 1 || c > dtMaxYear {
			continue
		}
		if start := week1Monday(c); days >= start {
			return c, int((days-start)/7) + 1
		}
	}
	return cy, 1
}

// ---- parsing and formatting ---------------------------------------------------

func digitsAt(s string, i, n int) (int, bool) {
	if i < 0 || i+n > len(s) {
		return 0, false
	}
	v := 0
	for k := 0; k < n; k++ {
		c := s[i+k]
		if c < '0' || c > '9' {
			return 0, false
		}
		v = v*10 + int(c-'0')
	}
	return v, true
}

// parseYearPrefix reads the year of a date string: four or more digits, as
// many as there are, and returns the rest's offset.
func parseYearPrefix(s string) (year, next int, ok bool) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < 4 || i > 7 {
		return 0, 0, false
	}
	y, err := strconv.Atoi(s[:i])
	if err != nil || y < 1 || y > dtMaxYear {
		return 0, 0, false
	}
	return y, i, true
}

// parseMonthString parses "YYYY-MM" into months since 1970-01.
func parseMonthString(s string) (int64, bool) {
	y, i, ok := parseYearPrefix(s)
	if !ok || len(s) != i+3 || s[i] != '-' {
		return 0, false
	}
	m, ok := digitsAt(s, i+1, 2)
	if !ok || m < 1 || m > 12 {
		return 0, false
	}
	return int64(y-1970)*12 + int64(m-1), true
}

// parseDateString parses "YYYY-MM-DD" into milliseconds since the epoch.
func parseDateString(s string) (int64, bool) {
	days, ok := parseDays(s)
	return days * msPerDay, ok
}

func parseDays(s string) (int64, bool) {
	y, i, ok := parseYearPrefix(s)
	if !ok || len(s) != i+6 || s[i] != '-' || s[i+3] != '-' {
		return 0, false
	}
	m, ok1 := digitsAt(s, i+1, 2)
	d, ok2 := digitsAt(s, i+4, 2)
	if !ok1 || !ok2 || m < 1 || m > 12 || d < 1 || d > daysInMonth(y, m) {
		return 0, false
	}
	return daysFromCivil(y, m, d), true
}

// parseWeekString parses "YYYY-Www" into the milliseconds since the epoch
// of the Monday of that week.
func parseWeekString(s string) (int64, bool) {
	y, i, ok := parseYearPrefix(s)
	if !ok || len(s) != i+4 || s[i] != '-' || s[i+1] != 'W' {
		return 0, false
	}
	w, ok := digitsAt(s, i+2, 2)
	if !ok || w < 1 || w > weeksInYear(y) {
		return 0, false
	}
	return (week1Monday(y) + int64(w-1)*7) * msPerDay, true
}

// parseTimeString parses "HH:MM", "HH:MM:SS" and "HH:MM:SS.fff" (one to
// three fraction digits) into milliseconds since midnight.
func parseTimeString(s string) (int64, bool) {
	h, ok1 := digitsAt(s, 0, 2)
	m, ok2 := digitsAt(s, 3, 2)
	if !ok1 || !ok2 || len(s) < 5 || s[2] != ':' || h > 23 || m > 59 {
		return 0, false
	}
	ms := int64(h)*3600000 + int64(m)*60000
	if len(s) == 5 {
		return ms, true
	}
	sec, ok := digitsAt(s, 6, 2)
	if !ok || len(s) < 8 || s[5] != ':' || sec > 59 {
		return 0, false
	}
	ms += int64(sec) * 1000
	if len(s) == 8 {
		return ms, true
	}
	if s[8] != '.' || len(s) < 10 || len(s) > 12 {
		return 0, false
	}
	f, ok := digitsAt(s, 9, len(s)-9)
	if !ok {
		return 0, false
	}
	for k := len(s) - 9; k < 3; k++ {
		f *= 10
	}
	return ms + int64(f), true
}

// parseLocalString parses a local date and time, the two parts joined by T
// or a space, into milliseconds since the epoch.
func parseLocalString(s string) (int64, bool) {
	y, i, ok := parseYearPrefix(s)
	if !ok || len(s) < i+9 || s[i+6] != 'T' && s[i+6] != ' ' {
		return 0, false
	}
	_ = y
	days, ok := parseDays(s[:i+6])
	if !ok {
		return 0, false
	}
	t, ok := parseTimeString(s[i+7:])
	if !ok {
		return 0, false
	}
	return days*msPerDay + t, true
}

// dtParse parses a value of the type into its integer form.
func dtParse(k dtKind, s string) (int64, bool) {
	switch k {
	case dtDate:
		return parseDateString(s)
	case dtMonth:
		return parseMonthString(s)
	case dtWeek:
		return parseWeekString(s)
	case dtTime:
		return parseTimeString(s)
	case dtLocal:
		return parseLocalString(s)
	}
	return 0, false
}

func pad(v, n int) string {
	s := strconv.Itoa(v)
	for len(s) < n {
		s = "0" + s
	}
	return s
}

func fmtDays(days int64) string {
	y, m, d := civilFromDays(days)
	return pad(y, 4) + "-" + pad(m, 2) + "-" + pad(d, 2)
}

// fmtTimeOfDay writes milliseconds since midnight in the shortest valid form.
func fmtTimeOfDay(ms int64) string {
	h, m := ms/3600000, ms/60000%60
	sec, f := ms/1000%60, ms%1000
	s := pad(int(h), 2) + ":" + pad(int(m), 2)
	if sec != 0 || f != 0 {
		s += ":" + pad(int(sec), 2)
	}
	if f != 0 {
		fs := pad(int(f), 3)
		for fs[len(fs)-1] == '0' {
			fs = fs[:len(fs)-1]
		}
		s += "." + fs
	}
	return s
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// dtFormat writes an integer form as the value string of the type.
func dtFormat(k dtKind, v int64) string {
	switch k {
	case dtDate:
		return fmtDays(floorDiv(v, msPerDay))
	case dtMonth:
		y := 1970 + floorDiv(v, 12)
		return pad(int(y), 4) + "-" + pad(int(v-floorDiv(v, 12)*12)+1, 2)
	case dtWeek:
		y, w := weekOfDay(floorDiv(v, msPerDay))
		return pad(y, 4) + "-W" + pad(w, 2)
	case dtTime:
		return fmtTimeOfDay(v)
	case dtLocal:
		d := floorDiv(v, msPerDay)
		return fmtDays(d) + "T" + fmtTimeOfDay(v-d*msPerDay)
	}
	return ""
}

// sanitizeDateTime applies the value sanitization algorithm of a date and
// time type: a value that is not a valid string becomes empty, and a local
// date and time is normalized to its shortest form (HTML Standard section
// 4.10.5.1.11).
func sanitizeDateTime(k dtKind, s string) string {
	v, ok := dtParse(k, s)
	if !ok {
		return ""
	}
	if k == dtLocal {
		return dtFormat(k, v)
	}
	return s
}

// ---- range and step -----------------------------------------------------------

// dtScale is the number of integer-form units in one unit of the step
// attribute, the default step in those units, and the step base used when
// the control gives none (HTML Standard sections 4.10.5.1.7 to 4.10.5.1.11,
// "step scale factor", "default step" and "default step base").
func dtScale(k dtKind) (scale float64, def float64, base int64) {
	switch k {
	case dtDate:
		return msPerDay, 1, 0
	case dtMonth:
		return 1, 1, 0
	case dtWeek:
		return msPerWeek, 1, -3 * msPerDay
	case dtTime, dtLocal:
		return 1000, 60, 0
	}
	return 1, 1, 0
}

// dtStep returns the allowed value step of a control in integer-form units
// and whether it is "any".
func dtStep(t *Tree, id NodeID, k dtKind) (step int64, any bool) {
	scale, def, _ := dtScale(k)
	s := def
	if sv, ok := t.Attr(id, "step"); ok {
		if asciiLower(trimHTMLSpace(sv)) == "any" {
			return 0, true
		}
		if f, ok := parseValidFloat(trimHTMLSpace(sv)); ok && f > 0 {
			s = f
		}
	}
	step = int64(math.Round(s * scale))
	if step < 1 {
		step = int64(def * scale)
	}
	return step, false
}

// dtBounds reads the min and max attributes.
func dtBounds(t *Tree, id NodeID, k dtKind) (mn, mx int64, hasMin, hasMax bool) {
	if v, ok := t.Attr(id, "min"); ok {
		mn, hasMin = dtParse(k, v)
	}
	if v, ok := t.Attr(id, "max"); ok {
		mx, hasMax = dtParse(k, v)
	}
	return
}

// dtStepBase is the step base of a control: its minimum, else the value
// attribute, else the type's default.
func dtStepBase(t *Tree, id NodeID, k dtKind) int64 {
	if mn, _, ok, _ := dtBounds(t, id, k); ok {
		return mn
	}
	if v, ok := t.Attr(id, "value"); ok {
		if n, ok := dtParse(k, v); ok {
			return n
		}
	}
	_, _, b := dtScale(k)
	return b
}

// dtConstraints returns the validity flags of a value of a date and time
// type that parses: range underflow and overflow, and step mismatch. A time
// whose maximum is before its minimum is a range that wraps past midnight
// (HTML Standard section 4.10.5.1.10).
func dtConstraints(t *Tree, id NodeID, k dtKind, v int64) (under, over, stepBad bool) {
	mn, mx, hasMin, hasMax := dtBounds(t, id, k)
	switch {
	case k == dtTime && hasMin && hasMax && mx < mn:
		if v < mn && v > mx {
			under, over = true, true
		}
	default:
		under = hasMin && v < mn
		over = hasMax && v > mx
	}
	if step, any := dtStep(t, id, k); !any {
		d := v - dtStepBase(t, id, k)
		if d%step != 0 {
			stepBad = true
		}
	}
	return
}
