package onerender

import "math"

// Painting of media elements: the poster or the current frame through the
// replaced-content path, then the controls over it.

// mediaFrameImage returns the page's image entry for the element's frame. The
// entry keeps its handle while pixels change, so a new frame of the same size
// is a patch of the list ([Page.PatchMedia]).
func (p *Page) mediaFrameImage(m *MediaElement) (ImageHandle, naturalDims, bool) {
	f := &m.frame
	if f.w <= 0 || f.h <= 0 || (f.img == nil && f.handle == 0) {
		return 0, naturalDims{}, false
	}
	nat := rasterNatural(float64(f.w), float64(f.h))
	hi := &hostImageInfo{w: float64(f.w), h: float64(f.h), handle: f.handle, img: f.img}
	if f.page != 0 && int(f.page) <= len(p.imgs.list) {
		im := &p.imgs.list[f.page-1]
		p.images.drop(im.pixels)
		im.host, im.nat, im.w, im.h, im.loaded = hi, nat, nat.w, nat.h, true
		im.pixels, im.failed = nil, false
		return f.page, nat, true
	}
	if len(p.imgs.list) >= maxPageImages {
		return 0, naturalDims{}, false
	}
	im := pageImage{url: "media:frame:" + string(appendInt(nil, int(m.id))), nat: nat, host: hi, loaded: true, w: nat.w, h: nat.h}
	p.imgs.list = append(p.imgs.list, im)
	f.page = ImageHandle(len(p.imgs.list))
	return f.page, nat, true
}

// mediaNatural is the size a video takes from what it knows: its frame or
// metadata, else nothing (the caller falls back to the poster).
func (p *Page) mediaNatural(id NodeID) (float64, float64, bool) {
	if p.media == nil {
		return 0, 0, false
	}
	m := p.media.byID[id]
	if m == nil || m.audio {
		return 0, 0, false
	}
	w, h := m.VideoWidth(), m.VideoHeight()
	if w <= 0 || h <= 0 {
		return 0, 0, false
	}
	return float64(w), float64(h), true
}

// paintMediaElement paints a video or audio element's box content.
func (q *painter) paintMediaElement(f *Fragment, op *paintOp) {
	p := q.p
	st := f.Box.Style
	if skipVisible(st) {
		return
	}
	m := p.MediaElement(f.Node)
	if m == nil {
		return
	}
	g := q.geomOf(f, op.x, op.y)
	if !m.audio {
		drawn := false
		if slot := p.tree.nodes[f.Node].cd().canvas; slot != 0 {
			q.paintReplacedImage(f, op, slot, p.imgs.list[slot-1].nat, 1)
			drawn = true
		} else if h, nat, ok := p.mediaFrameImage(m); ok {
			// The bars a frame leaves under object-fit are black (observed in
			// browsers).
			q.l.SetNode(f.Node)
			q.l.FillRect(q.uid(f.Node, partMedia, 0), g.cb, SolidPaint(rgb8(0, 0, 0)))
			q.paintReplacedImage(f, op, h, nat, 1)
			drawn = true
		} else if src, density, _ := p.imgSource(f.Node); src != "" {
			if h, nat, ok := p.imageNamed(src, st.ImageOrientationNone); ok && !nat.empty {
				q.paintReplacedImage(f, op, h, nat, density)
				drawn = true
			}
		}
		if !drawn && m.Controls() && g.cb.W > 0 && g.cb.H > 0 {
			// A video with controls and nothing to show is dark grey
			// (observed in browsers).
			q.l.SetNode(f.Node)
			q.l.FillRect(q.uid(f.Node, partMedia, 0), g.cb, SolidPaint(rgb8(0x33, 0x33, 0x33)))
		}
	}
	if !m.Controls() {
		return
	}
	area := Rect{g.bb.X + g.bw[EdgeLeft], g.bb.Y + g.bw[EdgeTop], math.Max(0, g.bb.W-g.bw[EdgeLeft]-g.bw[EdgeRight]), math.Max(0, g.bb.H-g.bw[EdgeTop]-g.bw[EdgeBottom])}
	if !(area.W > 0 && area.H > 0) {
		return
	}
	q.paintMediaControls(f.Node, m, area, st)
}

