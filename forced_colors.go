package onerender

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
