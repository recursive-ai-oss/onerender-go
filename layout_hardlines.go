package onerender

import (
	"slices"
	"sort"
	"unicode/utf8"
)

// Long preformatted text (a textarea, a pre) is laid out one hard line at a
// time, and the lines of every hard line the text still has are kept. After an
// edit only the hard lines around it are shaped and broken again; the lines
// before it stay as they are and the lines after it are moved by how far the
// text and the lines before them changed.
//
// A hard line is the text up to and including a preserved line feed. Lines
// of different hard lines do not influence each other when nothing floats
// beside the text, nothing carries from one line to the next (indent, balance,
// bidi, capitalisation, first-line styling) and no character changes what its
// neighbours look like across a line feed; hardLineText admits only text and
// styles for which that holds, and the general paragraph layout handles the
// rest.

// hardLinesDisabled turns the hard line layout and the shaping of long runs in
// pieces off, so tests can compare them with the general paragraph layout.
var hardLinesDisabled bool

// hlMinText is the shortest text laid out by hard lines: a shorter one costs
// little to lay out whole.
const hlMinText = 4096

// hlKey is everything outside the text that the lines of the hard lines
// depend on. Two layouts with equal keys and equal hard lines make equal
// lines.
type hlKey struct {
	block, text *Style
	fonts       *fontSet
	fontGen     int
	x, w        float64
	dir         Direction
	maxLines    int
}

// hlRec is one hard line of a preformatted text.
type hlRec struct {
	// raw0 and rawN are the byte range of the hard line in the box's text,
	// coll0 and collN its range in the text after white space processing,
	// where the offsets of its text fragments are counted.
	raw0, rawN   int
	coll0, collN int
	// l0 is the index in hardLines.lines of its first line.
	l0 int
	// y is the top of its first line below the top of the block's content,
	// and h how tall its lines are together.
	y, h float64
	// firstBase and lastBase are the baselines of the first and last line
	// with content, from the top of the hard line, when hasBase.
	hasBase             bool
	firstBase, lastBase float64
	edges, text         bool
}

// hardLines is what a block keeps of the lines of its last layout by hard
// lines.
type hardLines struct {
	key  hlKey
	text string
	recs []hlRec
	// lines are the line fragments of every hard line in order, and lineOff
	// the distance of each from the top of its hard line.
	lines   []*Fragment
	lineOff []float64
	// top is where the block's content started when the lines were placed.
	top float64
}