// mediaPalette is the colours of the controls.
// mediaScrimCurve is the opacity of the shade under a video's bar by distance
// from the bottom edge in px.
var mediaScrimCurve = [...][2]float64{
	{mediaScrim, 0}, {89.5, 0.098}, {81.5, 0.162}, {73.5, 0.255}, {65.5, 0.367}, {57.5, 0.488},
	{49.5, 0.606}, {41.5, 0.72}, {33.5, 0.816}, {25.5, 0.897}, {17.5, 0.953}, {9.5, 0.992}, {0, 1},
}

type mediaPalette struct {
	icon, text, hover, track, buffered, played, thumb Color
	pill                                              Color
	hasPill                                           bool
}

func mediaColors(audio, dark bool) mediaPalette {
	switch {
	case !audio:
		return mediaPalette{icon: rgb8(255, 255, 255), text: rgb8(255, 255, 255), hover: rgba8(32, 33, 36, 0.68),
			track: rgba8(255, 255, 255, 0.65), buffered: rgba8(255, 255, 255, 0.8), played: rgb8(255, 255, 255), thumb: rgb8(255, 255, 255)}
	case dark:
		return mediaPalette{icon: rgb8(255, 255, 255), text: rgb8(0xe5, 0xe5, 0xe5), hover: rgba8(255, 255, 255, 0.16),
			track: rgba8(255, 255, 255, 0.63), buffered: rgba8(255, 255, 255, 0.8), played: rgb8(255, 255, 255), thumb: rgb8(255, 255, 255),
			pill: rgb8(0x36, 0x36, 0x36), hasPill: true}
	}
	return mediaPalette{icon: rgb8(0, 0, 0), text: rgb8(0x20, 0x20, 0x20), hover: rgba8(0, 0, 0, 0.12),
		track: rgba8(0, 0, 0, 0.63), buffered: rgba8(0, 0, 0, 0.8), played: rgb8(0, 0, 0), thumb: rgb8(0, 0, 0),
		pill: rgb8(0xf1, 0xf3, 0xf4), hasPill: true}
}

type mediaPaint struct {
	q    *painter
	node NodeID
	idx  int
}

func (c *mediaPaint) id() ItemID {
	c.idx++
	return c.q.uid(c.node, partMedia, c.idx)
}

func (c *mediaPaint) rrect(r Rect, rad float64, col Color) {
	if !(r.W > 0 && r.H > 0) || col.A <= 0 {
		return
	}
	rad = math.Min(rad, math.Min(r.W, r.H)/2)
	c.q.l.FillRoundedRect(c.id(), r, uniformRadii(rad), SolidPaint(col))
}

func (c *mediaPaint) path(b *PathBuilder, col Color) {
	if len(b.P.Verbs) > 0 {
		c.q.l.FillPath(c.id(), b.P, FillNonZero, SolidPaint(col))
	}
}

// line adds a thick segment with butt ends as a closed quad.
func lineQuad(b *PathBuilder, x0, y0, x1, y1, w float64) {
	dx, dy := x1-x0, y1-y0
	d := math.Hypot(dx, dy)
	if d == 0 {
		return
	}
	nx, ny := -dy/d*w/2, dx/d*w/2
	b.MoveTo(x0+nx, y0+ny)
	b.LineTo(x1+nx, y1+ny)
	b.LineTo(x1-nx, y1-ny)
	b.LineTo(x0-nx, y0-ny)
	b.Close()
}

