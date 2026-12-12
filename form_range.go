package onerender

import (
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
)

// The parts of a range input. Browsers build a slider from a container, a
// track and a thumb in a user-agent shadow tree, and authors style them
// through ::-webkit-slider-container, ::-webkit-slider-runnable-track and
// ::-webkit-slider-thumb. The page keeps the same three boxes as synthetic
// elements so that author rules lay them out like any other box.
//
// The part names for [Page.ControlPart], spelled as the pseudo-elements are.
const (
	// ControlPartSliderContainer is the box that holds a range's track.
	ControlPartSliderContainer = "-webkit-slider-container"
	// ControlPartSliderTrack is a range's track.
	ControlPartSliderTrack = "-webkit-slider-runnable-track"
	// ControlPartSliderThumb is a range's thumb.
	ControlPartSliderThumb = "-webkit-slider-thumb"
	// ControlPartFileButton is the button of a file input, and
	// ControlPartFileLabel the text beside it.
	ControlPartFileButton = "-webkit-file-upload-button"
	ControlPartFileLabel  = "file-selector-label"
	// ControlPartMeterBar is a meter's bar.
	ControlPartMeterBar = "-webkit-meter-bar"
	// ControlPartMeterOptimum is a meter's filled part when its value is in
	// the optimum region; ControlPartMeterSuboptimum and
	// ControlPartMeterEvenLess are the other two regions.
	ControlPartMeterOptimum    = "-webkit-meter-optimum-value"
	ControlPartMeterSuboptimum = "-webkit-meter-suboptimum-value"
	ControlPartMeterEvenLess   = "-webkit-meter-even-less-good-value"
)

// rangeFraction is where a range's value lies between its minimum and
// maximum (0 to 1).
func rangeFraction(t *Tree, id NodeID, c *ctl) float64 {
	min, max, _, _ := rangeBounds(t, id)
	v, ok := parseValidFloat(c.value)
	if !ok || max <= min {
		return 0
	}
	return clamp((v-min)/(max-min), 0, 1)
}

