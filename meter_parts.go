package onerender

import "math"

// meterBarStops and meterValueStops are the user-agent gradients of a meter bar and of its value
// in each region, as stops from the top of the bar to the bottom. A meter whose
// appearance is none keeps these parts (HTML Standard section 15.5.8); an
// author rule on ::-webkit-meter-bar or on the value of a region replaces the
// background with a colour.
var meterBarStops = [...]GradientStop{
	{0, rgb8(0xdd, 0xdd, 0xdd)}, {0.2, rgb8(0xee, 0xee, 0xee)}, {0.45, rgb8(0xcc, 0xcc, 0xcc)},
	{0.55, rgb8(0xcc, 0xcc, 0xcc)}, {1, rgb8(0xdd, 0xdd, 0xdd)},
}

func meterValueStops(region string) []GradientStop {
	var a, b, c Color // the ends, the light band and the body
	switch region {
	case ControlPartMeterSuboptimum:
		a, b, c = rgb8(0xff, 0xee, 0x77), rgb8(0xff, 0xff, 0xcc), rgb8(0xdd, 0xbb, 0x33)
	case ControlPartMeterEvenLess:
		a, b, c = rgb8(0xff, 0x77, 0x77), rgb8(0xff, 0xcc, 0xcc), rgb8(0xdd, 0x44, 0x44)
	default:
		a, b, c = rgb8(0xaa, 0xdd, 0x77), rgb8(0xcc, 0xee, 0xaa), rgb8(0x77, 0xaa, 0x33)
	}
	return []GradientStop{{0, a}, {0.2, b}, {0.45, c}, {0.55, c}, {1, a}}
}

// paintMeterParts paints the bar and the value of a meter that has no native
// look: the bar is half as thick as the content box and centred in it unless an
// author rule gives it a height, and the value fills the bar from the inline
// start by the meter's fraction. In a vertical writing mode the bar runs down
// the content box and the value starts at its top, or at its bottom in
// right-to-left text; the gradients still run from the top of each part to its
// bottom (observed in browsers).
func (q *painter) paintMeterParts(node NodeID, g *boxGeom, st *Style) {
	p := q.p
	cb := g.cb
	if !(cb.W > 0 && cb.H > 0) {
		return
	}
	vert := st.WritingMode.Vertical()
	var barSt, valSt *Style
	region := meterRegion(p.tree, node)
	if n := p.DOMNode(node); n.Valid() && p.styles != nil {
		if cs := p.styles.PseudoStyle(n, "slider-track"); cs != nil && hasAuthorDecl(cs) {
			barSt = ComputedFrom(cs, p.opts.DevicePixelRatio)
		}
		if cs := p.styles.PseudoStyle(n, "slider-fill"); cs != nil && hasAuthorDecl(cs) {
			valSt = ComputedFrom(cs, p.opts.DevicePixelRatio)
		}
	}
	// across is the bar's thickness axis: the content box's height, or its
	// width when the bar runs down.
	across := cb.H
	if vert {
		across = cb.W
	}
	th := meterBarThickness(across)
	if across < 8 {
		th = across
	}
	if barSt != nil {
		if t := barSt.Height; vert {
			t = barSt.Width
			if t.Kind == LengthPx && t.Px > 0 {
				th = math.Min(t.Px, across)
			}
		} else if t.Kind == LengthPx && t.Px > 0 {
			th = math.Min(t.Px, across)
		}
	}
	bar := Rect{cb.X, cb.Y + math.Floor((cb.H-th)/2+0.5), cb.W, th}
	if vert {
		bar = Rect{cb.X + math.Floor((cb.W-th)/2+0.5), cb.Y, th, cb.H}
	}
	l := q.l
	l.SetNode(node)
	paintOf := func(s *Style, stops []GradientStop, r Rect) (Paint, bool) {
		if s != nil && s.BackgroundColor.A > 0 {
			return SolidPaint(s.BackgroundColor), true
		}
		gp, err := l.AddGradient(Gradient{Kind: PaintLinear, From: [2]float64{r.X, r.Y}, To: [2]float64{r.X, r.Y + r.H}}, stops)
		return gp, err == nil
	}
	thin := math.Min(bar.W, bar.H)
	radii := func(s *Style) Radii {
		if s != nil && len(s.BorderRadius) > 0 && s.BorderRadius[0][0].Kind == LengthPx {
			return uniformRadii(math.Min(s.BorderRadius[0][0].Px, thin/2))
		}
		return Radii{}
	}
	if pt, ok := paintOf(barSt, meterBarStops[:], bar); ok {
		l.FillRoundedRect(q.uid(node, partControl, 70), bar, radii(barSt), pt)
	}
	frac := meterFraction(p.tree, node)
	if !(frac > 0) {
		return
	}
	d := q.dpr
	frac = math.Min(frac, 1)
	var val Rect
	if vert {
		y0, y1 := bar.Y, bar.Y+bar.H*frac
		if st.Direction == DirectionRTL {
			y0, y1 = bar.Y+bar.H-bar.H*frac, bar.Y+bar.H
		}
		y0, y1 = math.Round(y0*d)/d, math.Round(y1*d)/d
		val = Rect{bar.X, y0, bar.W, y1 - y0}
	} else {
		x0, x1 := bar.X, bar.X+bar.W*frac
		if st.Direction == DirectionRTL {
			x0, x1 = bar.X+bar.W-bar.W*frac, bar.X+bar.W
		}
		x0, x1 = math.Round(x0*d)/d, math.Round(x1*d)/d
		val = Rect{x0, bar.Y, x1 - x0, bar.H}
	}
	if !(val.W > 0 && val.H > 0) {
		return
	}
	if pt, ok := paintOf(valSt, meterValueStops(region), val); ok {
		l.FillRoundedRect(q.uid(node, partControl, 71), val, radii(valSt), pt)
	}
}
