package onerender

import "recursiveai.org/go/onehtml"

// The emulation palettes of forced colors mode (CSS Color Adjust 1 section
// 5.2, with the dark ButtonBorder Chrome draws: white): each keyword's light and dark value as 0xRRGGBB. Native controls draw
// with them when the host asks for forced colors; the cascade forces the
// colours of author-styled elements to the same keywords.
var forcedPalette = map[string][2]uint32{
	"accentcolor":      {0xffffff, 0x000000},
	"accentcolortext":  {0x000000, 0xffffff},
	"activetext":       {0x00009f, 0xffff00},
	"buttonborder":     {0x000000, 0xffffff},
	"buttonface":       {0xffffff, 0x000000},
	"buttontext":       {0x000000, 0xffffff},
	"canvas":           {0xffffff, 0x000000},
	"canvastext":       {0x000000, 0xffffff},
	"field":            {0xffffff, 0x000000},
	"fieldtext":        {0x000000, 0xffffff},
	"graytext":         {0x600000, 0x3ff23f},
	"highlight":        {0x37006e, 0x1aebff},
	"highlighttext":    {0xffffff, 0x000000},
	"linktext":         {0x00009f, 0xffff00},
	"selecteditem":     {0x37006e, 0x1aebff},
	"selecteditemtext": {0xffffff, 0x000000},
	"visitedtext":      {0x00009f, 0xffff00},
}

// forcedColors reports whether native controls draw with system colours.
func (p *Page) forcedColors() bool { return p.opts.mediaOf().ForcedColors }

// systemColor returns a system colour of forced colors mode in the light or
// dark scheme: the host's entry for the keyword (lower case) when it has one,
// else the emulation palette.
func (p *Page) systemColor(name string, dark bool) Color {
	if m := p.opts.mediaOf(); len(m.SystemColors) > 0 {
		for k, v := range m.SystemColors {
			if asciiLower(k) == name {
				if c, ok := cssColor(v, Color{}); ok {
					return c
				}
			}
		}
	}
	e := forcedPalette[name]
	h := e[0]
	if dark {
		h = e[1]
	}
	return rgb8(int(h>>16&255), int(h>>8&255), int(h&255))
}

// forcedOn reports whether native controls of an element with this style draw
// with system colours: forced colors mode, and forced-color-adjust is not none.
func (p *Page) forcedOn(st *Style) bool {
	return p.forcedColors() && st.ForcedColorAdjust != ForcedColorAdjustNone
}

// forcedLinkColour gives a link, and what inherits its colour, the system
// colours of forced colors mode: LinkText, or VisitedText once visited, even
// where an author rule hands the link its parent's colour (CSS Color Adjust 1
// section 3 forces the colours; observed in browsers).
// A colour that was currentcolor follows the text colour.
func (p *Page) forcedLinkColour(n onehtml.Node, cs *onehtml.ComputedStyle, parent NodeID, st *Style) {
	if !p.forcedOn(st) {
		return
	}
	old := st.Color
	switch nm := n.Name(); {
	case (nm == "a" || nm == "area") && n.Has("href"):
		// A system colour the author wrote for the link stays; every other
		// way of giving it a colour is replaced (CSS Color Adjust 1 section
		// 3.1, observed in browsers).
		if authorSystemColour(cs.Specified("color")) {
			return
		}
		name := "linktext"
		if p.insideVisited(n.Index()) {
			name = "visitedtext"
		}
		st.Color = p.systemColor(name, p.opts.mediaOf().DarkScheme)
		st.TextFill, st.HasTextFill = Color{}, false
	case !p.inLinkSubtree(n):
		return
	default:
		if src, ok := cs.Source("color"); !ok || !src.Inherited {
			return
		}
		ps := p.parentStyle(parent)
		if ps == nil {
			return
		}
		st.Color = ps.Color
	}
	if st.Color == old {
		return
	}
	for i := range st.BorderColor {
		if st.BorderColor[i] == old {
			st.BorderColor[i] = st.Color
		}
	}
	if st.Paint.Deco.Color == old {
		st.Paint.Deco.Color = st.Color
	}
	if st.Paint.Outline.Color == old {
		st.Paint.Outline.Color = st.Color
	}
	if st.Emph.HasColor && st.Emph.Color == old {
		st.Emph.Color = st.Color
	}
	if st.ColumnRuleColor == old {
		st.ColumnRuleColor = st.Color
	}
}

// inLinkSubtree reports whether an ancestor of n is a link.
func (p *Page) inLinkSubtree(n onehtml.Node) bool {
	for a, d := n.Parent(), 0; a.Valid() && d < 4096; a, d = a.Parent(), d+1 {
		if nm := a.Name(); (nm == "a" || nm == "area") && a.Has("href") {
			return true
		}
	}
	return false
}

// authorSystemColour reports whether the author wrote a system colour as the
// colour of an element, which forced colors keep. The cascade reports a
// colour it forced as CanvasText, so that keyword written by the author
// cannot be told from a forced colour here; it is treated as forced.
func authorSystemColour(sp onehtml.Specified) bool {
	return sp.Kind == onehtml.SpecifiedSystemColor && sp.Origin == onehtml.OriginAuthor && sp.SystemColor != "canvastext"
}