// layoutHardLines lays out the block's text by hard lines. It reports false,
// leaving nothing behind, when the block is not one it handles.
func (c *layoutCtx) layoutHardLines(b *Box, in inlineIn) (inlineOut, bool) {
	if c.hlSub {
		return inlineOut{}, false
	}
	ch := c.hardLineText(b, &in)
	if ch == nil {
		if b.cold != nil && b.cold.hl != nil {
			b.cold.hl = nil
		}
		return inlineOut{}, false
	}
	text := ch.Text
	key := hlKey{block: b.Style, text: ch.Style, fonts: c.fonts, fontGen: c.fonts.gen + c.fonts.sys.added, x: in.x, w: in.w, dir: in.dir, maxLines: c.lim.MaxLines}
	hl := b.cd().hl
	if hl == nil || hl.key != key {
		hl = &hardLines{key: key}
		b.cdw().hl = hl
	}
	old := hl.text
	recs := hl.recs

	// The hard lines before the first changed byte that end in a line feed
	// are kept, as are the ones after the last changed byte that start where
	// an old hard line did.
	p, s := 0, 0
	if len(recs) > 0 {
		p = commonPrefix(old, text)
		s = commonSuffix(old[p:], text[p:])
	}
	i0 := sort.Search(len(recs), func(i int) bool { return recs[i].raw0+recs[i].rawN > p })
	if i0 == len(recs) && i0 > 0 && old[len(old)-1] != '\n' {
		i0--
	}
	pos, y, coll := 0, 0.0, 0
	if i0 > 0 {
		r := &recs[i0-1]
		pos, y, coll = r.raw0+r.rawN, r.y+r.h, r.coll0+r.collN
	}
	delta := len(old) - len(text)
	var mid []hlRec
	var midLines []*Fragment
	var midOff []float64
	j := len(recs)
	sub, holder := &Box{}, &Box{}
	for pos < len(text) {
		if pos >= len(text)-s && len(recs) > 0 {
			// A hard line that starts in the unchanged tail and did before the
			// edit ends the work.
			from := pos + delta
			k := sort.Search(len(recs), func(i int) bool { return recs[i].raw0 >= from })
			if k < len(recs) && recs[k].raw0 == from && k >= i0 {
				j = k
				break
			}
		}
		e := len(text)
		if i := indexByteFrom(text, '\n', pos); i >= 0 {
			e = i + 1
		}
		seg := text[pos:e]
		if !hlPlainText(seg) {
			b.cold.hl = nil
			return inlineOut{}, false
		}
		*sub = *ch
		sub.Text = seg
		*holder = *b
		holder.Children = []*Box{sub}
		sub.Parent = holder
		in2 := in
		in2.y = in.y + y
		c.hlSub = true
		res := c.layoutInline(holder, in2)
		c.hlSub = false
		var prevSpace = true
		collN := len(collapseText(c.hlBuf[:0], seg, ch.Style.Collapse, &prevSpace))
		rec := hlRec{raw0: pos, rawN: e - pos, coll0: coll, collN: collN, l0: len(midLines), y: y, h: res.height,
			hasBase: res.hasBase, firstBase: res.firstBase, lastBase: res.lastBase, edges: res.edges, text: res.text}
		for _, lf := range res.lines {
			midOff = append(midOff, lf.absY-in2.y)
			midLines = append(midLines, lf)
			hlAdopt(lf, holder, b, sub, ch, coll)
		}
		c.p.fpool.putKids(res.lines)
		mid = append(mid, rec)
		pos, y, coll = e, y+res.height, coll+collN
		if c.err != nil {
			b.cold.hl = nil
			return inlineOut{}, false
		}
	}

	// Splice the new hard lines in place of the changed ones.
	var l0, tl0 int
	if i0 < len(recs) {
		l0 = recs[i0].l0
	} else {
		l0 = len(hl.lines)
	}
	if j < len(recs) {
		tl0 = recs[j].l0
	} else {
		tl0 = len(hl.lines)
	}
	dRaw, dColl, dY, dL := 0, 0, 0.0, 0
	if j < len(recs) {
		dRaw = len(text) - len(old)
		dColl = coll - recs[j].coll0
		dY = y - recs[j].y
		dL = l0 + len(midLines) - tl0
	}
	for k := range mid {
		mid[k].l0 += l0
	}
	hl.recs = slices.Replace(recs, i0, j, mid...)
	hl.lines = slices.Replace(hl.lines, l0, tl0, midLines...)
	hl.lineOff = slices.Replace(hl.lineOff, l0, tl0, midOff...)
	tail := i0 + len(mid)
	dTop := in.y - hl.top
	for k := tail; k < len(hl.recs); k++ {
		r := &hl.recs[k]
		r.raw0 += dRaw
		r.coll0 += dColl
		r.l0 += dL
		r.y += dY
	}
	if dColl != 0 {
		for _, lf := range hl.lines[l0+len(midLines):] {
			hlShiftOffsets(lf, dColl)
		}
	}
	// Lines that moved get their position again from their hard line's.
	switch {
	case dTop != 0:
		hl.setPositions(in.y, 0)
	case dY != 0:
		hl.setPositions(in.y, l0+len(midLines))
	}
	hl.text, hl.top = text, in.y

	var out inlineOut
	if len(hl.lines) > c.lim.MaxLines {
		b.cold.hl = nil
		return inlineOut{}, false
	}
	out.lines = c.p.fpool.getKids(len(hl.lines))
	out.lines = append(out.lines, hl.lines...)
	for k := range hl.recs {
		r := &hl.recs[k]
		if r.hasBase {
			if !out.hasBase {
				out.hasBase = true
				out.firstBase = r.y + r.firstBase
			}
			out.lastBase = r.y + r.lastBase
		}
		out.edges = out.edges || r.edges
		out.text = out.text || r.text
	}
	if n := len(hl.recs); n > 0 {
		out.height = hl.recs[n-1].y + hl.recs[n-1].h
	}
	return out, true
}

// setPositions places the lines from index from on at the top y of the block
// plus the offsets of their hard lines.
func (hl *hardLines) setPositions(y float64, from int) {
	if from >= len(hl.lines) {
		return
	}
	// the first hard line that holds line index from
	k := sort.Search(len(hl.recs), func(i int) bool { return hl.recs[i].l0 > from }) - 1
	k = max(k, 0)
	for ; k < len(hl.recs); k++ {
		r := &hl.recs[k]
		end := len(hl.lines)
		if k+1 < len(hl.recs) {
			end = hl.recs[k+1].l0
		}
		for i := max(r.l0, from); i < end; i++ {
			hl.lines[i].absY = y + r.y + hl.lineOff[i]
		}
	}
}