// icon draws the glyph of a button in its box. The glyphs sit where browsers
// put them, measured on their pictures: an audio element's are a pixel right
// of the box's centre.
func (c *mediaPaint) icon(k mediaPartKind, r Rect, m *MediaElement, col Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	if m.audio {
		cx++
	}
	var b PathBuilder
	const s = mediaIconScale
	switch k {
	case mpPlay:
		if m.paused || m.Ended() {
			// A triangle 9.2 by 11.1 px, its middle a third of a pixel right of
			// the glyph centre (a video's, a pixel further than an audio's).
			mx := cx + 0.31
			if m.audio {
				mx--
			} else {
				mx += 1
			}
			b.MoveTo(mx-4.613, cy-5.557)
			b.LineTo(mx+4.613, cy)
			b.LineTo(mx-4.613, cy+5.557)
			b.Close()
		} else {
			iconPause.emit(&b, cx, cy, s)
		}
	case mpMute:
		switch {
		case m.muted || m.volume == 0:
			iconVolumeOff.emit(&b, cx, cy, s)
		case m.volume > 0.5:
			iconVolumeUp.emit(&b, cx, cy, s)
		default:
			iconVolumeDown.emit(&b, cx, cy, s)
		}
	case mpFullscreen:
		if m.fullscreen {
			iconFullscreenExit.emit(&b, cx, cy, s)
		} else {
			iconFullscreen.emit(&b, cx, cy, s)
		}
	case mpOverflow:
		for _, dy := range [...]float64{-5, 0, 5} {
			circlePath(&b, cx, cy+dy, 1.6)
		}
	}
	c.path(&b, col)
}

