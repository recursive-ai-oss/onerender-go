package onerender

import (
	"math"

	"recursiveai.org/go/onehtml"
)

// FormTheme chooses how controls the author did not style look. The default
// is the desktop look of Chrome; the phone themes follow the browser of that
// phone, for a host that shows the page on one.
type FormTheme uint8

const (
	// FormThemeDesktop is Chrome's look on a computer (the zero value).
	FormThemeDesktop FormTheme = iota
	// FormThemeAndroid follows Chrome for Android: check boxes and radio
	// buttons are 16 px, a mixed check box is an outlined box with a grey bar,
	// and date and time inputs are plain-text fields (10 em wide, 15 em for
	// datetime-local, one line and 2 px high) with a chevron two device pixels
	// thick, as a drop-down's is. They have no editable fields: a tap, or Enter,
	// Space or Alt+Down, asks the host's picker ([Page.SetDateTimePicker]), or
	// opens the page's own popup when the host has none. Every other control
	// looks as on a desktop. Author styles and appearance: none win over the
	// theme.
	FormThemeAndroid
	// FormThemeIOS follows Safari on iOS, at 11 px text: text fields with a
	// half-pixel light border and 6 px corners, grey pills for buttons,
	// drop-downs and search fields, a blue submit button, 16 px blue check
	// boxes and radio buttons with a white mark, a slider with a 24 by 16 white
	// pill thumb, and progress and meter bars with rounded ends. Date and time
	// inputs are pills showing the value as Safari writes it, as wide as the
	// widest text of their kind; a password field shows black circles; a colour
	// input is a rainbow ring round a disc; focus is a 3 px ring in half-strength
	// blue (none on a slider or a colour input); and the dark scheme is painted
	// on black unless the host names a Canvas system colour. A search field
	// starts with a magnifying glass, a drop-down ends in up and down chevrons,
	// and the button of a file input is a pill too. A text area has no resize
	// handle. Author styles and appearance: none win over the theme.
	// Safari's line heights also need [Fonts.SetRoundLineMetricsUp].
	FormThemeIOS
)

// androidSheet is the user-origin sheet of [FormThemeAndroid].
const androidSheet = `
:root input[type=checkbox],
:root input[type=radio] { inline-size: 16px; block-size: 16px; }
:root input[type=date],
:root input[type=time],
:root input[type=datetime-local],
:root input[type=month],
:root input[type=week] {
  box-sizing: content-box; padding: 1px 2px; border: 1px solid light-dark(#767676, #858585); border-radius: 2px;
  background-color: light-dark(#fff, #3b3b3b); color: light-dark(#000, #fff); text-indent: 2px;
}
:root input[type=date]:disabled,
:root input[type=time]:disabled,
:root input[type=datetime-local]:disabled,
:root input[type=month]:disabled,
:root input[type=week]:disabled { color: #808080; }
`