// hlAdopt turns a line made for a one-hard-line copy of the text into a line
// of the block itself: the fragments belong to the real boxes and count their
// text offsets in the whole text.
func hlAdopt(line *Fragment, holder, b, sub, ch *Box, coll int) {
	stack := []*Fragment{line}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch f.Box {
		case holder:
			f.Box = b
		case sub:
			f.Box = ch
		}
		if f.Kind == FragText {
			f.psOff += coll
		}
		stack = append(stack, f.Children...)
	}
}

// hlShiftOffsets moves the text offsets of a line's fragments by d.
func hlShiftOffsets(line *Fragment, d int) {
	stack := []*Fragment{line}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragText {
			f.psOff += d
		}
		stack = append(stack, f.Children...)
	}
}

// hardLineText returns the text box of a block that is laid out by hard
// lines, or nil.
func (c *layoutCtx) hardLineText(b *Box, in *inlineIn) *Box {
	if c.hlSub || hardLinesDisabled || in.measure || in.first.line != nil || in.first.letter != nil || in.trim != 0 ||
		in.markerA != 0 || in.markerD != 0 || c.ell != nil || c.clamped != 0 || c.inCols != 0 || c.balOn ||
		c.p.paged != nil || c.p.fpool.off || c.frame.Vertical() {
		return nil
	}
	if len(b.Children) != 1 {
		return nil
	}
	ch := b.Children[0]
	if ch.Kind != BoxText || ch.OutOfFlow || len(ch.Text) < hlMinText || len(ch.Text) > c.lim.MaxTextBytes {
		return nil
	}
	if in.bfc != nil && (len(in.bfc.floats) > 0 || in.bfc.shaped > 0) {
		return nil
	}
	if !hlPlainStyle(b.Style) || !hlPlainStyle(ch.Style) {
		return nil
	}
	return ch
}

// hlPlainStyle reports whether a style leaves each hard line to itself.
func hlPlainStyle(st *Style) bool {
	return st.Collapse != WhiteSpaceCollapseCollapse && st.Bidi != UnicodeBidiOverride && st.Bidi != UnicodeBidiIsolateOverride && st.Bidi != UnicodeBidiPlaintext &&
		st.TextTransform == 0 && !st.TextFullWidth && !st.TextFullSizeKana && st.WordSpaceTransform == 0 &&
		st.TextIndent.Resolve(0) == 0 && st.TextIndent.Resolve(100) == 0 && !st.TextIndentHanging && !st.TextIndentEachLine &&
		st.HangingPunctuation == 0 && st.TextBoxTrim == 0 && !st.TextWrapBalance &&
		st.LineClamp == 0 && !st.Clamp && st.TextCombine == 0 &&
		st.TextAlign != TextAlignJustify && st.TextAlign != TextAlignJustifyAll &&
		st.TextAlignLast != TextAlignJustify && st.TextAlignLast != TextAlignJustifyAll &&
		st.Hyphens != HyphensAuto && st.WordBreak != WordBreakAutoPhrase && !st.WritingMode.Vertical() &&
		st.TextAutospace == 0 && !st.TextOverflowEllipsis && st.LineClampEllipsis == ""
}

// hlPlainText reports whether text holds only characters whose shaping and
// line breaking do not reach across a line feed: printable Latin text, tabs
// and general punctuation.
func hlPlainText(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			if c < 0x20 && c != '\n' && c != '\t' || c == 0x7f {
				return false
			}
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r >= 0xA0 && r <= 0x24F && r != 0xAD,
			r >= 0x2010 && r <= 0x2027, r >= 0x2030 && r <= 0x205E:
		default:
			return false
		}
		i += n
	}
	return true
}

func indexByteFrom(s string, c byte, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// commonPrefix returns how many leading bytes a and b share.
func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for ; i+256 <= n && a[i:i+256] == b[i:i+256]; i += 256 {
	}
	for ; i+8 <= n && a[i:i+8] == b[i:i+8]; i += 8 {
	}
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

// commonSuffix returns how many trailing bytes a and b share.
func commonSuffix(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for ; i+256 <= n && a[len(a)-i-256:len(a)-i] == b[len(b)-i-256:len(b)-i]; i += 256 {
	}
	for ; i+8 <= n && a[len(a)-i-8:len(a)-i] == b[len(b)-i-8:len(b)-i]; i += 8 {
	}
	for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
		i++
	}
	return i
}