// paintMediaControls draws the bar of a media element.
func (q *painter) paintMediaControls(node NodeID, m *MediaElement, area Rect, st *Style) {
	p := q.p
	l := q.l
	dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
	pal := mediaColors(m.audio, dark)
	l.SetNode(node)
	c := &mediaPaint{q: q, node: node}
	enabled := m.player != nil
	focused := p.in().focus == node
	u := &m.ui
	vo := m.volOpen()
	g := m.geo(area, vo)
	if !m.audio && !p.mediaBarShown(m) {
		return
	}
	if l.PushClipRect(q.uid(node, partMedia, 1<<14), area) != nil {
		return
	}
	defer l.PopClip()
	if m.audio {
		c.rrect(area.intersect(g.bar), g.bar.H/2, pal.pill)
	} else {
		// The shade under the bar: black growing from nothing, 106 px above the
		// bottom edge, to opaque, along a curve measured on browsers' pictures
		// (it is steeper in the middle than a straight fade).
		r := Rect{area.X, area.Y + area.H - mediaScrim, area.W, mediaScrim}
		var stops [len(mediaScrimCurve)]GradientStop
		for i, s := range mediaScrimCurve {
			stops[i] = GradientStop{(mediaScrim - s[0]) / mediaScrim, rgba8(0, 0, 0, float32(s[1]))}
		}
		if gp, err := l.AddGradient(Gradient{Kind: PaintLinear, From: [2]float64{r.X, r.Y}, To: [2]float64{r.X, r.Y + r.H}}, stops[:]); err == nil {
			l.FillRect(c.id(), r, gp)
		}
	}
	dim := func(col Color, on bool) Color {
		if !on {
			col.A *= 0.3
		}
		return col
	}
	for k := mpPlay; k < mpTime; k++ {
		if !g.has[k] || k == mpVolume || k == mpTimeline {
			continue
		}
		r := g.rect[k]
		on := enabled || m.audio && k == mpOverflow
		if on && (u.over && u.hover == k || focused && u.focus == k || u.down == k) {
			d := 36.0
			if m.audio {
				d = mediaBtnA
			}
			ctr := Rect{r.X + (r.W-d)/2, r.Y + (r.H-d)/2, d, d}
			c.rrect(ctr, d/2, pal.hover)
		}
		c.icon(k, r, m, dim(pal.icon, on))
	}
	if g.text != "" {
		glow := 0.0
		if m.audio && !dark {
			glow = mediaGlowAlpha
		}
		q.mediaTextGlow(c, g.text, g.textX, g.row.Y+g.row.H/2, pal.text, st, 14, glow)
	}
	var thumbX, thumbY float64
	var hasThumb bool
	if g.has[mpTimeline] {
		tr := g.track
		tc := pal.track
		if !enabled {
			tc.A = 0.3
			if m.audio {
				tc.A = 0.2
				if !dark {
					// A browser's blend of this black over the light pill rounds
					// down; the result it draws, as a colour (observed in browsers).
					tc = rgb8(192, 194, 195)
				}
			}
		}
		c.rrect(tr, 2, tc)
		if !math.IsNaN(m.duration) && !math.IsInf(m.duration, 0) && m.duration > 0 {
			for _, b := range m.buffered {
				x0 := tr.X + tr.W*math.Min(1, math.Max(0, b.Start/m.duration))
				x1 := tr.X + tr.W*math.Min(1, math.Max(0, b.End/m.duration))
				c.rrect(Rect{x0, tr.Y, x1 - x0, tr.H}, 2, pal.buffered)
			}
			f := math.Min(1, math.Max(0, m.curTime/m.duration))
			c.rrect(Rect{tr.X, tr.Y, tr.W * f, tr.H}, 2, pal.played)
			if enabled && (u.over && u.hover == mpTimeline || focused && u.focus == mpTimeline || u.down == mpTimeline) {
				// The thumb stays inside the track: its middle runs from one
				// radius in from the start to one radius in from the end.
				thumbX, thumbY, hasThumb = tr.X+6+f*math.Max(0, tr.W-12), tr.Y+tr.H/2, true
			}
		}
	}
	if g.hasP {
		pc := rgba8(0, 0, 0, 0.55)
		if m.audio {
			pc = rgba8(0, 0, 0, 0.055)
			if dark {
				pc = rgba8(255, 255, 255, 0.08)
			}
		}
		c.rrect(g.pill, g.pill.H/2, pc)
		vt := g.vol
		c.rrect(vt, 2, pal.track)
		v := m.volume
		if m.muted {
			v = 0
		}
		played, thumb := pal.played, pal.thumb
		if m.audio {
			// An audio element's volume bar is filled in the track's colour.
			played, thumb = pal.track, rgb8(11, 11, 11)
			if dark {
				thumb = pal.thumb
			}
		}
		c.rrect(Rect{vt.X, vt.Y, vt.W * v, vt.H}, 2, played)
		vx := vt.X + 6 + v*math.Max(0, vt.W-12)
		c.rrect(Rect{vx - 6, vt.Y + vt.H/2 - 6, 12, 12}, 6, thumb)
	}
	if focused && u.focus != mpNone && g.has[u.focus] && p.in().focusKeyboard {
		r := g.rect[u.focus]
		switch {
		case u.focus == mpVolume:
			if m.audio && g.hasP {
				c.ringBox(Rect{g.vol.X - 2, g.pill.Y - 1, g.vol.W + 4, g.pill.H + 2}, 4)
			}
		case m.audio && u.focus == mpTimeline:
			// The ring runs past the track by 17 px at its start and 18 at its
			// end, over the whole height of the row but a pixel (observed in
			// browsers).
			c.ringBox(Rect{g.track.X - 17, r.Y - 1, g.track.W + 35, r.H + 2}, 4)
		case m.audio:
			c.ringBox(Rect{r.X - 2, r.Y - 1, r.W + 2, r.H + 2}, 4)
		default:
			// A video's button ring is a square one pixel outside the
			// button's cell, cut off by the row of buttons (observed in
			// browsers).
			if u.focus != mpTimeline {
				if l.PushClipRect(c.id(), intersectRect(g.row, area)) == nil {
					c.ringSquare(r.inset(-1))
					l.PopClip()
				}
			} else {
				// The ring follows the timeline's box, one pixel in from
				// the element's edges, and bulges round the thumb (observed
				// in browsers).
				c.ringTimeline(Rect{area.X + 1, g.track.Y + 1, area.W - 2, 22}, thumbX, thumbY)
			}
		}
	}
	if hasThumb {
		c.rrect(Rect{thumbX - 6, thumbY - 6, 12, 12}, 6, pal.thumb)
	}
}

// ringTimeline draws a video timeline's focus ring: the outline of the box
// inner joined with a circle of 5 px round the thumb's middle, two dark pixels
// wide with a white pixel outside them. The thumb is drawn over it.
func (c *mediaPaint) ringTimeline(inner Rect, tx, ty float64) {
	dark, white := rgb8(0x10, 0x10, 0x10), rgb8(255, 255, 255)
	var b PathBuilder
	timelineOutline(&b, inner, 3, tx, ty, 5, 3)
	timelineOutline(&b, inner, 3, tx, ty, 5, 2)
	c.q.l.FillPath(c.id(), b.P, FillEvenOdd, SolidPaint(white))
	b.Reset()
	timelineOutline(&b, inner, 3, tx, ty, 5, 2)
	timelineOutline(&b, inner, 3, tx, ty, 5, 0)
	c.q.l.FillPath(c.id(), b.P, FillEvenOdd, SolidPaint(dark))
}

