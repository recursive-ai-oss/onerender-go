package onerender

// replaySubset copies the items of src that keep marks, with the scopes that
// enclose them, into l at the current open scope. Ids are mixed with salt so
// the same source can be copied more than once. Tag scopes are left out.
// Items keep the element they were painted for.
func (l *DisplayList) replaySubset(src *DisplayList, keep []bool, salt ItemID) {
	n := len(src.items)
	if len(keep) < n {
		return
	}
	mark := make([]bool, n)
	for i := 0; i < n; i++ {
		it := &src.items[i]
		if !keep[i] || isScopeKind(it.Kind) {
			continue
		}
		mark[i] = true
		for p := it.Parent; p >= 0 && !mark[p]; p = src.items[p].Parent {
			mark[p] = true
			if m := src.items[p].Match; m >= 0 {
				mark[m] = true
			}
		}
	}
	for i := 0; i < n && l.err == nil; i++ {
		if !mark[i] {
			continue
		}
		it := &src.items[i]
		if it.Kind == ItemBeginTag || it.Kind == ItemEndTag {
			continue
		}
		l.node = it.Node
		id := it.ID ^ salt
		if id == 0 {
			id = 1
		}
		switch it.Kind {
		case ItemFillRect:
			_ = l.FillRect(id, it.Rect, l.copyPaint(src, it.Paint))
		case ItemFillRoundedRect:
			_ = l.FillRoundedRectBleed(id, it.Rect, it.Radii, it.Bleed, l.copyPaint(src, it.Paint))
		case ItemFillPath:
			_ = l.FillPath(id, src.PathOf(i), it.Rule, l.copyPaint(src, it.Paint))
		case ItemBorder:
			if b := src.BorderOf(i); b != nil {
				_ = l.DrawBorder(id, it.Rect, it.Radii, b.Sides)
			}
		case ItemBoxShadow:
			if s := src.ShadowOf(i); s != nil {
				_ = l.DrawShadow(id, it.Rect, it.Radii, *s)
			}
		case ItemImage:
			if d := src.ImageOf(i); d != nil {
				_ = l.DrawImage(id, *d, it.Rect)
			}
		case ItemSVG:
			if d := src.SVGOf(i); d != nil {
				_ = l.DrawSVG(id, it.Rect, d.Color, d.Markup)
			}
		case ItemGlyphRun:
			if r := src.RunOf(i); r != nil {
				g, x, y, c := src.GlyphsOf(i)
				_ = l.DrawGlyphRun(id, GlyphRunSpec{Face: r.Face, Size: r.Size, Origin: r.Origin, Color: r.Color,
					Glyphs: g, X: x, Y: y, Clusters: c, Text: r.Text, RTL: r.RTL, Blur: r.Blur,
					SynthBold: r.SynthBold, SynthSlant: r.SynthSlant, Shadow: r.Shadow})
			}
		case ItemBackdropFilter:
			_ = l.DrawBackdropFilter(id, it.Rect, it.Radii, src.FilterOf(i))
		case ItemPushClipRect:
			_ = l.PushClipRect(id, it.Rect)
		case ItemPushClipRRect:
			_ = l.PushClipRoundedRect(id, it.Rect, it.Radii)
		case ItemPushClipPath:
			_ = l.PushClipPath(id, src.PathOf(i), it.Rule)
		case ItemPushTransform:
			_ = l.PushTransform(id, it.Matrix)
		case ItemPushTransform3D:
			if m := src.Matrix3D(i); m != nil {
				_ = l.PushTransform3D(id, *m)
			}
		case ItemPushGroup:
			_ = l.PushGroup(id, it.Opacity, it.Blend)
		case ItemPushFilter:
			_ = l.PushFilter(id, src.FilterOf(i))
		case ItemPushMask:
			_ = l.PushMask(id)
		case ItemPushMaskLayer:
			_ = l.PushMaskLayer(id, it.Mode, it.Composite)
		case ItemPushHost:
			_ = l.PushHost(id, it.Host)
		case ItemPopClip:
			_ = l.PopClip()
		case ItemPopTransform:
			_ = l.PopTransform()
		case ItemPopGroup:
			_ = l.PopGroup()
		case ItemPopFilter:
			_ = l.PopFilter()
		case ItemPopMask:
			_ = l.PopMask()
		case ItemPopMaskLayer:
			_ = l.PopMaskLayer()
		case ItemPopHost:
			_ = l.PopHost()
		}
	}
}

// isScopeKind reports whether k is a pop or a push: an item that holds
// other items rather than painting.
func isScopeKind(k ItemKind) bool { return k >= ItemPushClipRect && k != ItemBackdropFilter }

// copyPaint moves a gradient paint of src into l.
func (l *DisplayList) copyPaint(src *DisplayList, p Paint) Paint {
	if p.Kind == PaintSolid {
		return p
	}
	g, stops := src.GradientOf(p.Gradient)
	if g == nil {
		return SolidPaint(Color{})
	}
	np, err := l.AddGradient(*g, stops)
	if err != nil {
		return SolidPaint(Color{})
	}
	np.Kind = p.Kind
	return np
}
