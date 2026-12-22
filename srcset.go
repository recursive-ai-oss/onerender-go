package onerender

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml/css"
)

// Choosing among the candidates of a srcset (HTML Standard section 4.8.4.3):
// pixel densities, width descriptors with sizes, and sizes=auto.

type srcsetCand struct {
	url     string
	density float64 // the x descriptor, 1 without one, 0 with a width
	width   int     // the w descriptor, 0 without one
}

// maxSrcsetCands bounds the candidates read from one srcset.
const maxSrcsetCands = 64

// parseSrcset reads the image candidates of a srcset attribute (HTML Standard
// section 4.8.4.3.6): a url, then optionally a density such as 2x or a width
// such as 400w, which may come with a height. A candidate with a descriptor
// that is malformed, repeated or in conflict is skipped.
func parseSrcset(s string) []srcsetCand {
	var out []srcsetCand
	i := 0
	for i < len(s) && len(out) < maxSrcsetCands {
		for i < len(s) && (isHTMLSpace(s[i]) || s[i] == ',') {
			i++
		}
		j := i
		for j < len(s) && !isHTMLSpace(s[j]) {
			j++
		}
		u := s[i:j]
		i = j
		if u == "" {
			break
		}
		desc := ""
		if strings.HasSuffix(u, ",") {
			u = strings.TrimRight(u, ",")
		} else {
			// The descriptors end at a comma outside parentheses.
			k, depth := i, 0
			for k < len(s) && (s[k] != ',' || depth > 0) {
				switch s[k] {
				case '(':
					depth++
				case ')':
					depth = max(depth-1, 0)
				}
				k++
			}
			desc = s[i:k]
			i = k
		}
		if u == "" {
			continue
		}
		if c, ok := srcsetDescriptors(u, desc); ok {
			out = append(out, c)
		}
	}
	return out
}

func srcsetDescriptors(u, desc string) (srcsetCand, bool) {
	c := srcsetCand{url: u, density: 1}
	var hasX, hasW, hasH bool
	for i := 0; i < len(desc); {
		if isHTMLSpace(desc[i]) {
			i++
			continue
		}
		j := i
		for j < len(desc) && !isHTMLSpace(desc[j]) {
			j++
		}
		num, unit := desc[i:j-1], desc[j-1]
		i = j
		switch unit {
		case 'w':
			n, ok := srcsetInteger(num)
			if !ok || n == 0 || hasW || hasX {
				return c, false
			}
			hasW, c.width, c.density = true, n, 0
		case 'h':
			if n, ok := srcsetInteger(num); !ok || n == 0 || hasH || hasX {
				return c, false
			}
			hasH = true
		case 'x', 'X':
			if !htmlNumber(num) || hasX || hasW || hasH {
				return c, false
			}
			v, err := strconv.ParseFloat(num, 64)
			if err != nil || !(v > 0) {
				return c, false
			}
			hasX, c.density = true, v
		default:
			return c, false
		}
	}
	return c, !hasH || hasW
}

// srcsetInteger reads a valid non-negative integer, saturating at a size no
// picture has.
func srcsetInteger(s string) (int, bool) {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = min(n*10+int(s[i]-'0'), 1<<27)
	}
	return n, s != ""
}

// htmlNumber reports whether s is written as a valid floating-point number
// (HTML Standard section 2.3.4.3), which has no sign but a minus, no
// hexadecimal and no infinity.
func htmlNumber(s string) bool {
	i := 0
	digits := func() bool {
		j := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i > j
	}
	if i < len(s) && s[i] == '-' {
		i++
	}
	whole := digits()
	if i < len(s) && s[i] == '.' {
		i++
		if !digits() {
			return false
		}
	} else if !whole {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if !digits() {
			return false
		}
	}
	return i == len(s)
}

// sizesAuto reports whether a sizes attribute asks for the laid-out width: it
// is auto or a list that starts with it.
func sizesAuto(s string) bool {
	return len(s) >= 4 && asciiLower(s[:4]) == "auto" && (len(s) == 4 || s[4] == ',')
}

// allowsAutoSizes reports whether an img takes its laid-out width as the slot
// its picture fills (HTML Standard section 4.8.4.3, "allows auto-sizes").
func (p *Page) allowsAutoSizes(id NodeID) bool {
	t := p.tree
	if t.nodes[id].tag != "img" {
		return false
	}
	sizes, _ := t.Attr(id, "sizes")
	loading, _ := t.Attr(id, "loading")
	return sizesAuto(sizes) && asciiLower(loading) == "lazy"
}

// imgSlot is the width in CSS px the picture of an img is chosen to fill, by
// the sizes attribute that applies. wait is true when that is the width of the
// img's box and no layout has measured it yet.
func (p *Page) imgSlot(id NodeID, sizes string) (slot float64, wait bool) {
	if !sizesAuto(sizes) {
		return p.sizesWidth(sizes), false
	}
	// Without loading=lazy the whole attribute counts for nothing (observed
	// in browsers).
	if !p.allowsAutoSizes(id) {
		return p.sizesWidth(""), false
	}
	if p.autoImgs == nil {
		p.autoImgs = map[NodeID]struct{}{}
	}
	p.autoImgs[id] = struct{}{}
	c := p.tree.nodes[id].cd()
	return c.slot, !c.slotKnown
}