// timelineOutline adds the outline of the rounded box inner (corner radius
// rad) and the circle at (tx, ty) of radius cr, both grown by grow, to b: the
// top edge bulges over the circle.
func timelineOutline(b *PathBuilder, inner Rect, rad, tx, ty, cr, grow float64) {
	x0, y0 := inner.X-grow, inner.Y-grow
	x1, y1 := inner.X+inner.W+grow, inner.Y+inner.H+grow
	rr, rc := rad+grow, cr+grow
	b.MoveTo(x0+rr, y0)
	if s := (ty - y0) / rc; s > -1 && s < 1 {
		a := math.Asin(s)
		b.LineTo(tx-rc*math.Cos(a), y0)
		arcCubic(b, tx, ty, rc, math.Pi+a, 2*math.Pi-a)
	}
	b.LineTo(x1-rr, y0)
	arcCubic(b, x1-rr, y0+rr, rr, -math.Pi/2, 0)
	b.LineTo(x1, y1-rr)
	arcCubic(b, x1-rr, y1-rr, rr, 0, math.Pi/2)
	b.LineTo(x0+rr, y1)
	arcCubic(b, x0+rr, y1-rr, rr, math.Pi/2, math.Pi)
	b.LineTo(x0, y0+rr)
	arcCubic(b, x0+rr, y0+rr, rr, math.Pi, 3*math.Pi/2)
	b.Close()
}

// arcCubic continues the current path along the arc of a circle from angle a0
// to a1 (radians, y down), in cubic pieces of at most a quarter turn.
func arcCubic(b *PathBuilder, cx, cy, r, a0, a1 float64) {
	n := int(math.Ceil(math.Abs(a1-a0) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	step := (a1 - a0) / float64(n)
	k := 4.0 / 3.0 * math.Tan(step/4)
	for i := 0; i < n; i++ {
		s, e := a0+step*float64(i), a0+step*float64(i+1)
		b.CubicTo(cx+r*(math.Cos(s)-k*math.Sin(s)), cy+r*(math.Sin(s)+k*math.Cos(s)),
			cx+r*(math.Cos(e)+k*math.Sin(e)), cy+r*(math.Sin(e)-k*math.Cos(e)),
			cx+r*math.Cos(e), cy+r*math.Sin(e))
	}
}

func (r Rect) inset(d float64) Rect {
	return Rect{r.X + d, r.Y + d, math.Max(0, r.W-2*d), math.Max(0, r.H-2*d)}
}

func (r Rect) intersect(o Rect) Rect { return intersectRect(r, o) }

// ringBox draws a focus ring whose dark outer edge is outer: two dark pixels
// inside it and a white one outside, with corners of radius rad.
func (c *mediaPaint) ringBox(outer Rect, rad float64) {
	dark, white := rgb8(0x10, 0x10, 0x10), rgb8(255, 255, 255)
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 2, Color: dark}
	}
	c.q.l.DrawBorder(c.id(), outer, uniformRadii(rad), sides)
	o := Rect{outer.X - 1, outer.Y - 1, outer.W + 2, outer.H + 2}
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: white}
	}
	c.q.l.DrawBorder(c.id(), o, uniformRadii(rad+1), sides)
}

// ringSquare draws the focus ring of a video's button: two dark pixels with a
// white one outside them, on a nearly square outline.
func (c *mediaPaint) ringSquare(r Rect) {
	dark, white := rgb8(0x10, 0x10, 0x10), rgb8(255, 255, 255)
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 2, Color: dark}
	}
	c.q.l.DrawBorder(c.id(), r, uniformRadii(2), sides)
	o := Rect{r.X - 1, r.Y - 1, r.W + 2, r.H + 2}
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: white}
	}
	c.q.l.DrawBorder(c.id(), o, uniformRadii(3), sides)
}

