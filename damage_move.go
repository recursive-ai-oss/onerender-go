package onerender

import (
	"image"
	"math"
)

// DamageMove says that part of the new frame is the last frame's pixels
// moved: the pixels of Src in the previous frame are the pixels of Src moved
// by (DX, DY) in the next one. It is what a scroll of one container leaves.
// A host that copies pixels draws the move and then only the part of the
// damage that is not inside the moved area ([DamageRegion.Residual]); a host
// that ignores moves redraws the damage as it always did and is equally right.
type DamageMove struct {
	// Src is the area of the previous frame that moves, in root space (CSS px).
	Src Rect
	// DX and DY are how far it moves.
	DX, DY float64
}

// Dst returns the area the pixels land on in the new frame.
func (m DamageMove) Dst() Rect { return Rect{m.Src.X + m.DX, m.Src.Y + m.DY, m.Src.W, m.Src.H} }

// ToDevicePixels returns the move in whole device pixels at the device pixel
// ratio dpr (not positive counts as 1): the source rectangle and the offset.
// ok is false when an edge or the offset does not fall on a device pixel
// (within 1e-6), when a host that copies pixels cannot move it exactly; the
// host then draws the damage.
func (m DamageMove) ToDevicePixels(dpr float64) (src image.Rectangle, dx, dy int, ok bool) {
	if !(dpr > 0) {
		dpr = 1
	}
	whole := func(v float64) (int, bool) {
		s := float64(v * dpr)
		r := math.Round(s)
		return int(r), math.Abs(s-r) < 1e-6 && math.Abs(r) < 1e9
	}
	x0, a := whole(m.Src.X)
	y0, b := whole(m.Src.Y)
	x1, c := whole(m.Src.X + m.Src.W)
	y1, d := whole(m.Src.Y + m.Src.H)
	ddx, e := whole(m.DX)
	ddy, f := whole(m.DY)
	if !(a && b && c && d && e && f) {
		return image.Rectangle{}, 0, 0, false
	}
	return image.Rect(x0, y0, x1, y1), ddx, ddy, true
}

// Moves returns the moves the last [ComputeDamage] found: none or one. A move
// describes only the transition that call compared, so it is dropped when
// anything else is added to the region afterwards (unless the region's
// KeepsMoveOverLaterDamage is set) and is never found when the region held
// damage before the call.
func (d *DamageRegion) Moves() []DamageMove {
	if !d.hasMove {
		return nil
	}
	return []DamageMove{d.move}
}