// syncRangeParts keeps the container, track and thumb of a range input and
// their styles. The thumb is shifted from the start of the track by the
// value's share of the room the track leaves it, with a relative offset so
// that a value change moves it without a new layout of the track.
func (p *Page) syncRangeParts(id NodeID, c *ctl) {
	t := p.tree
	parent := t.nodes[id].style
	n := p.DOMNode(id)
	// style reads the style of a part: the standard pseudo-element (::slider-
	// track, ::slider-thumb) wins when an author rule sets it, the prefixed
	// one otherwise (CSS Pseudo-Elements 4 section 4.5).
	style := func(name string) (*Style, string) {
		if n.Valid() && p.styles != nil {
			// The cascade hands over lengths as for zoom 1; a part is zoomed
			// with the slider it belongs to.
			zoomed := func(cs *onehtml.ComputedStyle) *Style {
				st := ComputedFrom(cs, p.opts.DevicePixelRatio)
				applyZoom(st, float64(zoomOf(cs.Get("zoom"))*parent.effZoom()), p.opts.DevicePixelRatio)
				return st
			}
			if std := p.styles.PseudoStyle(n, strings.TrimPrefix(strings.Replace(name, "runnable-", "", 1), "-webkit-")); std != nil && hasAuthorDecl(std) {
				return zoomed(std), std.Get("appearance")
			}
			if cs := p.styles.PseudoStyle(n, name); cs != nil {
				return zoomed(cs), cs.Get("appearance")
			}
		}
		return inheritedStyle(parent), "none"
	}
	// onehtml-go has no ::-webkit-slider-container, so the container takes
	// the user-agent look directly: a flex box filling the input.
	cst := inheritedStyle(parent)
	cst.Display, cst.BoxSizing = DisplayFlex, BoxSizingBorder
	cst.WritingMode, cst.TextOrientation = parent.WritingMode, parent.TextOrientation
	vert := parent.WritingMode.Vertical()
	if vert {
		// The slider runs along the inline axis, which is vertical here.
		cst.MinHeight = PxLength(0)
	} else {
		cst.MinWidth = PxLength(0)
		if p.datalistOf(id) != NoNode {
			// room for the tick marks of a slider with a datalist, even an
			// empty one (observed in browsers)
			cst.MinHeight = PxLength(float64(22 * parent.effZoom()))
		}
	}
	cst.Flex.Grow, cst.Flex.Basis = 1, PercentLength(0)
	tst, _ := style(ControlPartSliderTrack)
	hst, app := style(ControlPartSliderThumb)
	if tst.Display != DisplayNone {
		tst.Display = DisplayBlock
	}
	if hst.Display != DisplayNone {
		hst.Display = DisplayBlock
	}
	if app != "none" || !p.appearanceNone(id) {
		// A themed thumb has the platform's size whatever the author says;
		// the author's thumb size counts only when both the slider and the
		// thumb opt out of the platform look (observed in browsers).
		thumbW := 16.0
		if p.opts.FormTheme == FormThemeIOS {
			thumbW = 24 // Safari on iOS draws a pill
		}
		hst.Width, hst.Height = PxLength(float64(thumbW*parent.effZoom())), PxLength(float64(16*parent.effZoom()))
		hst.BoxSizing = BoxSizingBorder
	}
	hst.Position = PositionRelative
	hst.Inset[EdgeTop], hst.Inset[EdgeBottom] = Length{}, Length{}
	hst.Inset[EdgeLeft], hst.Inset[EdgeRight] = Length{}, Length{}
	if vert {
		// The value counts from the inline-start end: the top, the bottom for
		// right-to-left lines and sideways-lr, and the top again for both
		// together (CSS Writing Modes 4 section 3.1).
		reverse := (parent.Direction == DirectionRTL) != (parent.WritingMode.flow() == flowSLR)
		hst.Inset[EdgeTop] = thumbOffset(hst, rangeFraction(t, id, c), reverse, true)
	} else {
		hst.Inset[EdgeLeft] = thumbOffset(hst, rangeFraction(t, id, c), parent.Direction == DirectionRTL, false)
	}

	ensure := func(kid *NodeID, st *Style, parentNode NodeID) {
		if *kid == NoNode || !t.valid(*kid) {
			*kid = t.newElem("div", st)
			t.nodes[*kid].synth = true
			t.AppendChild(parentNode, *kid)
			return
		}
		t.SetStyle(*kid, st)
		if t.nodes[*kid].parent != parentNode {
			t.AppendChild(parentNode, *kid)
		}
	}
	var fst *Style
	if n.Valid() && p.styles != nil && !vert {
		if cs := p.styles.PseudoStyle(n, "slider-fill"); cs != nil && hasAuthorDecl(cs) {
			// ::slider-fill covers the track from its start to the middle of
			// the thumb (CSS Pseudo-Elements 4 section 4.5).
			fst = ComputedFrom(cs, p.opts.DevicePixelRatio)
			fst.Display, fst.Position = DisplayBlock, PositionAbsolute
			fst.Inset[EdgeTop], fst.Inset[EdgeBottom], fst.Inset[EdgeLeft] = PxLength(0), PxLength(0), PxLength(0)
			fst.Inset[EdgeRight] = Length{}
			fst.Width = Length{}
			if hst.Width.Kind == LengthPx {
				w, f := hst.Width.Px, rangeFraction(t, id, c)
				fst.Width = Length{Kind: LengthCalc, Px: w/2 - f*w, Pct: f * 100}
			} else {
				fst.Width = PercentLength(rangeFraction(t, id, c) * 100)
			}
			tst.Position = PositionRelative
		}
	}
	ensure(&c.kidRC, cst, id)
	ensure(&c.kidRT, tst, c.kidRC)
	if fst != nil {
		if c.kidRF == NoNode || !t.valid(c.kidRF) {
			c.kidRF = t.newElem("div", fst)
			t.nodes[c.kidRF].synth = true
			t.InsertBefore(c.kidRT, c.kidRF, t.nodes[c.kidRT].first)
		} else {
			t.SetStyle(c.kidRF, fst)
		}
	} else if c.kidRF != NoNode && t.valid(c.kidRF) {
		t.Remove(c.kidRF)
		t.Free(c.kidRF)
		c.kidRF = NoNode
	}
	ensure(&c.kidRTh, hst, c.kidRT)
}

