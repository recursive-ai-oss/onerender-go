package onerender

import "recursiveai.org/go/onehtml"

type styleRestore struct {
	box   *Box
	style *Style
}

// inheritSizesFrom gives the element children of b that say `inherit` for a
// size property the option changed the new value: the fallback's declarations
// apply to the box before its descendants inherit (CSS Anchor Positioning 1
// section 5, position-try-fallbacks). It returns the styles to put back.
func (c *layoutCtx) inheritSizesFrom(b *Box, old, eff *Style) []styleRestore {
	if old == eff || c.frame.Vertical() || c.p.styles == nil {
		return nil
	}
	chW := old.Width != eff.Width
	chH := old.Height != eff.Height
	chMinW := old.MinWidth != eff.MinWidth
	chMinH := old.MinHeight != eff.MinHeight
	chMaxW := old.MaxWidth != eff.MaxWidth
	chMaxH := old.MaxHeight != eff.MaxHeight
	if !(chW || chH || chMinW || chMinH || chMaxW || chMaxH) {
		return nil
	}
	var out []styleRestore
	for _, k := range b.Children {
		if k.Kind == BoxText || k.Anonymous || k.Style == nil || k.Node == NoNode {
			continue
		}
		dn := c.p.DOMNode(k.Node)
		if !dn.Valid() {
			continue
		}
		cs := c.p.styles.ComputedStyle(dn)
		if cs == nil {
			continue
		}
		inh := func(n string) bool {
			sp := cs.Specified(n)
			return sp.Kind == onehtml.SpecifiedCSSWide && sp.Keyword == "inherit"
		}
		ns := *k.Style
		changed := false
		if chW && inh("width") {
			ns.Width, changed = eff.Width, true
		}
		if chH && inh("height") {
			ns.Height, changed = eff.Height, true
		}
		if chMinW && inh("min-width") {
			ns.MinWidth, changed = eff.MinWidth, true
		}
		if chMinH && inh("min-height") {
			ns.MinHeight, changed = eff.MinHeight, true
		}
		if chMaxW && inh("max-width") {
			ns.MaxWidth, changed = eff.MaxWidth, true
		}
		if chMaxH && inh("max-height") {
			ns.MaxHeight, changed = eff.MaxHeight, true
		}
		if !changed {
			continue
		}
		out = append(out, styleRestore{k, k.Style})
		k.Style = &ns
		k.dropCaches()
	}
	return out
}
