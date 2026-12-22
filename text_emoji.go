package onerender

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// FontEmoji is the computed font-variant-emoji (CSS Fonts 4 section 6.10).
type FontEmoji uint8

// The font-variant-emoji keywords.
const (
	// FontEmojiNormal leaves the choice to the font list and the character.
	FontEmojiNormal FontEmoji = iota
	// FontEmojiText asks for the text presentation of characters that have an
	// emoji form.
	FontEmojiText
	// FontEmojiEmoji asks for the emoji presentation of those characters.
	FontEmojiEmoji
	// FontEmojiUnicode asks for each character's own default presentation.
	FontEmojiUnicode
)

func parseFontEmoji(v string) FontEmoji {
	switch asciiLower(trimSpace(v)) {
	case "text":
		return FontEmojiText
	case "emoji":
		return FontEmojiEmoji
	case "unicode":
		return FontEmojiUnicode
	}
	return FontEmojiNormal
}

// rangeHas reports whether sorted, non-overlapping ranges contain r.
func rangeHas(rs []uniRange, r rune) bool {
	lo, hi := 0, len(rs)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		switch {
		case r < rs[m].lo:
			hi = m
		case r > rs[m].hi:
			lo = m + 1
		default:
			return true
		}
	}
	return false
}

const (
	runeVS15   = 0xFE0E
	runeVS16   = 0xFE0F
	runeZWJ    = 0x200D
	runeKeycap = 0x20E3
)

// isEmojiModifier reports the five skin tone modifiers.
func isEmojiModifier(r rune) bool { return r >= 0x1F3FB && r <= 0x1F3FF }

// defaultIgnorable reports the default-ignorable code points that fonts map
// to a glyph for no reason of their own and that never advance or draw
// (Unicode section 5.21, CSS Text 3 section 4.1.2): the variation selectors,
// the zero width characters, the invisible operators and the tag characters.
// Soft hyphens and bidi controls are left to the code that handles them.
func defaultIgnorable(r rune) bool {
	switch {
	case r == 0x034F, r >= 0x180B && r <= 0x180F, r >= 0x200B && r <= 0x200D,
		r >= 0x2060 && r <= 0x2064, r >= 0xFE00 && r <= 0xFE0F, r == 0xFEFF,
		r >= 0xE0001 && r <= 0xE007F, r >= 0xE0100 && r <= 0xE01EF:
		return true
	}
	return false
}

// emojiPres is the presentation a cluster asks for.
type emojiPres uint8

const (
	presNone  emojiPres = iota // the font list decides
	presText                   // a text face
	presEmoji                  // a colour emoji face
)

// clusterPresentation classifies one grapheme cluster by UTS #51 section 4:
// a variation selector 15 asks for the text presentation; a selector 16, a
// keycap, a modifier, a joiner sequence, a tag sequence and a flag ask for
// the emoji one; otherwise font-variant-emoji or the character's default
// decides. strict says the emoji presentation was asked for outright, so a
// font the author named must itself be a colour face to be used. A selector
// after a character with no emoji form is ignored (UTS #51 section 1.4.2).
func clusterPresentation(cl string, fve FontEmoji) (pres emojiPres, strict bool, first rune) {
	r0, n := utf8.DecodeRuneInString(cl)
	ri := isRegionalIndicator(r0)
	if !ri && !rangeHas(emojiRanges, r0) {
		return presNone, false, r0
	}
	var vs15, vs16, seq bool
	for _, r := range cl[n:] {
		switch {
		case r == runeVS15:
			vs15 = true
		case r == runeVS16:
			vs16 = true
		case r == runeKeycap, r == runeZWJ, isEmojiModifier(r), r >= 0xE0020 && r <= 0xE007F:
			seq = true
		case ri && isRegionalIndicator(r):
			seq = true
		}
	}
	def := ri || rangeHas(emojiPresentationRanges, r0)
	switch {
	case vs15:
		return presText, false, r0
	case vs16 || seq:
		return presEmoji, true, r0
	}
	switch fve {
	case FontEmojiText:
		return presText, false, r0
	case FontEmojiEmoji:
		return presEmoji, true, r0
	case FontEmojiUnicode:
		if def {
			return presEmoji, false, r0
		}
		return presText, false, r0
	}
	if def {
		return presEmoji, false, r0
	}
	return presNone, false, r0
}

