package onerender

import (
	"math"
	"sort"
	"unicode"
	"unicode/utf8"
)

// isDecoSpace reports whether r is a space for text-decoration-skip-spaces
// (CSS Text Decoration 4 section 3.5): a space separator, a tab, or one of the
// word separators of other scripts.
func isDecoSpace(r rune) bool {
	switch r {
	case ' ', '\t', 0x1361, 0x10100, 0x10101, 0x1039F, 0x1091F:
		return true
	}
	return r >= 0x80 && unicode.Is(unicode.Zs, r)
}

// glyphSpans calls fn for every glyph of the text fragment f with its extent
// along the line, relative to the fragment's start, and whether its character
// is a space. A run turned upright or combined is reported as ink.
func glyphSpans(f *Fragment, fn func(lo, hi float64, space bool)) {
	x := 0.0
	for _, r := range f.Runs {
		for i, a := range r.Advances {
			space := false
			if !r.upright && r.tcy == 0 && i < len(r.Clusters) {
				if c := r.Clusters[i]; c >= 0 && c < len(f.Text) {
					ch, _ := utf8.DecodeRuneInString(f.Text[c:])
					space = isDecoSpace(ch)
				}
			}
			fn(x, x+a, space)
			x += a
		}
	}
}

// maxSkipFragments bounds the fragments one container's ink extent looks at.
const maxSkipFragments = 100000

// skipKey names the container of a text-decoration-skip-spaces trim.
type skipKey struct{ p *Fragment }

// skipInk is the extent, relative to the container's start, between the first
// and the last thing that is not a space, and the letter-spacing the last
// glyph of the line carries.
type skipInk struct {
	lo, hi float64
	ok     bool
}

// inkExtent finds where the container p holds something other than spaces. The
// result is cached for the painter's life, so each line is scanned once.
func (q *painter) inkExtent(p *Fragment) skipInk {
	if r, ok := q.skipInk[skipKey{p}]; ok {
		return r
	}
	r := skipInk{lo: math.Inf(1), hi: math.Inf(-1)}
	type item struct {
		f  *Fragment
		ox float64
	}
	stack := []item{{p, 0}}
	for n := 0; len(stack) > 0 && n < maxSkipFragments; n++ {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range it.f.Children {
			x := it.ox + c.X
			switch {
			case c.Kind == FragInline:
				stack = append(stack, item{c, x})
			case c.Kind == FragText:
				glyphSpans(c, func(lo, hi float64, space bool) {
					if !space {
						r.lo, r.hi = math.Min(r.lo, x+lo), math.Max(r.hi, x+hi)
						r.ok = true
					}
				})
			default:
				r.lo, r.hi = math.Min(r.lo, x), math.Max(r.hi, x+c.W)
				r.ok = true
			}
		}
	}
	if q.skipInk == nil {
		q.skipInk = make(map[skipKey]skipInk)
	}
	q.skipInk[skipKey{p}] = r
	return r
}

// skipSpaces trims the stretch [lo, hi] of the decoration d on the text
// fragment of op to what text-decoration-skip-spaces leaves, and returns the
// gaps, in ascending order, that spaces cut out of it (CSS Text Decoration 4
// section 3.5). The start and end are those of the decorating box's piece of
// the line, or of the line itself for a block container.
func (q *painter) skipSpaces(op *paintOp, d decoRef, lo, hi float64) (nlo, nhi float64, gaps [][2]float64) {
	mode := d.spec.SkipSpaces
	if mode == SkipSpacesNone || d.box == nil || op.f.Box == nil || op.f.Box.Style.WritingMode.Vertical() || d.box.Style.WritingMode.Vertical() {
		return lo, hi, nil
	}
	// Find the container: the decorating box's stretch on this line, or the
	// line when the decoration came down through a block.
	var p *Fragment
	acc := 0.0
	first, last := true, true
	for cur, a, depth := op.f, op.f.parent, 0; a != nil && depth < 4096; cur, a, depth = a, a.parent, depth+1 {
		acc += cur.X
		if a.Kind == FragInline && a.Box == d.box {
			p = a
			first, last = !a.Resumed && !earlierPiece(a, d.box), !a.Continued
			if a.edgeOwn&edgeOwnSet != 0 {
				first, last = a.edgeOwn&edgeOwnStart != 0, a.edgeOwn&edgeOwnEnd != 0
			}
			break
		}
		if a.Kind == FragLine {
			p = a
			if h := a.parent; h != nil {
				for _, sib := range h.Children {
					if sib.Kind == FragLine && sib != a {
						if sib.Y < a.Y {
							first = false
						} else {
							last = false
						}
					}
				}
			}
			break
		}
	}
	if p == nil {
		return lo, hi, nil
	}
	sx := op.x - acc
	trimLeft, trimRight := mode == SkipSpacesAll, mode == SkipSpacesAll
	startSide, endSide := mode == SkipSpacesStartEnd || mode == SkipSpacesStart, mode == SkipSpacesStartEnd || mode == SkipSpacesEnd
	if d.box.Style.Direction == DirectionRTL {
		startSide, endSide = endSide, startSide
		first, last = last, first
	}
	// startSide now means the left end; first and last say whether this
	// stretch holds the left and right end of the box.
	trimLeft = trimLeft || startSide && first
	trimRight = trimRight || endSide && last
	if !trimLeft && !trimRight {
		return lo, hi, nil
	}
	ink := q.inkExtent(p)
	if !ink.ok {
		// Nothing but spaces: no part of the line is bare of them.
		return lo, lo, nil
	}
	nlo, nhi = lo, hi
	// Only the bare stretch is cut: a line that text-decoration-inset has
	// extended past the text keeps its extension.
	const eps = 1e-6
	if left := sx + ink.lo; trimLeft && left > op.x+eps {
		nlo = math.Max(nlo, left)
	}
	right := sx + ink.hi
	if mode == SkipSpacesAll && trimRight && right >= op.x+op.f.W-eps {
		// The letter-spacing after the last letter is blank too.
		right -= math.Max(0, op.f.Box.Style.LetterSpacing)
	}
	if trimRight && right < op.x+op.f.W-eps {
		nhi = math.Min(nhi, right)
	}
	if mode == SkipSpacesAll {
		// Every space inside the stretch is left bare as well.
		x0 := op.x
		glyphSpans(op.f, func(a, b float64, space bool) {
			if !space {
				return
			}
			a, b = x0+a, x0+b
			if n := len(gaps); n > 0 && a <= gaps[n-1][1]+1e-6 {
				gaps[n-1][1] = math.Max(gaps[n-1][1], b)
			} else if len(gaps) < maxInkSpans {
				gaps = append(gaps, [2]float64{a, b})
			}
		})
		sort.Slice(gaps, func(i, j int) bool { return gaps[i][0] < gaps[j][0] })
	}
	return nlo, nhi, gaps
}
