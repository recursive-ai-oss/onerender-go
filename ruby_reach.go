package onerender

import "math"

// rubyUnderReach is how far an annotation under its base reaches up into the
// base's content area: what the annotation's font holds above 0.8em, rounded
// up to whole pixels, and nothing for a font whose ascent is 0.8em (observed
// in browsers: 1px at 10px, 2px at 20px and 4px at 32px for Liberation Sans,
// none for Ahem).
func (c *layoutCtx) rubyUnderReach(st *Style) float64 {
	m := c.metricsFor(st)
	d := m.ascent - 0.8*st.FontSize
	if d < 0.01 {
		return 0
	}
	return math.Ceil(d - 0.01)
}