// isColorFace reports whether the face carries colour glyphs: a COLR table
// with palettes, bitmap strikes or SVG glyph documents.
func (ff *FontFace) isColorFace() bool {
	f := ff.Face
	if f == nil {
		return false
	}
	return f.HasTable(onefont.TagCOLR) && f.HasTable(onefont.TagCPAL) || f.HasTable(onefont.TagCBDT) || f.HasTable(onefont.TagSbix) || f.HasTable(onefont.TagSVG)
}

// emojiTrigger reports whether a rune can make a cluster differ from the
// plain choice of font: anything with an emoji form past the Latin blocks, a
// selector or a keycap mark, and under a font-variant-emoji other than normal
// any character with an emoji form.
func emojiTrigger(r rune, fve FontEmoji) bool {
	switch {
	case r == runeVS15, r == runeVS16, r == runeKeycap:
		return true
	case r < 0x80:
		return fve != FontEmojiNormal && rangeHas(emojiRanges, r)
	case r < 0xA9:
		return false
	}
	return rangeHas(emojiRanges, r)
}

// emojiFace picks the chain face for a cluster that asks for a presentation,
// or -1 when the plain choice stands (CSS Fonts 4 section 5.3 with UTS #51).
//
// For the emoji presentation the faces are tried in order: a face the author
// named that covers the character (when the presentation is the character's
// default a text face qualifies, otherwise the face must itself be a colour
// face), then the installed colour emoji face, then any registered colour
// face, so a symbol face with outlines for U+1F44D never beats a colour emoji
// font. For the text presentation the first face that is not a colour face
// and covers the character wins.
func (c *fontChain) emojiFace(r0 rune, pres emojiPres, strict bool) int {
	covers := func(i int) bool {
		f := c.chain.Font(i)
		return f != nil && f.GlyphIndex(r0) != 0
	}
	switch pres {
	case presEmoji:
		for i := 0; i < c.nlist && i < len(c.faces); i++ {
			if covers(i) && (!strict || c.faces[i].isColorFace()) {
				return i
			}
		}
		for i, ff := range c.faces {
			if ff.isColorFace() && covers(i) {
				return i
			}
		}
	case presText:
		for i, ff := range c.faces {
			if !ff.isColorFace() && covers(i) {
				return i
			}
		}
	}
	return -1
}

// emojiSegments splits text into pieces that each take one face: the clusters
// that ask for a presentation take the face emojiFace picks, the text between
// them is left to the chain (and to fallbackSegments). It returns nil when no
// cluster asks for anything.
func (c *layoutCtx) emojiSegments(chain *fontChain, text string, st *Style) []onefont.FontRun {
	found := false
	for _, r := range text {
		if emojiTrigger(r, st.FontEmoji) {
			found = true
			break
		}
	}
	if !found {
		return c.fallbackSegments(chain, text)
	}
	segs := c.ts.segs[:0]
	defer func() { c.ts.segs = segs[:0] }()
	push := func(start, end, font int) {
		if n := len(segs); n > 0 && segs[n-1].Font == font && segs[n-1].End == start {
			segs[n-1].End = end
			return
		}
		segs = append(segs, onefont.FontRun{Start: start, End: end, Font: font})
	}
	// gap hands the text between emoji clusters to the ordinary rule.
	gap := func(start, end int) {
		if start >= end {
			return
		}
		sub := c.fallbackSegments(chain, text[start:end])
		if sub == nil {
			push(start, end, -1)
			return
		}
		for _, s := range sub {
			push(start+s.Start, start+s.End, s.Font)
		}
	}
	changed := false
	prev, gapStart := 0, 0
	c.ts.emojiCuts = c.ts.seg.AppendGraphemeBreaks(c.ts.emojiCuts[:0], text)
	for _, b := range c.ts.emojiCuts {
		pres, strict, r0 := clusterPresentation(text[prev:b], st.FontEmoji)
		if pres != presNone {
			if f := chain.emojiFace(r0, pres, strict); f >= 0 {
				gap(gapStart, prev)
				push(prev, b, f)
				gapStart = b
				changed = true
			}
		}
		prev = b
	}
	if !changed {
		return c.fallbackSegments(chain, text)
	}
	gap(gapStart, len(text))
	return segs
}

// emojiInVariant finds the font-variant-emoji keyword in a font-variant
// shorthand that reached us unexpanded.
func emojiInVariant(v string) FontEmoji {
	for _, w := range splitFields(asciiLower(v)) {
		switch w {
		case "text":
			return FontEmojiText
		case "emoji":
			return FontEmojiEmoji
		case "unicode":
			return FontEmojiUnicode
		}
	}
	return FontEmojiNormal
}
