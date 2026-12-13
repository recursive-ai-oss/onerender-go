package onerender

import (
	"math"

	"recursiveai.org/go/onefont"
)

// paintMarkerShape draws the shape of a list marker whose type is a symbol
// (disc, circle, square, disclosure-open, disclosure-closed). Text and image
// markers are ordinary content of the marker box and paint through it.
//
// The geometry is what browsers draw (observed in browsers, 16 to 120 px):
// with the rounded ascent A of the marker's font, the shape is (2A/3+1)/2 px
// wide and its top is A/2 above the first baseline, in whole device pixels.
// An outside marker's shape starts 2A/3+7 px before the content edge of the
// item; an inside marker's shape starts at the start edge of its box, which
// reserves the shape plus one em and one px.
func (q *painter) paintMarkerShape(f *Fragment, x, y float64) {
	t := q.p.tree
	if f.parent == nil {
		return
	}
	// The default summary of a details element has no ::marker node: its
	// marker box says what it is.
	if !f.Box.cd().summaryMarker {
		owner, which := t.PseudoOf(f.Node)
		if which != PseudoMarker || f.Node != t.PseudoNode(owner, PseudoMarker) {
			return
		}
	}
	item := f.parent
	if item.Box == nil || len(f.Children) > 0 {
		return
	}
	ist := item.Box.Style
	typ := ist.ListStyleType
	if !isSymbolStyle(typ) || f.Box.Style.Display == DisplayNone {
		return
	}
	if c := trimSpace(f.Box.Style.Content); c != "" && c != "normal" {
		return
	}
	mst := f.Box.Style
	ms := q.p.fonts.resolve(mst).metrics(mst.FontSize)
	a := int(ms.ascent)
	d := symbolShapeSize(ms.ascent)
	if d <= 0 {
		return
	}
	outside := ist.ListStylePosition == ListStylePositionOutside && (ist.Display == DisplayListItem || ist.InlineBlockItem)
	reach := float64(2*a/3 + 7)

	// The first baseline of the item, in the item's own coordinates.
	itemY := y - f.Y
	base, ok := firstLineBaseline(item, f)
	if ist.Display == DisplayInlineListItem {
		// An inline list item's marker is an inline-block with no lines of
		// its own: its bottom margin edge sits on the baseline of the line
		// it is in (CSS 2.2 section 10.8.1).
		base, ok = f.Y+f.H, true
	}
	if !ok {
		lh := lineHeightOf(ist, ms)
		up, _ := leadingAD(ms, lh)
		base = item.padT + up
	}
	var left float64
	switch {
	case outside && ist.Direction == DirectionRTL:
		left = x + reach - d
	case outside:
		left = x + f.W - reach
	case ist.Direction == DirectionRTL:
		left = x + f.W - d
	default:
		left = x
	}
	top := itemY + base - float64(a/2)
	r := Rect{X: q.snap(left), Y: q.snap(top), W: d, H: d}
	col := f.Box.Style.Color
	if f.Box.Style.HasTextFill {
		col = f.Box.Style.TextFill
	}
	p := SolidPaint(col)
	node := f.Node
	q.l.SetNode(node)
	switch typ {
	case "disc":
		q.l.FillRoundedRect(q.uid(node, partMarker, 0), r, Radii{d / 2, d / 2, d / 2, d / 2, d / 2, d / 2, d / 2, d / 2}, p)
	case "square":
		q.l.FillRect(q.uid(node, partMarker, 0), r, p)
	case "circle":
		// A one px ring centred on the shape's edge.
		o := Rect{X: r.X - 0.75, Y: r.Y - 0.75, W: d + 1.5, H: d + 1.5}
		h := o.W / 2
		s := BorderSide{Style: BorderSolid, Width: 1, Color: col}
		q.l.DrawBorder(q.uid(node, partMarker, 0), o, Radii{h, h, h, h, h, h, h, h}, [4]BorderSide{s, s, s, s})
	default:
		// Browsers draw the disclosure triangles twice the size of the other
		// symbols, an equilateral triangle whose base is that size, centred on
		// the shape's box. Closed points along the inline direction, open along
		// the block direction (CSS Counter Styles 3 section 6.3).
		o := orientOf(ist)
		var dir [2]float64
		vertical := o&(orientVLR|orientVRL) != 0
		rtl := o&orientRTL != 0
		switch {
		case typ == "disclosure-open" && o&orientVLR != 0:
			dir = [2]float64{1, 0}
		case typ == "disclosure-open" && o&orientVRL != 0:
			dir = [2]float64{-1, 0}
		case typ == "disclosure-open":
			dir = [2]float64{0, 1}
		case vertical && rtl:
			dir = [2]float64{0, -1}
		case vertical:
			dir = [2]float64{0, 1}
		case rtl:
			dir = [2]float64{-1, 0}
		default:
			dir = [2]float64{1, 0}
		}
		base := 2 * d
		hgt := base * 0.8660254
		cx, cy := r.X+d/2, r.Y+d/2-1
		if vertical {
			// Along a vertical line the triangle starts at the edge its box
			// starts at: the top, or the bottom when the line runs upward;
			// an outside one hangs before the item's content edge by the same
			// reach as in a horizontal line (observed in browsers).
			ext := math.Abs(dir[1])*hgt + math.Abs(dir[0])*base
			across := math.Abs(dir[1])*base + math.Abs(dir[0])*hgt
			centre := x + f.W/2
			if outside {
				centre = x - f.X + item.W/2
			}
			// The shape sits in a box a base wide across the line; a triangle
			// that points across the line leans its base on the box edge it
			// points away from.
			boxL, boxR := centre-1.05*d, centre+0.95*d
			switch {
			case dir[0] < 0:
				cx = boxR - across/2
			case dir[0] > 0:
				cx = boxL + across/2
			default:
				cx = (boxL + boxR) / 2
			}
			switch {
			case outside && rtl:
				cy = q.snap(y+reach-d) + d/2
			case outside:
				cy = q.snap(y+f.H-reach) + d/2
			case rtl:
				cy = q.snap(y+f.H) - ext/2
			default:
				cy = q.snap(y) + ext/2
			}
			if !outside && dir[1] != 0 {
				if rtl {
					cy -= 0.5
				} else {
					cy += 0.5
				}
			}
		}
		if !outside && !vertical {
			// An inside triangle starts at the edge its box starts at.
			bw := math.Abs(dir[0])*hgt + math.Abs(dir[1])*base
			if rtl {
				cx = q.snap(x+f.W) - bw/2
			} else {
				cx = q.snap(x) + bw/2
			}
		}
		if !vertical {
			// Browsers size the triangle from the font, not the bullet: a base of
			// 0.655 em and a depth of 0.573 em, anchored at the edge the bullet
			// box starts at, with the same top as the bullet (observed in browsers).
			nb, nh := 0.655*mst.FontSize, 0.573*mst.FontSize
			along, across := nh, nb // extents along x and y
			oldAlong, oldAcross := hgt, base
			if dir[1] != 0 {
				along, across = nb, nh
				oldAlong, oldAcross = base, hgt
			}
			left, right := cx-oldAlong/2, cx+oldAlong/2
			if outside {
				left = r.X - d/2
				right = left + 2*d
			}
			if rtl {
				cx = right - along/2
			} else {
				cx = left + along/2
			}
			cy = cy - oldAcross/2 + across/2
			base, hgt = nb, nh
		}
		// The base corners lie across the pointing direction, the apex ahead.
		px, py := -dir[1], dir[0]
		var b PathBuilder
		b.MoveTo(cx-dir[0]*hgt/2+px*base/2, cy-dir[1]*hgt/2+py*base/2)
		b.LineTo(cx+dir[0]*hgt/2, cy+dir[1]*hgt/2)
		b.LineTo(cx-dir[0]*hgt/2-px*base/2, cy-dir[1]*hgt/2-py*base/2)
		b.Close()
		q.l.FillPath(q.uid(node, partMarker, 0), b.P, FillNonZero, p)
	}
}

