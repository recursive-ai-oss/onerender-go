package onerender

import "recursiveai.org/go/onehtml"

// fontMetrics answers the cascade's questions about the font-relative units
// ex, ch, cap and ic (CSS Values 4 section 6.1.1) from the faces the page
// uses: the primary font of the query, as text layout resolves it. A query
// carries no font size, so the answers are measured at a large size and given
// back in em.
func (p *Page) fontMetrics(q onehtml.FontQuery) onehtml.FontMetrics {
	fs := p.fonts
	if fs == nil {
		return onehtml.FontMetrics{}
	}
	const probe = 1000
	st := NewStyle()
	st.FontFamily = append([]string(nil), q.Families...)
	if q.Weight > 0 {
		st.FontWeight = q.Weight
	}
	switch s := q.Style; {
	case s == "italic":
		st.FontStyle = FontStyleItalic
	case hasPrefix(s, "oblique"):
		st.FontStyle = FontStyleOblique
		st.FontObliqueAngle = parseObliqueAngle(s)
	}
	if q.Stretch > 0 {
		st.FontStretch = q.Stretch
	}
	st.FontSize = probe
	chain := fs.resolve(st)
	if chain.primary == nil {
		return onehtml.FontMetrics{}
	}
	m := chain.metrics(probe)
	out := onehtml.FontMetrics{
		XHeight:     m.xHeight / probe,
		ZeroAdvance: m.zeroAdvance / probe,
		CapHeight:   m.capHeight / probe,
	}
	if pf := chain.primary; pf.Face.GlyphIndex(0x6C34) != 0 {
		g := pf.Face.GlyphIndex(0x6C34)
		out.IdeographAdvance = float64(pf.Face.Advance(g)) * pf.scale(chain.sizeFor(pf, probe)) / probe
	}
	return out
}