// iosSheet is the user-origin sheet of [FormThemeIOS]; the marks, the slider
// and the bars are painted by the control faces. Sizes follow the font of the
// control (11px unless the page says otherwise); a text field's line is the
// stand-in font's ascent, descent and line gap each rounded up, which is what
// WebKit on iOS makes of them.
const iosSheet = `
:root input,
:root textarea,
:root select,
:root button { font: 11px system-ui; letter-spacing: .03em; }
:root input:not([type]),
:root input[type=text],
:root input[type=password],
:root input[type=email],
:root input[type=number],
:root input[type=url],
:root input[type=tel],
:root textarea {
  box-sizing: border-box; border: 0.5px solid light-dark(#e7e7e8, #2a2a2c); border-radius: 6px;
  padding-block: round(down, .25em, 1px); padding-inline: round(down, .5em, 1px);
  background-color: light-dark(#fff, #000); color: light-dark(#000, #fff);
}
:root input:not([type]),
:root input[type=text],
:root input[type=password],
:root input[type=email],
:root input[type=number],
:root input[type=url],
:root input[type=tel] { block-size: calc(round(up, .905em, 1px) + round(up, .212em, 1px) + round(up, .033em, 1px) + 2 * round(down, .25em, 1px) + 2px); }
:root textarea { resize: none; }
:root input:not([type]):disabled,
:root input[type=text]:disabled,
:root input[type=password]:disabled,
:root input[type=email]:disabled,
:root input[type=number]:disabled,
:root input[type=url]:disabled,
:root input[type=tel]:disabled,
:root textarea:disabled { color: light-dark(rgb(60 60 67 / .3), rgb(235 235 245 / .3)); }
:root input::placeholder,
:root textarea::placeholder { color: #a9a9a9; }
:root input[type=search] {
  box-sizing: border-box; block-size: calc(20em / 11); border: 1px solid transparent; border-radius: 999px; padding-inline: calc(19em / 11) calc(5em / 11);
  background-color: light-dark(#eeeeef, #1c1c1e); color: light-dark(#000, #fff);
}
:root button,
:root input[type=button],
:root input[type=reset],
:root input[type=submit],
:root select {
  box-sizing: border-box; block-size: calc(20em / 11); border: 1px solid transparent; border-radius: 999px;
  padding-block: 0; padding-inline: 1em; background-color: light-dark(#e9e9ea, #262629); color: light-dark(#000, #fff);
}
:root select { block-size: round(down, calc(20em / 11), 1px); padding-inline: calc(5em / 11) calc(19em / 11); }
:root input[type=date],
:root input[type=time],
:root input[type=datetime-local],
:root input[type=month],
:root input[type=week] {
  box-sizing: border-box; block-size: calc(round(down, calc(20em / 11), 1px) + 2px); border: 1px solid transparent; border-radius: 999px; padding-inline: calc(.5em + 1px);
  background-color: light-dark(#e9e9ea, #262629); color: light-dark(#000, #fff); font-family: system-ui;
}
:root input[type=submit] { background-color: light-dark(#0088ff, #0091ff); color: #fff; }
:root button:disabled,
:root input[type=button]:disabled,
:root input[type=reset]:disabled,
:root input[type=submit]:disabled,
:root select:disabled,
:root input[type=date]:disabled,
:root input[type=time]:disabled,
:root input[type=datetime-local]:disabled,
:root input[type=month]:disabled,
:root input[type=week]:disabled {
  background-color: light-dark(#f6f6f7, #0f0f10);
}
:root input[type=checkbox],
:root input[type=radio] { inline-size: 16px; block-size: 16px; margin: 3px 3px 3px 2px; }
:root input[type=range]::-webkit-slider-thumb { inline-size: 24px; block-size: 16px; }
:root input[type=color] { inline-size: 28px; block-size: 28px; padding: 0; border: 0; margin: 0; vertical-align: -5px; }
:root input:focus-visible,
:root textarea:focus-visible,
:root select:focus-visible,
:root button:focus-visible {
  outline: 3px solid light-dark(rgb(0 136 255 / .5), rgb(0 145 255 / .5)); outline-offset: 0;
}
:root input[type=range]:focus-visible,
:root input[type=color]:focus-visible { outline: none; }
:root progress { inline-size: 10em; block-size: 1em; }
:root meter { inline-size: 5em; block-size: 1em; }
`

// formThemeSheet returns the style sheet of a theme, empty for the desktop.
func formThemeSheet(t FormTheme) string {
	switch t {
	case FormThemeAndroid:
		return androidSheet
	case FormThemeIOS:
		return iosSheet
	}
	return ""
}

// iosBlue is the accent of the iOS look, in the light and dark schemes.
func (c *faceCtx) iosBlue() Color {
	if c.dark {
		return rgb8(0, 145, 255)
	}
	return rgb8(0, 136, 255)
}

// iosTrack is the colour of the empty track of a slider or progress bar.
func (c *faceCtx) iosTrack() Color {
	if c.dark {
		return rgb8(43, 43, 46)
	}
	return rgb8(228, 228, 229)
}

// withAlpha scales the opacity of a colour.
func withAlpha(col Color, a float64) Color {
	col.A *= float32(a)
	return col
}