// settleImageSlots measures the boxes of the sizes=auto images after a layout
// and reports whether one now chooses another picture, which needs another
// layout. Its cost is that of those images alone.
func (p *Page) settleImageSlots() bool {
	if len(p.autoImgs) == 0 || p.rootBox == nil {
		return false
	}
	t := p.tree
	changed := false
	for _, id := range slices.Sorted(maps.Keys(p.autoImgs)) {
		if !t.valid(id) || t.nodes[id].kind != NodeElement || !p.allowsAutoSizes(id) {
			delete(p.autoImgs, id)
			continue
		}
		// An image with no box has no width to choose by: it keeps the picture
		// it has, or waits for one, as a lazy image that is not shown does
		// (observed in browsers).
		f := p.boxFragment(id)
		if f == nil {
			continue
		}
		w := f.contW
		c := t.nodes[id].cdw()
		if c.slotKnown && c.slot == w {
			continue
		}
		c.slot, c.slotKnown = w, true
		if _, _, _, _, key := p.imageKey(id); c.img == nil || key != c.imgSrc {
			t.mark(id, dirtyAttrs)
			changed = true
		}
	}
	return changed
}

// sizesCache remembers what sizes attributes answered in one environment.
type sizesCache struct {
	env    css.Environment
	widths map[string]float64
}

// sizesWidth evaluates a sizes attribute: the length of the first entry whose
// media condition matches, else the width of the viewport (HTML Standard
// section 4.8.4.3.8). An entry that does not parse is skipped.
func (p *Page) sizesWidth(sizes string) float64 {
	env := p.sourceEnv()
	if trimSpace(sizes) == "" {
		return env.Width
	}
	c := &p.sizes
	if env != c.env || len(c.widths) >= maxSourceMedia {
		c.env = env
		clear(c.widths)
	}
	if w, ok := c.widths[sizes]; ok {
		return w
	}
	// Font-relative units are those of the initial font (section 4.8.4.3.8,
	// as in media queries).
	u := unitCtx{fs: 16, rootFs: 16, vw: env.Width, vh: env.Height}
	w := env.Width
	for _, e := range splitTopCommas(stripCSSComments(sizes)) {
		cond, value, ok := sizesEntry(e)
		if !ok {
			continue
		}
		v, ok := sourceSizeValue(value, u)
		if ok && (cond == "" || isMediaCondition(cond) && p.sourceMediaMatches(cond)) {
			w = v
			break
		}
	}
	if c.widths == nil {
		c.widths = map[string]float64{}
	}
	c.widths[sizes] = w
	return w
}

// sizesEntry splits one entry of a sizes list into its media condition, which
// may be empty, and the last component value, its length.
func sizesEntry(e string) (cond, value string, ok bool) {
	e = strings.Trim(e, " \t\n\f\r")
	if e == "" {
		return "", "", false
	}
	i := len(e)
	if e[i-1] == ')' {
		depth := 0
		for i > 0 {
			i--
			if e[i] == ')' {
				depth++
			} else if e[i] == '(' {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if depth != 0 {
			return "", "", false
		}
		for i > 0 && (isAlpha(e[i-1]) || e[i-1] == '-') {
			i--
		}
	} else {
		for i > 0 && !isHTMLSpace(e[i-1]) && e[i-1] != ')' {
			i--
		}
	}
	return strings.TrimRight(e[:i], " \t\n\f\r"), e[i:], true
}

// sourceSizeValue reads a source size value: a length that is not negative,
// or a math function, whose negative results count as zero.
func sourceSizeValue(v string, u unitCtx) (float64, bool) {
	v = asciiLower(v)
	if v == "" || strings.IndexByte(v, '%') >= 0 {
		return 0, false
	}
	if v[len(v)-1] != ')' {
		if c := v[0]; c != '+' && c != '.' && (c < '0' || c > '9') {
			return 0, false
		}
		// Only zero may go without a unit.
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			return 0, n == 0
		}
	} else if v[0] == '(' {
		return 0, false
	}
	l, ok := ParseLength(pxify(v, u, false))
	if !ok || l.Kind != LengthPx {
		return 0, false
	}
	if !(l.Px > 0) {
		return 0, true
	}
	return min(l.Px, 1e7), true
}

// isMediaCondition reports whether s may be a media condition, which unlike a
// media query names no media type.
func isMediaCondition(s string) bool {
	if s[0] == '(' {
		return true
	}
	return len(s) > 3 && asciiLower(s[:3]) == "not" && (isHTMLSpace(s[3]) || s[3] == '(')
}

// stripCSSComments puts a space where each comment of s was.
func stripCSSComments(s string) string {
	if !strings.Contains(s, "/*") {
		return s
	}
	var b strings.Builder
	for {
		before, after, ok := strings.Cut(s, "/*")
		b.WriteString(before)
		if !ok {
			return b.String()
		}
		b.WriteByte(' ')
		_, s, ok = strings.Cut(after, "*/")
		if !ok {
			return b.String()
		}
	}
}

// densityPx is n image pixels at a density in CSS px. Browsers work in single
// precision, which decides the whole pixels a script reads.
func densityPx(n, density float64) float64 {
	inverse := 1 / float32(density)
	return float64(float32(float32(n) * inverse))
}