// hasAuthorDecl reports whether an author rule sets a property of a
// pseudo-element's style.
func hasAuthorDecl(cs *onehtml.ComputedStyle) bool {
	for _, d := range cs.DeclaredProperties() {
		if src, ok := cs.Source(d); ok && src.Origin == onehtml.OriginAuthor {
			return true
		}
	}
	return false
}

// thumbOffset is the left offset of the thumb: the value's share of the
// track's width less the thumb's own width, negated in a right-to-left
// slider where the value counts from the right.
func thumbOffset(th *Style, frac float64, rtl, vert bool) Length {
	var px, pct float64
	size, edges := th.Width, [...]Edge{EdgeLeft, EdgeRight}
	if vert {
		size, edges = th.Height, [...]Edge{EdgeTop, EdgeBottom}
	}
	switch size.Kind {
	case LengthPx:
		px = size.Px
	case LengthPercent:
		pct = size.Pct
	case LengthCalc:
		if size.expr == nil {
			px, pct = size.Px, size.Pct
		}
	}
	bp := 0.0
	for _, i := range edges {
		bp += th.BorderWidth[i]
		if th.Padding[i].Kind == LengthPx {
			bp += th.Padding[i].Px
		}
	}
	if th.BoxSizing == BoxSizingContent {
		px += bp
	} else if pct == 0 && px < bp {
		px = bp // borders and padding are never squeezed out of the box
	}
	l := Length{Kind: LengthCalc, Px: -float64(frac * px), Pct: float64(frac * (100 - pct))}
	if rtl {
		l.Px, l.Pct = -l.Px, -l.Pct
	}
	return l
}