// firstLineBaseline returns the first baseline inside an item fragment, below
// its border-box top, skipping the marker. ok is false when the item has no
// line box (an empty item). The walk is iterative and visits a bounded number
// of fragments.
func firstLineBaseline(item, skip *Fragment) (float64, bool) {
	type frame struct {
		f   *Fragment
		off float64
	}
	stack := []frame{{item, 0}}
	for visited := 0; len(stack) > 0 && visited < 4096; visited++ {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		if c == skip {
			continue
		}
		if c.Kind == FragLine {
			// A line with no height is what an empty inline box leaves; the
			// marker then sits as it does in an item with no line at all.
			if c.H <= 0 {
				continue
			}
			return fr.off + c.baseline, true
		}
		// The columns of a multi-column item hold its lines.
		if c != item && c.Kind != FragColumn && (c.Kind != FragBox || c.Box == nil || c.Box.Style.Position != PositionStatic || c.Box.Style.Float != FloatNone) {
			continue
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			k := c.Children[i]
			stack = append(stack, frame{k, fr.off + k.Y})
		}
	}
	return 0, false
}

// paintColumnRules draws the rules between the columns of a multi-column
// container (CSS Multi-column 1 section 4.1). A rule sits in the middle of
// the gap between two adjacent columns of one row of columns and is as tall
// as the columns; no rule is drawn beside an empty column. The rule is
// painted like a border on the container, above its background and below its
// content.
func (q *painter) paintColumnRules(f *Fragment, ox, oy float64) {
	st := f.Box.Style
	if st.ColumnRuleStyle == BorderNone || st.ColumnRuleStyle == BorderHidden || !(st.ColumnRuleWidth > 0) {
		return
	}
	w := math.Max(math.Floor(float64(st.ColumnRuleWidth*q.dpr)), 1) / q.dpr
	// With a definite height the last row of columns reaches the bottom of
	// the content box (observed in browsers), however far balancing filled.
	last := 0.0
	for _, c := range f.Children {
		if c.Kind == FragColumn {
			last = math.Max(last, c.Y+c.H)
		}
	}
	var prev *Fragment
	n := 0
	for _, c := range f.Children {
		if c.Kind != FragColumn {
			continue
		}
		if prev != nil && prev.Y == c.Y && len(prev.Children) > 0 && len(c.Children) > 0 && n < 4096 {
			lo, hi := prev, c
			if lo.X > hi.X {
				lo, hi = hi, lo
			}
			mid := ox + (lo.X+lo.W+hi.X)/2
			h := c.H
			if f.contHDef && c.Y+c.H == last {
				h = math.Max(h, f.padT+f.contH-c.Y)
			}
			r := q.snapRect(mid-w/2, oy+c.Y, w, h)
			r.W = w
			q.l.SetNode(f.Node)
			col := st.ColumnRuleColor
			if st.ColumnRuleStyle == BorderSolid {
				q.l.FillRect(q.uid(f.Node, partColumnRule, n), r, SolidPaint(col))
			} else {
				// Rules follow the collapsing border model, where inset draws
				// as ridge and outset as groove (CSS Multi-column 1 section 4.2).
				style := st.ColumnRuleStyle
				switch style {
				case BorderInset:
					style = BorderRidge
				case BorderOutset:
					style = BorderGroove
				}
				side := BorderSide{Style: style, Width: w, Color: col}
				q.l.DrawBorder(q.uid(f.Node, partColumnRule, n), r, Radii{}, [4]BorderSide{{}, {}, {}, side})
			}
			n++
		}
		prev = c
	}
}

// appendGlyphPath adds a glyph outline, scaled by k and moved to the pen
// position (x, y) on the baseline; font units run up, the page runs down.
func appendGlyphPath(pb *PathBuilder, p onefont.Path, x, y, k float64) {
	pt := func(q onefont.Point) (float64, float64) {
		return x + float64(q.X)*k, y - float64(q.Y)*k
	}
	for _, s := range p.Segments {
		switch s.Kind {
		case onefont.PathMove:
			px, py := pt(s.Pts[0])
			pb.MoveTo(px, py)
		case onefont.PathLine:
			px, py := pt(s.Pts[0])
			pb.LineTo(px, py)
		case onefont.PathQuad:
			cx, cy := pt(s.Pts[0])
			px, py := pt(s.Pts[1])
			pb.QuadTo(cx, cy, px, py)
		case onefont.PathCubic:
			c1x, c1y := pt(s.Pts[0])
			c2x, c2y := pt(s.Pts[1])
			px, py := pt(s.Pts[2])
			pb.CubicTo(c1x, c1y, c2x, c2y, px, py)
		case onefont.PathClose:
			pb.Close()
		}
	}
}

func onefontGlyph(g uint16) onefont.GlyphID { return onefont.GlyphID(g) }
