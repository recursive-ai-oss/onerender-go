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
		im.host, im.nat, im.w, im.h, im.tried, im.loaded = hi, nat, nat.w, nat.h, false, true
		im.px, im.pw, im.ph = nil, 0, 0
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
		if h, nat, ok := p.mediaFrameImage(m); ok {
			// The bars a frame leaves under object-fit are black (observed in
			// browsers).
			q.l.SetNode(f.Node)
			q.l.FillRect(q.uid(f.Node, partMedia, 0), g.cb, SolidPaint(rgb8(0, 0, 0)))
			q.paintReplacedImage(f, op, h, nat, 1)
			drawn = true
		} else if src, density := p.imgSource(f.Node); src != "" {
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

// arcPoints approximates an arc of a circle by a polyline.
func arcQuads(b *PathBuilder, cx, cy, r, a0, a1, w float64) {
	const n = 6
	px, py := cx+r*math.Cos(a0), cy+r*math.Sin(a0)
	for i := 1; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/n
		x, y := cx+r*math.Cos(a), cy+r*math.Sin(a)
		lineQuad(b, px, py, x, y, w)
		px, py = x, y
	}
}

// icon draws the glyph of a button centred in its box.
func (c *mediaPaint) icon(k mediaPartKind, r Rect, m *MediaElement, col Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	var b PathBuilder
	switch k {
	case mpPlay:
		if m.paused || m.Ended() {
			b.MoveTo(cx-5, cy-5.5)
			b.LineTo(cx+4.5, cy)
			b.LineTo(cx-5, cy+5.5)
			b.Close()
		} else {
			for _, x := range [...]float64{cx - 6, cx + 2} {
				b.MoveTo(x, cy-7)
				b.LineTo(x+4, cy-7)
				b.LineTo(x+4, cy+7)
				b.LineTo(x, cy+7)
				b.Close()
			}
		}
	case mpMute:
		// Drawn at 0.85 of the 24-unit glyph, a pixel right of centre.
		cx++
		const k = 0.85
		b.MoveTo(cx-9*k, cy-3*k)
		b.LineTo(cx-5*k, cy-3*k)
		b.LineTo(cx, cy-8*k)
		b.LineTo(cx, cy+8*k)
		b.LineTo(cx-5*k, cy+3*k)
		b.LineTo(cx-9*k, cy+3*k)
		b.Close()
		if m.muted || m.volume == 0 {
			lineQuad(&b, cx+3*k, cy-4*k, cx+9*k, cy+4*k, 1.8)
			lineQuad(&b, cx+9*k, cy-4*k, cx+3*k, cy+4*k, 1.8)
		} else {
			arcQuads(&b, cx, cy, 5*k, -0.9, 0.9, 2.2)
			if m.volume > 0.5 {
				arcQuads(&b, cx, cy, 9*k, -0.9, 0.9, 2.2)
			}
		}
	case mpFullscreen:
		s, a := 6.0, 4.0
		if m.fullscreen {
			// the corners point inwards
			for _, sx := range [...]float64{-1, 1} {
				for _, sy := range [...]float64{-1, 1} {
					x, y := cx+sx*2, cy+sy*2
					b.MoveTo(x, y)
					b.LineTo(x+sx*a, y)
					b.LineTo(x+sx*a, y+sy*2)
					b.LineTo(x+sx*2, y+sy*2)
					b.LineTo(x+sx*2, y+sy*a)
					b.LineTo(x, y+sy*a)
					b.Close()
				}
			}
			break
		}
		for _, sx := range [...]float64{-1, 1} {
			for _, sy := range [...]float64{-1, 1} {
				x, y := cx+sx*s, cy+sy*s
				b.MoveTo(x, y)
				b.LineTo(x-sx*a, y)
				b.LineTo(x-sx*a, y-sy*2)
				b.LineTo(x-sx*2, y-sy*2)
				b.LineTo(x-sx*2, y-sy*a)
				b.LineTo(x, y-sy*a)
				b.Close()
			}
		}
	case mpOverflow:
		for _, dy := range [...]float64{-5.2, 0, 5.2} {
			c.rrect(Rect{cx + 1 - 1.8, cy + dy - 1.8, 3.6, 3.6}, 1.8, col)
		}
		return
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
		// The shade under the bar: black fading in from the top, opaque over the lower quarter.
		sh := float64(mediaScrim)
		r := Rect{area.X, area.Y + area.H - sh, area.W, sh}
		stops := []GradientStop{{0, rgba8(0, 0, 0, 0)}, {0.77, rgba8(0, 0, 0, 1)}, {1, rgba8(0, 0, 0, 1)}}
		if gp, err := l.AddGradient(Gradient{Kind: PaintLinear, From: [2]float64{r.X, r.Y}, To: [2]float64{r.X, r.Y + r.H}}, stops); err == nil {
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
		q.mediaText(c, g.text, g.textX, g.row.Y+g.row.H/2, pal.text, st)
	}
	if g.has[mpTimeline] {
		tr := g.track
		tc := pal.track
		if !enabled {
			tc.A = 0.3
			if m.audio {
				tc.A = 0.2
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
				tx := tr.X + tr.W*f
				c.rrect(Rect{tx - 6, tr.Y + tr.H/2 - 6, 12, 12}, 6, pal.thumb)
			}
		}
	}
	if g.hasP {
		pc := rgba8(0, 0, 0, 0.55)
		if m.audio {
			pc = pal.pill
		}
		c.rrect(g.pill, g.pill.H/2, pc)
		vt := g.vol
		c.rrect(vt, 2, pal.track)
		v := m.volume
		if m.muted {
			v = 0
		}
		c.rrect(Rect{vt.X, vt.Y, vt.W * v, vt.H}, 2, pal.played)
		c.rrect(Rect{vt.X + vt.W*v - 6, vt.Y + vt.H/2 - 6, 12, 12}, 6, pal.thumb)
	}
	if focused && u.focus != mpNone && g.has[u.focus] && p.in().focusKeyboard {
		r := g.rect[u.focus]
		if u.focus == mpTimeline && !m.audio {
			r = Rect{g.track.X - 2, g.track.Y - 8, g.track.W + 4, 20}
		}
		switch {
		case u.focus == mpVolume:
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
				c.ring(r.inset(2))
			}
		}
	}
}