// ControlPart returns the border box, in page coordinates, of a part of a
// control's user-agent shadow tree, named as the pseudo-element is (for
// example "-webkit-slider-thumb"). It knows the parts of a range input
// (-webkit-slider-container, -webkit-slider-runnable-track and
// -webkit-slider-thumb) and of a meter (-webkit-meter-bar and one of
// -webkit-meter-optimum-value, -webkit-meter-suboptimum-value and
// -webkit-meter-even-less-good-value, the one its value falls in), of a file
// input (-webkit-file-upload-button and file-selector-label), of a colour
// input (-webkit-color-swatch-wrapper and -webkit-color-swatch), the picker
// indicator of a date or time input, and the indicator, decoration container,
// spin button and search cancel button of a text-like input with suggestions.
// ok is false for any other part or element.
func (p *Page) ControlPart(id NodeID, part string) (Rect, bool) {
	p.Layout()
	c := p.control(id)
	if c == nil {
		return Rect{}, false
	}
	switch c.kind {
	case ckRange:
		var kid NodeID
		switch part {
		case ControlPartSliderContainer:
			kid = c.kidRC
		case ControlPartSliderTrack:
			kid = c.kidRT
		case ControlPartSliderThumb:
			kid = c.kidRTh
		default:
			return Rect{}, false
		}
		if kid == NoNode {
			return Rect{}, false
		}
		return p.BoundingClientRect(kid)
	case ckFile:
		switch part {
		case ControlPartFileButton:
			if c.kidPH != NoNode {
				return p.BoundingClientRect(c.kidPH)
			}
		case ControlPartFileLabel:
			if fr := p.textFrags(c); len(fr) > 0 {
				r := fr[0].r
				for _, f := range fr[1:] {
					x0, y0 := math.Min(r.X, f.r.X), math.Min(r.Y, f.r.Y)
					x1, y1 := math.Max(r.X+r.W, f.r.X+f.r.W), math.Max(r.Y+r.H, f.r.Y+f.r.H)
					r = Rect{x0, y0, x1 - x0, y1 - y0}
				}
				return r, true
			}
		}
		return Rect{}, false
	case ckColor, ckText:
		return p.facePart(id, c, part)
	case ckMeter:
		r, ok := p.contentRect(id)
		if !ok {
			return Rect{}, false
		}
		// The bar is eight pixels thick across the control and runs along
		// its inline axis, which is vertical in a vertical writing mode.
		vert := p.tree.nodes[id].style != nil && p.tree.nodes[id].style.WritingMode.Vertical()
		bar := Rect{r.X, r.Y + meterBarOffset(r.H), r.W, meterBarThickness(r.H)}
		if r.H < 8 {
			bar = Rect{r.X, r.Y, r.W, r.H}
		}
		if vert {
			bar = Rect{r.X + meterBarOffset(r.W), r.Y, meterBarThickness(r.W), r.H}
			if r.W < 8 {
				bar = Rect{r.X, r.Y, r.W, r.H}
			}
		}
		if part == ControlPartMeterBar {
			return bar, true
		}
		region := meterRegion(p.tree, id)
		if part != region {
			return Rect{}, false
		}
		frac := meterFraction(p.tree, id)
		if vert {
			h := math.Floor(float64(math.Max(0, bar.H-2)*frac)*64) / 64
			y := bar.Y + 1
			// The value starts at the inline start: the top, or the bottom
			// for right-to-left lines and sideways-lr.
			if p.styleDirRTL(id) != (p.tree.nodes[id].style.WritingMode.flow() == flowSLR) {
				y = bar.Y + bar.H - 1 - h
			}
			return Rect{bar.X + 1, y, math.Max(0, bar.W-2), h}, true
		}
		w := math.Floor(float64(math.Max(0, bar.W-2)*frac)*64) / 64
		x := bar.X + 1
		if p.styleDirRTL(id) {
			x = bar.X + bar.W - 1 - w
		}
		return Rect{x, bar.Y + 1, w, math.Max(0, bar.H-2)}, true
	}
	return Rect{}, false
}

// meterBarThickness is how thick the native bar of a meter is across a content
// box of the given thickness: half of it, rounded, which is eight pixels in the
// usual sixteen pixel box (observed in browsers).
func meterBarThickness(across float64) float64 { return math.Floor(across/2 + 0.5) }

// meterBarOffset is the distance from the start of the content box to the bar
// that is centred in it, rounded half up.
func meterBarOffset(across float64) float64 {
	return math.Floor((across-meterBarThickness(across))/2 + 0.5)
}

// meterRegion names the part that shows a meter's value: the optimum, the
// suboptimum or the even less good region (HTML Standard section 4.10.14,
// "the meter element"; the regions follow where the optimum value lies
// against the low and high bounds).
func meterRegion(t *Tree, id NodeID) string {
	v, _, _, low, high, opt := meterValues(t, id)
	switch {
	case opt < low:
		if v <= low {
			return ControlPartMeterOptimum
		}
		if v <= high {
			return ControlPartMeterSuboptimum
		}
		return ControlPartMeterEvenLess
	case opt > high:
		if v >= high {
			return ControlPartMeterOptimum
		}
		if v >= low {
			return ControlPartMeterSuboptimum
		}
		return ControlPartMeterEvenLess
	}
	if v >= low && v <= high {
		return ControlPartMeterOptimum
	}
	return ControlPartMeterSuboptimum
}

// contentRect is the content box of an element in page coordinates.
func (p *Page) contentRect(id NodeID) (Rect, bool) {
	r, ok := p.BoundingClientRect(id)
	f := p.boxFragment(id)
	if !ok || f == nil {
		return Rect{}, false
	}
	return Rect{r.X + f.padL, r.Y + f.padT, f.contW, f.contH}, true
}