// iosCheckbox paints a check box or radio button as Safari on iOS: a 1.5 px
// ring when off, the blue accent with a white tick, bar or dot when on; a
// disabled one at half strength.
func (c *faceCtx) iosCheckbox(ctl *ctl, bb Rect, radio bool) {
	size := math.Min(bb.W, bb.H)
	r := Rect{bb.X + (bb.W-size)/2, bb.Y + (bb.H-size)/2, size, size}
	k := size / 16
	strength := 1.0
	if c.off {
		strength = 0.5
	}
	rad := 3 * k
	if radio {
		rad = size / 2
	}
	on := ctl.checked || ctl.indet && !radio
	if !on {
		ring := rgb8(138, 138, 142)
		if c.dark {
			ring = rgb8(141, 141, 147)
		}
		c.ring(r, rad, 1.5*k, withAlpha(ring, strength))
		return
	}
	c.rrect(r, rad, withAlpha(c.iosBlue(), strength))
	white := withAlpha(rgb8(255, 255, 255), strength)
	pt := func(x, y float64) [2]float64 { return [2]float64{r.X + x*k, r.Y + y*k} }
	switch {
	case radio:
		c.rrect(Rect{r.X + 5*k, r.Y + 5*k, 6 * k, 6 * k}, 3*k, white)
	case ctl.indet:
		c.rrect(Rect{r.X + 4*k, r.Y + 7*k, 8 * k, 2 * k}, k, white)
	default:
		c.stroke([][2]float64{pt(4, 8.4), pt(7, 11.4), pt(12, 4.8)}, 2*k, white)
	}
}

// iosRange paints a slider as Safari on iOS: a 4 px track, blue up to the
// thumb, and a white pill for the thumb.
func (c *faceCtx) iosRange(bb Rect) {
	cy := bb.Y + bb.H/2
	tr := Rect{bb.X + 1, cy - 2, bb.W - 2, 4}
	th, ok := c.partRel(ControlPartSliderThumb, bb)
	if !ok {
		th = Rect{bb.X, cy - 8, 24, 16}
	}
	fill := c.iosBlue()
	if c.off {
		fill = withAlpha(fill, 0.5)
	}
	c.rrect(tr, 2, c.iosTrack())
	cx := th.X + th.W/2
	if c.st.Direction == DirectionRTL {
		c.rrect(Rect{cx, tr.Y, tr.X + tr.W - cx, tr.H}, 2, fill)
	} else {
		c.rrect(Rect{tr.X, tr.Y, cx - tr.X, tr.H}, 2, fill)
	}
	edge := rgb8(224, 224, 224)
	face := rgb8(255, 255, 255)
	if c.dark {
		edge = rgb8(60, 60, 64)
	}
	c.rrect(th, th.H/2, edge)
	c.rrect(Rect{th.X + 0.5, th.Y + 0.5, th.W - 1, th.H - 1}, th.H/2-0.5, face)
}

// iosBar paints the bar of a progress or meter: h high, one pixel in from each
// end, with rounded ends; value is the part filled, in fill.
func (c *faceCtx) iosBar(bb Rect, h, value float64, fill Color) {
	c.iosBarSpan(bb, h, 0, value, fill)
}

// iosBarSpan is iosBar filling the part of the track that starts at the
// fraction from and is span of it long (in the reading direction).
func (c *faceCtx) iosBarSpan(bb Rect, h, from, span float64, fill Color) {
	bar := Rect{bb.X + 1, bb.Y + (bb.H-h)/2, bb.W - 2, h}
	c.rrect(bar, h/2, c.iosTrack())
	w := bar.W * math.Max(0, math.Min(1-from, span))
	if w <= 0 {
		return
	}
	x := bar.X + bar.W*from
	if c.st.Direction == DirectionRTL {
		x = bar.X + bar.W - bar.W*from - w
	}
	q := c.q
	q.l.SetNode(c.node)
	if q.l.PushClipRoundedRect(q.uid(c.node, partControl, c.idx), bar, uniformRadii(h/2)) == nil {
		c.idx++
		c.rrect(Rect{x, bar.Y, w, h}, 0, fill)
		q.l.PopClip()
	}
}

func (c *faceCtx) iosProgress(bb Rect) {
	frac := progressFraction(c.q.p.tree, c.node)
	if frac < 0 {
		// An indeterminate bar is a quarter of the track, a quarter of the
		// way in.
		c.iosBarSpan(bb, 8, 0.25, 0.25, c.iosBlue())
		return
	}
	c.iosBar(bb, 8, frac, c.iosBlue())
}