// mediaStyle is the style the control text is shaped in: the fonts browsers
// name for their media controls, at the given size.
func (q *painter) mediaStyle(base *Style, size float64) *Style {
	s := inheritedStyle(base)
	s.FontFamily = []string{"Roboto-Regular", "Roboto", "sans-serif"}
	s.FontSize = size
	s.FontWeight = 400
	return s
}

// The glow under a light audio pill's time label: its blur (twice the
// standard deviation) and opacity, fitted to the pixels of a browser's.
const (
	mediaGlowBlur  = 5.0
	mediaGlowAlpha = 0.5
)

// mediaText draws a line of text starting at x, centred on cy.
func (q *painter) mediaText(c *mediaPaint, text string, x, cy float64, col Color, base *Style) {
	q.mediaTextSize(c, text, x, cy, col, base, 14)
}

// mediaTextSize is mediaText at a font size.
func (q *painter) mediaTextSize(c *mediaPaint, text string, x, cy float64, col Color, base *Style, size float64) {
	q.mediaTextGlow(c, text, x, cy, col, base, size, 0)
}

// mediaTextGlow is mediaTextSize with a faint white glow laid under the text
// when glow is above zero: a blurred copy of the glyphs at that opacity, as
// the time label of a light audio pill has it (observed in browsers).
func (q *painter) mediaTextGlow(c *mediaPaint, text string, x, cy float64, col Color, base *Style, size, glow float64) {
	st := q.mediaStyle(base, size)
	run := q.shapeEllipsis(text, st)
	if run == nil || len(run.Glyphs) == 0 {
		return
	}
	xs := make([]float64, len(run.Glyphs))
	cl := make([]int32, len(run.Glyphs))
	w := 0.0
	for k := range run.Glyphs {
		xs[k] = w
		w += run.Advances[k]
		cl[k] = int32(run.Clusters[k])
	}
	_, met, _ := q.p.lineBox(st)
	base0 := cy - (met.ascent+met.descent)/2 + met.ascent
	if glow > 0 {
		q.l.DrawGlyphRun(c.id(), GlyphRunSpec{
			Face: q.p.runFace(run.Face, st), Size: run.Size, Origin: [2]float64{x, base0}, Color: rgba8(255, 255, 255, float32(glow)),
			Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: text, Blur: mediaGlowBlur,
			Bounds: Rect{x - 2*mediaGlowBlur, base0 - met.ascent - 2*mediaGlowBlur, w + 4*mediaGlowBlur, met.ascent + met.descent + 4*mediaGlowBlur},
		})
	}
	q.l.DrawGlyphRun(c.id(), GlyphRunSpec{
		Face: q.p.runFace(run.Face, st), Size: run.Size, Origin: [2]float64{x, base0}, Color: col,
		Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: text,
		Bounds: Rect{x, base0 - met.ascent, w, met.ascent + met.descent},
	})
}