func (r Rect) inset(d float64) Rect {
	return Rect{r.X + d, r.Y + d, math.Max(0, r.W-2*d), math.Max(0, r.H-2*d)}
}

func (r Rect) intersect(o Rect) Rect { return intersectRect(r, o) }

// ring draws the focus ring of a part: two dark pixels with a white one
// outside them.
func (c *mediaPaint) ring(r Rect) {
	dark, white := rgb8(0x10, 0x10, 0x10), rgb8(255, 255, 255)
	rad := math.Min(r.W, r.H) / 2
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 2, Color: dark}
	}
	c.q.l.DrawBorder(c.id(), r, uniformRadii(rad), sides)
	o := Rect{r.X - 1, r.Y - 1, r.W + 2, r.H + 2}
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: white}
	}
	c.q.l.DrawBorder(c.id(), o, uniformRadii(rad+1), sides)
}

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

// mediaStyle is the style the control text is shaped in: 14px sans.
func (q *painter) mediaStyle(base *Style) *Style {
	s := inheritedStyle(base)
	s.FontFamily = []string{"system-ui"}
	s.FontSize = 14
	s.FontWeight = 400
	return s
}

// mediaText draws a line of text starting at x, centred on cy.
func (q *painter) mediaText(c *mediaPaint, text string, x, cy float64, col Color, base *Style) {
	st := q.mediaStyle(base)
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
		q.mediaText(c, label, rr.X+58, cy, fg, st)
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
		// the speed icon: a ring with a play triangle
		var b PathBuilder
		cx := rr.X + 22
		for i := 0; i < 16; i++ {
			a0, a1 := float64(i)*math.Pi/8, float64(i+1)*math.Pi/8
			lineQuad(&b, cx+8*math.Cos(a0), cy+8*math.Sin(a0), cx+8*math.Cos(a1), cy+8*math.Sin(a1), 1.6)
		}
		b.MoveTo(cx-2, cy-4)
		b.LineTo(cx+4, cy)
		b.LineTo(cx-2, cy+4)
		b.Close()
		c.path(&b, fg)
	}
	q.mediaText(c, r.label, rr.X+45, cy, fg, st)
	if r.checked {
		var b PathBuilder
		cx := rr.X + 22
		lineQuad(&b, cx-5, cy, cx-2, cy+4, 1.6)
		lineQuad(&b, cx-2, cy+4, cx+6, cy-5, 1.6)
		c.path(&b, fg)
	}
}