func (c *faceCtx) iosMeter(bb Rect) {
	col := rgb8(52, 199, 89)
	switch meterRegion(c.q.p.tree, c.node) {
	case ControlPartMeterSuboptimum:
		col = rgb8(255, 204, 0)
	case ControlPartMeterEvenLess:
		col = rgb8(255, 56, 60)
	}
	if c.dark {
		switch meterRegion(c.q.p.tree, c.node) {
		case ControlPartMeterSuboptimum:
			col = rgb8(255, 214, 10)
		case ControlPartMeterEvenLess:
			col = rgb8(255, 69, 58)
		default:
			col = rgb8(48, 209, 88)
		}
	}
	c.iosBar(bb, 14, meterFraction(c.q.p.tree, c.node), col)
}

// iosCanvas is the page canvas the colour input's disc is set in.
func (c *faceCtx) iosCanvas() Color {
	if c.dark {
		return rgb8(0, 0, 0)
	}
	return rgb8(255, 255, 255)
}

// iosColor paints a colour input as Safari on iOS: a rainbow ring 3 px thick,
// 2 px of the page's canvas, then a disc of the chosen colour; disabled at 40%
// strength.
func (c *faceCtx) iosColor(ctl *ctl, bb Rect) {
	size := math.Min(bb.W, bb.H)
	r := Rect{bb.X + (bb.W-size)/2, bb.Y + (bb.H-size)/2, size, size}
	k := size / 28
	strength := 1.0
	if c.off {
		strength = 0.4
	}
	var stops []GradientStop
	for i, h := range [...]uint32{0xff3b30, 0xff9500, 0xffcc00, 0x34c759, 0x00c7be, 0x007aff, 0xaf52de, 0xff3b30} {
		col := rgb8(int(h>>16&255), int(h>>8&255), int(h&255))
		stops = append(stops, GradientStop{Offset: float64(i) / 7, Color: withAlpha(col, strength)})
	}
	c.q.l.SetNode(c.node)
	if paint, err := c.q.l.AddGradient(Gradient{Kind: PaintConic, From: [2]float64{r.X + r.W/2, r.Y + r.H/2}}, stops); err == nil {
		c.q.l.FillRoundedRect(c.q.uid(c.node, partControl, c.idx), r, uniformRadii(r.W/2), paint)
		c.idx++
	}
	inner := func(inset float64) Rect {
		return Rect{r.X + inset*k, r.Y + inset*k, r.W - 2*inset*k, r.H - 2*inset*k}
	}
	c.rrect(inner(3), 11*k, c.iosCanvas())
	c.swatch(ctl, inner(5), true)
}

// androidMixedCheckbox paints a mixed check box as Chrome for Android: an
// outlined box with a grey bar.
func (c *faceCtx) androidMixedCheckbox(bb Rect) {
	size := math.Min(bb.W, bb.H)
	r := Rect{bb.X + (bb.W-size)/2, bb.Y + (bb.H-size)/2, size, size}
	k := size / 16
	grey := rgb8(118, 118, 118)
	face := rgb8(255, 255, 255)
	if c.off {
		grey, face = rgb8(209, 209, 209), rgb8(248, 248, 248)
	}
	if c.dark || c.forced {
		face, _ = c.fieldColors()
	}
	c.rrect(r, 2*k, grey)
	c.rrect(Rect{r.X + k, r.Y + k, r.W - 2*k, r.H - 2*k}, math.Max(0, k), face)
	c.rrect(Rect{r.X + 4*k, r.Y + 7*k, 8 * k, 2 * k}, 0, grey)
}

// themed is the theme the page paints its controls in.
func (c *faceCtx) themed() FormTheme { return c.q.p.opts.FormTheme }