// paintMediaMenu draws the open overflow menu over everything else.
func (q *painter) paintMediaMenu() {
	p := q.p
	if p.media == nil {
		return
	}
	for _, m := range p.media.list {
		if m.ui.menu == 0 || !p.tree.valid(m.id) {
			continue
		}
		view, ok := p.menuView(m)
		if !ok {
			continue
		}
		st := p.tree.nodes[m.id].style
		if st == nil {
			continue
		}
		dark := usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)
		bg, hov, fg := rgb8(255, 255, 255), rgb8(0xe8, 0xea, 0xed), rgb8(0x20, 0x21, 0x24)
		if dark {
			bg, hov, fg = rgb8(59, 59, 59), rgb8(84, 84, 84), rgb8(255, 255, 255)
		}
		q.l.SetNode(m.id)
		c := &mediaPaint{q: q, node: m.id, idx: 1 << 13}
		panel := view.panel
		if m.audio && !dark {
			// Chrome's audio menu panel floats on a two-layer elevation shadow
			// and highlights its current row in a neutral grey.
			hov = rgb8(224, 224, 224)
			c.q.l.DrawShadow(q.uid(m.id, partMediaMenu, 2), panel, uniformRadii(2), ShadowData{Color: rgba8(0, 0, 0, 0.3), Offset: [2]float64{0, 1}, Blur: 3})
			c.q.l.DrawShadow(q.uid(m.id, partMediaMenu, 3), panel, uniformRadii(2), ShadowData{Color: rgba8(0, 0, 0, 0.15), Offset: [2]float64{0, 4}, Blur: 8, Spread: 3})
		}
		c.q.l.FillRoundedRect(q.uid(m.id, partMediaMenu, 0), panel, uniformRadii(2), SolidPaint(bg))
		rows := m.menuRows()
		// Rows cut by the panel's edge need a clip.
		clipped := view.total > panel.H && m.audio
		clipped = clipped && q.l.PushClipRect(q.uid(m.id, partMediaMenu, 1), panel) == nil
		for i := range rows {
			y := panel.Y + float64(i)*view.rowH - view.off
			if y+view.rowH <= panel.Y || y >= panel.Y+panel.H {
				continue
			}
			r := rows[i]
			rr := Rect{panel.X, y, panel.W, view.rowH}
			if i == m.ui.row {
				c.rrect(rr, 0, hov)
			}
			if m.audio {
				q.paintAudioMenuRow(c, m, r, rr, fg, st)
				continue
			}
			q.mediaText(c, r.label, rr.X+48, rr.Y+rr.H/2, fg, st)
			if r.checked {
				var b PathBuilder
				cx, cy := rr.X+24, rr.Y+rr.H/2
				lineQuad(&b, cx-5, cy, cx-2, cy+4, 2)
				lineQuad(&b, cx-2, cy+4, cx+6, cy-5, 2)
				c.path(&b, fg)
			}
			if r.action == 1 {
				var b PathBuilder
				cx, cy := rr.X+rr.W-22, rr.Y+rr.H/2
				b.MoveTo(cx-3, cy-5)
				b.LineTo(cx+3, cy)
				b.LineTo(cx-3, cy+5)
				b.Close()
				c.path(&b, fg)
			}
		}
		if clipped {
			q.l.PopClip()
		}
	}
}

// paintAudioMenuRow draws one row of an audio element's menu as Chrome does:
// the entries list has an icon and a label; the speed list has a back arrow
// and "Options" as its header, the labels 58 px in and a blue check mark at
// the right edge for the current rate.
func (q *painter) paintAudioMenuRow(c *mediaPaint, m *MediaElement, r mediaMenuRow, rr Rect, fg Color, st *Style) {
	cy := rr.Y + rr.H/2
	if m.ui.menu == 2 {
		label := r.label
		if r.header {
			label = "Options"
			var b PathBuilder
			lineQuad(&b, rr.X+22, cy, rr.X+36, cy, 1.6)
			lineQuad(&b, rr.X+22, cy, rr.X+28, cy-6, 1.6)
			lineQuad(&b, rr.X+22, cy, rr.X+28, cy+6, 1.6)
			c.path(&b, fg)
		}
		q.mediaTextSize(c, label, rr.X+58, cy, fg, st, 12)
		if r.checked {
			var b PathBuilder
			cx := rr.X + 160
			lineQuad(&b, cx-6, cy, cx-2, cy+4, 1.6)
			lineQuad(&b, cx-2, cy+4, cx+6, cy-5, 1.6)
			c.path(&b, rgb8(66, 133, 244))
		}
		return
	}
	if r.action == 1 {
		// the speed icon: a ring, dashed on its left half, round a play triangle
		var b PathBuilder
		iconSpeed.emit(&b, rr.X+23, cy, mediaIconScale)
		c.path(&b, fg)
	}
	q.mediaTextSize(c, r.label, rr.X+45, cy, fg, st, 12)
	if r.checked {
		var b PathBuilder
		cx := rr.X + 22
		lineQuad(&b, cx-5, cy, cx-2, cy+4, 1.6)
		lineQuad(&b, cx-2, cy+4, cx+6, cy-5, 1.6)
		c.path(&b, fg)
	}
}