// Residual returns what a host that has copied the moved pixels draws: the
// rectangles of the region with the destination of the move cut out, sorted as
// [DamageRegion.Rects], then the areas of [DamageRegion.AfterMove]. Outside
// the viewport nothing is drawn when both lists were painted by a page.
// Without a move it is [DamageRegion.Rects].
func (d *DamageRegion) Residual() []Rect {
	rs := d.Rects()
	if !d.hasMove {
		return rs
	}
	// Ink can reach a little past the bounds an item reports (the soft edge
	// of a glyph). Where the moved pixels meet the exposed strip, items whose
	// bounds end there are drawn again, fringes included; along the edges the
	// pixels were copied across, the fringe of an item that lay outside the
	// area in one frame can lie inside it in the other. So the copy is trusted
	// one pixel in from every edge, and that ring is drawn again.
	dst := d.move.Dst()
	if dst.W > 2 && dst.H > 2 {
		dst = Rect{dst.X + 1, dst.Y + 1, dst.W - 2, dst.H - 2}
	}
	out := make([]Rect, 0, len(rs)+3)
	for _, r := range rs {
		// A glyph's soft edge can fall a pixel outside the bounds of its item.
		r = Rect{r.X - 1, r.Y - 1, r.W + 2, r.H + 2}
		if nonEmpty(d.view) {
			// Nothing outside the viewport is shown.
			if r = intersectRect(r, d.view); !nonEmpty(r) {
				continue
			}
		}
		out = appendSubtract(out, r, dst)
	}
	for _, r := range d.after[:d.nAfter] {
		if nonEmpty(d.view) {
			if r = intersectRect(r, d.view); !nonEmpty(r) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// appendSubtract appends a minus b as up to four rectangles.
func appendSubtract(out []Rect, a, b Rect) []Rect {
	in := intersectRect(a, b)
	if !nonEmpty(in) {
		return append(out, a)
	}
	if in.Y > a.Y {
		out = append(out, Rect{a.X, a.Y, a.W, in.Y - a.Y})
	}
	if in.Y+in.H < a.Y+a.H {
		out = append(out, Rect{a.X, in.Y + in.H, a.W, a.Y + a.H - in.Y - in.H})
	}
	if in.X > a.X {
		out = append(out, Rect{a.X, in.Y, in.X - a.X, in.H})
	}
	if in.X+in.W < a.X+a.W {
		out = append(out, Rect{in.X + in.W, in.Y, a.X + a.W - in.X - in.W, in.H})
	}
	return out
}

func moveMeets(a, b Rect) bool { return nonEmpty(intersectRect(a, b)) }

func rectContains(a, b Rect) bool {
	return a.X <= b.X && a.Y <= b.Y && a.X+a.W >= b.X+b.W && a.Y+a.H >= b.Y+b.H
}

func nearlyEqual(a, b float64) bool { return math.Abs(a-b) <= 1e-9 }

func maxRadius(r Radii) float64 {
	m := 0.0
	for _, v := range r {
		m = math.Max(m, v)
	}
	return m
}

// translatedBy reports whether item n of next is item p of prev drawn dx, dy
// further on and nothing else: the same shape, paint and context. Only the
// kinds whose payload is a rectangle, a border or a glyph run are compared;
// anything else is not a translation.
func translatedBy(prev *DisplayList, pi int, next *DisplayList, ni int, dx, dy float64) bool {
	p, n := &prev.items[pi], &next.items[ni]
	if p.Kind != n.Kind || p.Context != n.Context {
		return false
	}
	switch n.Kind {
	case ItemFillRect, ItemFillRoundedRect, ItemBorder, ItemGlyphRun:
	default:
		return false
	}
	if p.Paint != n.Paint || p.Radii != n.Radii || p.Bleed != n.Bleed || p.Opacity != n.Opacity || p.Blend != n.Blend ||
		p.Host != n.Host || p.Mode != n.Mode || p.Composite != n.Composite || p.Rule != n.Rule || p.Node != n.Node {
		return false
	}
	if n.Paint.Kind != PaintSolid {
		return false
	}
	if !nearlyEqual(p.Rect.X+dx, n.Rect.X) || !nearlyEqual(p.Rect.Y+dy, n.Rect.Y) || !nearlyEqual(p.Rect.W, n.Rect.W) || !nearlyEqual(p.Rect.H, n.Rect.H) {
		return false
	}
	if !nearlyEqual(p.Local.X+dx, n.Local.X) || !nearlyEqual(p.Local.Y+dy, n.Local.Y) || !nearlyEqual(p.Local.W, n.Local.W) || !nearlyEqual(p.Local.H, n.Local.H) {
		return false
	}
	switch n.Kind {
	case ItemBorder:
		a, b := prev.BorderOf(pi), next.BorderOf(ni)
		return a != nil && b != nil && *a == *b
	case ItemGlyphRun:
		a, b := prev.RunOf(pi), next.RunOf(ni)
		if a == nil || b == nil {
			return false
		}
		return a.Face == b.Face && a.FaceIndex == b.FaceIndex && a.Size == b.Size && a.Color == b.Color && a.Text == b.Text &&
			a.RTL == b.RTL && a.Blur == b.Blur && a.SynthBold == b.SynthBold && a.SynthSlant == b.SynthSlant && a.Shadow == b.Shadow &&
			a.n == b.n && a.pre == b.pre &&
			nearlyEqual(a.Origin[0]+dx, b.Origin[0]) && nearlyEqual(a.Origin[1]+dy, b.Origin[1])
	}
	return true
}

// clipChain returns the area, in root space, that the scopes around item i
// leave open, and false when a scope is not a rectangle clip, a pure
// translation or a tag (anything else may read what lies behind it or move
// pixels by something other than a shift).
func (l *DisplayList) clipChain(parent int32, cache *chainCache) (Rect, bool) {
	if cache.valid && cache.parent == parent {
		return cache.r, cache.ok
	}
	var path [ListMaxScopeDepth + 2]int32
	n := 0
	ok := true
	for q := parent; q >= 0; q = l.items[q].Parent {
		if n == len(path) {
			ok = false
			break
		}
		path[n] = q
		n++
	}
	r := Rect{-1e12, -1e12, 2e12, 2e12}
	var tx, ty float64
	for k := n - 1; ok && k >= 0; k-- {
		s := &l.items[path[k]]
		switch s.Kind {
		case ItemPushClipRect:
			c := Rect{s.Rect.X + tx, s.Rect.Y + ty, s.Rect.W, s.Rect.H}
			r = intersectRect(r, c)
			if !nonEmpty(r) {
				r = Rect{}
			}
		case ItemPushClipRRect:
			// Away from the corners a rounded clip is its rectangle.
			k := maxRadius(s.Radii)
			c := Rect{s.Rect.X + tx + k, s.Rect.Y + ty + k, s.Rect.W - 2*k, s.Rect.H - 2*k}
			r = intersectRect(r, c)
			if !nonEmpty(r) {
				r = Rect{}
			}
		case ItemPushTransform:
			m := s.Matrix
			if m[0] != 1 || m[1] != 0 || m[2] != 0 || m[3] != 1 {
				ok = false
			}
			tx += m[4]
			ty += m[5]
		case ItemBeginTag:
		default:
			ok = false
		}
	}
	*cache = chainCache{parent: parent, valid: true, r: r, ok: ok}
	return r, ok
}

type chainCache struct {
	parent int32
	valid  bool
	r      Rect
	ok     bool
}

// findMove looks for one scroll-like move between prev and next and adds it
// to d. It finds a move only when every item that can show in the moved area
// is either an item that is the previous frame's drawn further on, an item
// that did not change and covers the area with one opaque colour, or an item
// that touches neither the source nor the destination.
func findMove(prev, next *DisplayList, d *DamageRegion) {
	// The shift most changed items share is the candidate.
	var cand [2]float64
	votes := 0
	for i := range next.items {
		n := &next.items[i]
		if n.ID == 0 || n.Kind.IsPop() || n.Kind.IsPush() {
			continue
		}
		pi, ok := prev.ids[n.ID]
		if !ok {
			continue
		}
		p := &prev.items[pi]
		if p.Kind != n.Kind || p.Local == n.Local || !nearlyEqual(p.Local.W, n.Local.W) || !nearlyEqual(p.Local.H, n.Local.H) {
			continue
		}
		s := [2]float64{n.Local.X - p.Local.X, n.Local.Y - p.Local.Y}
		switch {
		case votes == 0:
			cand, votes = s, 1
		case nearlyEqual(cand[0], s[0]) && nearlyEqual(cand[1], s[1]):
			votes++
		default:
			votes--
		}
	}
	if votes == 0 || (cand[0] == 0 && cand[1] == 0) {
		return
	}
	dx, dy := cand[0], cand[1]

	// The area every shifted item is open in.
	var cache chainCache
	m := Rect{-1e12, -1e12, 2e12, 2e12}
	if prev.view.W > 0 && prev.view.H > 0 && next.view.W > 0 && next.view.H > 0 {
		// Only the viewport is shown, in both frames.
		if m = intersectRect(prev.view, next.view); !nonEmpty(m) {
			return
		}
		d.view = m
	}
	shifted := 0
	maxPrev := int32(-1)
	for i := range next.items {
		n := &next.items[i]
		if n.ID == 0 || n.Kind.IsPop() || n.Kind.IsPush() {
			continue
		}
		pi, ok := prev.ids[n.ID]
		if !ok {
			continue
		}
		if !translatedBy(prev, int(pi), next, i, dx, dy) {
			continue
		}
		if pi < maxPrev {
			return // painted in another order
		}
		maxPrev = pi
		r, ok := next.clipChain(n.Parent, &cache)
		if !ok {
			return
		}
		if !nonEmpty(r) {
			continue
		}
		if p := &prev.items[pi]; p.Parent >= 0 && !prevChainOK(prev, p.Parent) {
			return
		}
		m = intersectRect(m, r)
		if !nonEmpty(m) {
			return
		}
		shifted++
	}
	if shifted == 0 {
		return
	}
	dst := intersectRect(m, Rect{m.X + dx, m.Y + dy, m.W, m.H})
	if !nonEmpty(dst) {
		return
	}
	src := Rect{dst.X - dx, dst.Y - dy, dst.W, dst.H}

	// What the copy gets wrong is drawn again from the whole list: an item
	// that stays where it is, or changes, or comes or goes, beside the moved
	// pixels. The new bounds of such an item are drawn again where they meet
	// the destination, and its old bounds where the copy carried its old
	// pixels to.
	var after DamageRegion
	area := 0.0
	redraw := func(r Rect) {
		// Ink can reach a pixel past an item's bounds.
		r = intersectRect(Rect{r.X - 1, r.Y - 1, r.W + 2, r.H + 2}, dst)
		if nonEmpty(r) {
			after.Add(r)
			area += r.W * r.H
		}
	}
	oldOnDst := func(r Rect) {
		if r = intersectRect(r, src); nonEmpty(r) {
			redraw(Rect{r.X + dx, r.Y + dy, r.W, r.H})
		}
	}
	cache = chainCache{}
	for i := range next.items {
		n := &next.items[i]
		if n.ID == 0 || n.Kind.IsPop() || n.Kind.IsPush() {
			continue
		}
		pi, had := prev.ids[n.ID]
		if !had {
			if moveMeets(n.Root, dst) {
				redraw(n.Root)
			}
			continue
		}
		p := &prev.items[pi]
		if p.Kind == n.Kind && p.Content == n.Content && p.Context == n.Context && p.Root == n.Root {
			if !moveMeets(n.Root, dst) && !moveMeets(n.Root, src) {
				continue
			}
			if !coversOpaque(next, i, src, dst, &cache) && !paintsNothingIn(next, i, src, dst) {
				redraw(n.Root)
				oldOnDst(n.Root)
			}
			continue
		}
		if translatedBy(prev, int(pi), next, i, dx, dy) {
			continue
		}
		if moveMeets(n.Root, dst) {
			redraw(n.Root)
		}
		oldOnDst(p.Root)
	}
	for i := range prev.items {
		p := &prev.items[i]
		if p.ID == 0 || p.Kind.IsPop() || p.Kind.IsPush() {
			continue
		}
		if _, ok := next.ids[p.ID]; !ok {
			oldOnDst(p.Root)
		}
	}
	if area > dst.W*dst.H/2 {
		return // copying would save less than it costs
	}
	d.setAfter(&after)
	d.move, d.hasMove = DamageMove{Src: src, DX: dx, DY: dy}, true
}

// prevChainOK checks the scopes around an item of the previous list the way
// clipChain checks the next one's.
func prevChainOK(l *DisplayList, parent int32) bool {
	var c chainCache
	_, ok := l.clipChain(parent, &c)
	return ok
}

// coversOpaque reports whether item i is a plain opaque colour that fills the
// whole of both areas, with only clips, translations and tags around it.
func coversOpaque(l *DisplayList, i int, src, dst Rect, cache *chainCache) bool {
	n := &l.items[i]
	if n.Kind != ItemFillRect && !(n.Kind == ItemFillRoundedRect && n.Radii.IsZero()) {
		return false
	}
	if n.Paint.Kind != PaintSolid || n.Paint.Color.A != 1 || n.Blend != BlendNormal || n.Opacity != 0 && n.Opacity != 1 {
		return false
	}
	if !rectContains(n.Root, src) || !rectContains(n.Root, dst) {
		return false
	}
	_, ok := l.clipChain(n.Parent, cache)
	return ok
}

// paintsNothingIn reports whether item i, which touches the areas by its
// bounds, draws nothing inside them: the ring of a border whose inner edge
// encloses both, or the outside of the shadow of a box that encloses both.
func paintsNothingIn(l *DisplayList, i int, src, dst Rect) bool {
	n := &l.items[i]
	switch n.Kind {
	case ItemBorder:
		b := l.BorderOf(i)
		if b == nil {
			return false
		}
		k := maxRadius(n.Radii)
		in := Rect{n.Rect.X + b.Sides[3].Width + k, n.Rect.Y + b.Sides[0].Width + k,
			n.Rect.W - b.Sides[3].Width - b.Sides[1].Width - 2*k, n.Rect.H - b.Sides[0].Width - b.Sides[2].Width - 2*k}
		return rectContains(in, src) && rectContains(in, dst)
	case ItemBoxShadow:
		s := l.ShadowOf(i)
		if s == nil || s.Inset {
			return false
		}
		k := maxRadius(n.Radii)
		in := Rect{n.Rect.X + k, n.Rect.Y + k, n.Rect.W - 2*k, n.Rect.H - 2*k}
		return rectContains(in, src) && rectContains(in, dst)
	}
	return false
}