// themedFace reports whether the theme replaces the native face of the
// control element n with a look of its own, drawn from its style. An author's
// own background or border still wins: the theme's declarations are the
// user agent's, and a face an author turned native off stays off.
func themedFace(t FormTheme, n onehtml.Node) bool {
	if t == FormThemeAndroid && n.Name() == "input" {
		// Only the date and time inputs are painted from the theme's style
		// sheet; the other controls look as on a desktop.
		a, _ := n.Attribute("type")
		switch asciiLower(trimSpace(a.Value())) {
		case "date", "time", "datetime-local", "month", "week":
			return true
		}
		return false
	}
	if t != FormThemeIOS {
		return false
	}
	switch n.Name() {
	case "textarea", "select", "button":
		return true
	case "input":
		a, _ := n.Attribute("type")
		switch asciiLower(trimSpace(a.Value())) {
		case "checkbox", "radio", "range", "color", "file", "image", "hidden":
			return false
		}
		return true
	}
	return false
}

// chevronColor is the colour of the arrow of a drop-down.
func (c *faceCtx) chevronColor() Color {
	col := rgb8(16, 16, 16)
	if c.off {
		col = rgb8(165, 165, 165)
	}
	if c.forced {
		col = c.sys("fieldtext")
		if c.off {
			col = c.sys("graytext")
		}
	} else if c.dark {
		col = rgb8(0xeb, 0xeb, 0xeb)
		if c.off {
			col = rgba8(0xeb, 0xeb, 0xeb, 0.4)
		}
	}
	return col
}

// chevron paints the arrow at the inline-end edge of a drop-down, a stroke w
// thick (Chrome for Android draws it two device pixels thick).
func (c *faceCtx) chevron(bb Rect, col Color, w float64) {
	r := bb.X + bb.W
	cy := bb.Y + bb.H/2
	if c.st.Direction == DirectionRTL {
		// The arrow sits at the inline-end edge, which is the left one.
		l := bb.X
		c.stroke([][2]float64{{l + 12.68, cy - 2.82}, {l + 9, cy + 1.6}, {l + 5, cy - 3.2}}, w, col)
		return
	}
	c.stroke([][2]float64{{r - 12.68, cy - 2.82}, {r - 9, cy + 1.6}, {r - 5, cy - 3.2}}, w, col)
}

// iosInk is the colour of the glyphs Safari on iOS draws inside a pill: the
// text colour, faded when the control is disabled.
func (c *faceCtx) iosInk() Color {
	col := c.st.Color
	if c.off {
		col = withAlpha(col, 0.3)
	}
	return col
}

// iosChevrons paints the up and down chevrons at the end of a drop-down.
func (c *faceCtx) iosChevrons(bb Rect) {
	cx := bb.X + bb.W - 10
	if c.st.Direction == DirectionRTL {
		cx = bb.X + 10
	}
	cy := bb.Y + bb.H/2
	col := c.iosInk()
	c.stroke([][2]float64{{cx - 3, cy - 1.5}, {cx, cy - 4.5}, {cx + 3, cy - 1.5}}, 1.5, col)
	c.stroke([][2]float64{{cx - 3, cy + 1.5}, {cx, cy + 4.5}, {cx + 3, cy + 1.5}}, 1.5, col)
}

// iosDots paints the three dots a multiple select shows at its end in place
// of the chevrons; they grow with the font like the chevrons do.
func (c *faceCtx) iosDots(bb Rect) {
	k := c.st.FontSize / 11
	cx := bb.X + bb.W - 10*k
	if c.st.Direction == DirectionRTL {
		cx = bb.X + 10*k
	}
	cy := bb.Y + bb.H/2
	col := c.iosInk()
	for i := -1; i <= 1; i++ {
		c.rrect(Rect{cx + float64(i)*4*k - 1*k, cy - 1*k, 2 * k, 2 * k}, k, col)
	}
}

// iosMagnifier paints the magnifying glass at the inline-start end of a search
// field: a ring and a short handle.
func (c *faceCtx) iosMagnifier(bb Rect) {
	cy := bb.Y + bb.H/2
	x := bb.X + 6
	dir := 1.0
	if c.st.Direction == DirectionRTL {
		x, dir = bb.X+bb.W-6, -1
	}
	col := c.iosInk()
	col.A *= 0.6
	ring := Rect{x, cy - 4.5, 7, 7}
	if dir < 0 {
		ring.X = x - 7
	}
	c.ring(ring, 3.5, 1.25, col)
	c.stroke([][2]float64{{ring.X + 3.5 + dir*2.5, cy - 1 + 2.5}, {ring.X + 3.5 + dir*5, cy - 1 + 5}}, 1.25, col)
}
