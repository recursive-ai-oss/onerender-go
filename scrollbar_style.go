package onerender

import (
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
)

// barLook is what the ::-webkit-scrollbar rules of an element make of its
// classic scroll bars: their thickness and the boxes that draw them. A box
// with a look has no arrow buttons (observed in browsers).
type barLook struct {
	// v is the width of the vertical bar, h the height of the horizontal one.
	v, h                      float64
	bar, track, thumb, corner *Style
}

// barWidths is the width of a box's vertical scroll bar and the height of its
// horizontal one.
func barWidths(st *Style, mode ScrollbarMode) (v, h float64) {
	if st.bars != nil && mode == ScrollbarsClassic {
		return st.bars.v, st.bars.h
	}
	t := barThickness(st, mode)
	return t, t
}

// hasBars reports whether either of a box's bars takes any room.
func hasBars(st *Style, mode ScrollbarMode) bool {
	v, h := barWidths(st, mode)
	return v > 0 || h > 0
}

// styledBars reports whether rules style the element's scroll bars, which
// keeps it from sharing a style with elements alike in everything else.
func (p *Page) styledBars(n onehtml.Node) bool {
	return p.opts.Scrollbars == ScrollbarsClassic && p.styles != nil && p.styles.PseudoStyle(n, "-webkit-scrollbar") != nil
}

// barLookOf returns the look the element's ::-webkit-scrollbar rules give its
// bars, or nil for the platform's. scrollbar-width and scrollbar-color, when
// set, take precedence over the rules.
func (p *Page) barLookOf(n onehtml.Node, width, color string) *barLook {
	if p.opts.Scrollbars != ScrollbarsClassic || p.styles == nil {
		return nil
	}
	if width != "" && width != "auto" || color != "" && color != "auto" {
		return nil
	}
	bar := p.styles.PseudoStyle(n, "-webkit-scrollbar")
	if bar == nil || !hasAuthorDecl(bar) {
		return nil
	}
	part := func(cs *onehtml.ComputedStyle) *Style {
		if cs == nil {
			return nil
		}
		st := ComputedFrom(cs, p.opts.DevicePixelRatio)
		applyZoom(st, float64(zoomOf(cs.Get("zoom"))), p.opts.DevicePixelRatio)
		return st
	}
	l := &barLook{
		bar:    part(bar),
		track:  part(p.styles.PseudoStyle(n, "-webkit-scrollbar-track")),
		thumb:  part(p.styles.PseudoStyle(n, "-webkit-scrollbar-thumb")),
		corner: part(p.styles.PseudoStyle(n, "-webkit-scrollbar-corner")),
	}
	if l.bar.Display == DisplayNone {
		return l
	}
	size := func(prop string, v Length) float64 {
		if strings.TrimSpace(bar.Get(prop)) == "auto" || v.Kind != LengthPx {
			return classicBarWidth
		}
		return math.Min(math.Max(v.Px, 0), maxBarWidth)
	}
	l.v, l.h = size("width", l.bar.Width), size("height", l.bar.Height)
	return l
}

// maxBarWidth bounds the thickness a page may give its bars.
const maxBarWidth = 1 << 20

// thumbLength is the length of a styled bar's thumb in a track of length n:
// the share of the content the scrollport shows, never shorter than the
// thumb's own borders.
func thumbLength(n, client, span, least float64) float64 {
	return math.Min(math.Max(math.Floor(n*client/span+0.5), least), n)
}

// paintStyledBars paints the bars of a box with a look, at (x, y).
func (q *painter) paintStyledBars(node NodeID, sd *scrollData, look *barLook, x, y, ox, oy float64) {
	l := q.l
	id := 0
	box := func(st *Style, r Rect) {
		if st == nil || !(r.W > 0 && r.H > 0) {
			return
		}
		rad := outerRadii(st, r.W, r.H)
		if st.BackgroundColor.A > 0 {
			q.fillBox(node, partScroll, id, r, rad, SolidPaint(st.BackgroundColor))
		}
		id++
		var sides [4]BorderSide
		for i := range sides {
			if w := borderUsed(st, Edge(i)); w > 0 && st.BorderStyle[i] != BorderNone && st.BorderStyle[i] != BorderHidden {
				sides[i] = BorderSide{Style: st.BorderStyle[i], Width: w, Color: st.BorderColor[i]}
			}
		}
		if sides != ([4]BorderSide{}) {
			l.SetNode(node)
			l.DrawBorder(q.uid(node, partScroll, id), r, rad, sides)
		}
		id++
	}
	bar := func(vertical bool, r Rect, client, span, off, lo, hi float64) {
		box(look.bar, r)
		box(look.track, r)
		if look.thumb == nil || span <= client {
			return
		}
		frac := 0.0
		if hi > lo {
			frac = math.Min(math.Max((off-lo)/(hi-lo), 0), 1)
		}
		if vertical {
			tl := thumbLength(r.H, client, span, borderUsed(look.thumb, EdgeTop)+borderUsed(look.thumb, EdgeBottom))
			box(look.thumb, q.snapRect(r.X, r.Y+math.Floor(frac*(r.H-tl)), r.W, tl))
		} else {
			tl := thumbLength(r.W, client, span, borderUsed(look.thumb, EdgeLeft)+borderUsed(look.thumb, EdgeRight))
			box(look.thumb, q.snapRect(r.X+math.Floor(frac*(r.W-tl)), r.Y, tl, r.H))
		}
	}
	if sd.bars.v && look.v > 0 {
		bar(true, q.snapRect(x+sd.barX(look.v), y+sd.cy, look.v, sd.ch), sd.ch, sd.sh, oy, sd.loY, sd.hiY)
	}
	if sd.bars.h && look.h > 0 {
		bar(false, q.snapRect(x+sd.cx, y+sd.cy+sd.ch, sd.cw, look.h), sd.cw, sd.sw, ox, sd.loX, sd.hiX)
	}
	if sd.bars.v && sd.bars.h {
		r := q.snapRect(x+sd.barX(look.v), y+sd.cy+sd.ch, look.v, look.h)
		box(look.bar, r)
		box(look.corner, r)
	}
}
