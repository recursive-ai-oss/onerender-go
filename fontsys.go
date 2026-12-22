package onerender

import (
	"unicode"

	"recursiveai.org/go/onefont"
)

// SystemFonts is a host's window onto the fonts installed on its machine. The
// library reads no files and lists no directories; it asks the provider for
// one family or one character at a time, and only when the document needs
// it, so a machine with thousands of fonts costs nothing until a page names
// one.
type SystemFonts interface {
	// Family returns the font files of the installed family the name
	// selects, one entry per file (a collection is one file), or nil when
	// the family is not installed. The name is as the style sheet spells it
	// with quotes removed. The files are read when the family is first used
	// and must not change afterwards.
	Family(name string) [][]byte
	// Fallback returns a font file that has a glyph for r, or nil. It is
	// asked for characters no face of the page's fonts covers, and for no
	// character more than once.
	Fallback(r rune) []byte
}

// SystemFontFile is one installed font file and, for a collection (.ttc,
// .otc), which of its faces to use.
type SystemFontFile struct {
	// Data is the file. Nil means no file.
	Data []byte
	// FaceIndex is the index of the face in a collection; a negative value takes
	// every face of the collection (up to 64). It is ignored for a file that
	// is not a collection.
	FaceIndex int
}

// SystemFontFiles is a [SystemFonts] that names the face of a collection it
// means. When a provider has it, [SystemFontFiles.FamilyFiles] is asked
// instead of [SystemFonts.Family].
type SystemFontFiles interface {
	// FamilyFiles is [SystemFonts.Family] with a face index per file.
	FamilyFiles(name string) []SystemFontFile
}

// ColorEmojiFont is a [SystemFonts] that knows the installed colour emoji
// font (Apple Color Emoji, Segoe UI Emoji, Noto Color Emoji). It is asked
// once, the first time a piece of text in emoji presentation is shaped, and
// its file is read only then; a page with no emoji never loads the font.
// Faces of the page's own fonts are tried first for an emoji the author's
// font list covers; this face comes before the registered colour faces.
type ColorEmojiFont interface {
	// ColorEmojiFace returns the colour emoji font file, or a SystemFontFile
	// with nil Data when the machine has none.
	ColorEmojiFace() SystemFontFile
}

// LanguageFallback is a [SystemFonts] that picks a fallback font by the
// language of the text as well as the character: the same ideograph needs a
// different face in Japanese and in Chinese. When a provider has it,
// FallbackFor is asked instead of [SystemFonts.Fallback]. lang is the
// language tag of the element, empty when it has none. A character is asked
// once for each language.
type LanguageFallback interface {
	FallbackFor(r rune, lang string) SystemFontFile
}

// systemFontLimit is the largest installed font file taken: collections of
// colour emoji and CJK faces run to hundreds of megabytes, far past what a
// web font may be (see [FontLimits]).
const systemFontLimit = 512 << 20

// sysAsk names a fallback question: a character in a language.
type sysAsk struct {
	r    rune
	lang string
}

// maxSystemFallbackAsks bounds how many characters one [Fonts] asks its
// system provider about: text made of every code point must not turn into a
// million calls.
const maxSystemFallbackAsks = 1 << 14

// SetSystemFonts sets the provider of installed fonts, or removes it with
// nil. Registered faces and @font-face rules answer first: the provider is
// asked for a family only when no registered face carries the name, and for a
// character only when no face of the chain covers it, so the default fonts
// stay in charge of everything they can draw. Generic keywords never reach
// the provider; map one to an installed family with [Fonts.SetGeneric] after
// registering its faces.
//
// A variable font a provider supplies answers to every weight and width its
// axes span, and a style's font-weight and font-stretch set the wght and wdth
// axes (CSS Fonts 4 sections 5.2 and 5.3); a font the host registers with
// [Fonts.AddFace] keeps the one weight it was registered with.
//
// With a provider set, laying out a page can add faces to the Fonts, so the
// Fonts is not safe to share between pages used at the same time.
func (f *Fonts) SetSystemFonts(s SystemFonts) {
	f.sys = s
	f.sysFam, f.sysAsked, f.sysFB = nil, nil, nil
	f.sysEmoji, f.emojiAsked = nil, false
	f.gen++
}

// systemFaces returns the faces the provider has for a family (lower-cased
// key), asking once per name.
func (f *Fonts) systemFaces(key string) []*FontFace {
	if f.sys == nil {
		return nil
	}
	if fs, ok := f.sysFam[key]; ok {
		return fs
	}
	if f.sysFam == nil {
		f.sysFam = map[string][]*FontFace{}
	}
	var out []*FontFace
	if len(f.sysFam) < MaxFontFaces {
		var files []SystemFontFile
		if sf, ok := f.sys.(SystemFontFiles); ok {
			files = sf.FamilyFiles(key)
		} else {
			for _, data := range f.sys.Family(key) {
				files = append(files, SystemFontFile{Data: data, FaceIndex: -1})
			}
		}
		for _, file := range files {
			out = append(out, f.parseSystem(file, false)...)
			if len(out) >= 64 {
				break
			}
		}
		for _, ff := range out {
			ff.order = 1<<20 + len(f.sysFam)
		}
		f.sysFam[key] = out
	}
	return out
}

// parseSystem reads the faces of a provider's file; a file that cannot be
// read gives none. Installed files may be far larger than web fonts.
func (f *Fonts) parseSystem(file SystemFontFile, fallback bool) []*FontFace {
	lim := FontLimits{MaxInputBytes: systemFontLimit, MaxDecodedBytes: systemFontLimit}.filled()
	sfnt, err := unwrapFont(file.Data, lim, true)
	if err != nil {
		return nil
	}
	first, n := 0, 1
	if be32(sfnt, 0) == sigTTCF {
		n = 0
		if c, err := onefont.NumFaces(sfnt); err == nil {
			n = min(c, 64)
		}
		if file.FaceIndex >= 0 {
			first, n = file.FaceIndex, min(n-file.FaceIndex, 1)
		}
	}
	var out []*FontFace
	for i := first; i < first+n; i++ {
		face, err := parseSfntFace(sfnt, i)
		if err != nil {
			continue
		}
		ff := newFontFace(face, FaceOptions{})
		ff.fallback = fallback
		ff.roundUp = f.roundUp
		ff.openInstalledAxes()
		out = append(out, ff)
	}
	return out
}

// coverSystem asks the provider about the characters of text that no face of
// the chain covers and, when it supplies a face, adds it to the fallback
// faces. It reports whether the set of faces changed, so the caller resolves
// the chain again.
func (s *fontSet) coverSystem(text string, c *fontChain, lang string) bool {
	f := s.host
	if f.sys == nil {
		return false
	}
	changed := false
	for _, r := range text {
		if r < 0x80 && r >= 0x20 || unicode.IsSpace(r) || r < 0x20 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		if f.sysAsked[sysAsk{r, lang}] || len(f.sysAsked) >= maxSystemFallbackAsks {
			continue
		}
		if c.anyCovers(r) || f.sysCovers(r) {
			continue
		}
		if f.sysAsked == nil {
			f.sysAsked = map[sysAsk]bool{}
		}
		f.sysAsked[sysAsk{r, lang}] = true
		var file SystemFontFile
		if lf, ok := f.sys.(LanguageFallback); ok {
			file = lf.FallbackFor(r, lang)
		} else {
			file = SystemFontFile{Data: f.sys.Fallback(r), FaceIndex: -1}
		}
		if len(file.Data) == 0 {
			continue
		}
		fs := f.parseSystem(file, true)
		if len(fs) == 0 || len(f.sysFB) >= 256 {
			continue
		}
		added := false
		for _, ff := range fs {
			if ff.Face.GlyphIndex(r) != 0 {
				ff.order = 1<<21 + len(f.sysFB)
				f.sysFB = append(f.sysFB, ff)
				added = true
			}
		}
		if added {
			f.gen++
			changed = true
		}
	}
	return changed
}

// sysCovers reports whether a face the provider already supplied for
// fallback covers r.
func (f *Fonts) sysCovers(r rune) bool {
	for _, ff := range f.sysFB {
		if ff.Face.GlyphIndex(r) != 0 {
			return true
		}
	}
	return false
}

// coverEmoji asks the provider for its colour emoji font the first time text
// that asks for the emoji presentation is shaped, and reports whether it
// added a face, so the caller resolves the chain again.
func (s *fontSet) coverEmoji(text string, st *Style) bool {
	f := s.host
	ce, ok := f.sys.(ColorEmojiFont)
	if !ok || f.emojiAsked {
		return false
	}
	need := false
	for _, r := range text {
		if emojiTrigger(r, st.FontEmoji) {
			need = true
			break
		}
	}
	if !need {
		return false
	}
	need = false
	prev := 0
	for b := range onefont.GraphemeBreaks(text) {
		if pres, _, _ := clusterPresentation(text[prev:b], st.FontEmoji); pres == presEmoji {
			need = true
			break
		}
		prev = b
	}
	if !need {
		return false
	}
	f.emojiAsked = true
	file := ce.ColorEmojiFace()
	if len(file.Data) == 0 {
		return false
	}
	for _, ff := range f.parseSystem(file, true) {
		ff.order = 1<<21 + 1<<16 + len(f.sysEmoji)
		f.sysEmoji = append(f.sysEmoji, ff)
	}
	f.gen++
	return len(f.sysEmoji) > 0
}

// openInstalledAxes widens the weight and width a variable font answers to
// from the one design the operating system lists it at to the range of its
// axes, so the first shaping of bold text sets the wght axis instead of
// drawing the regular design (or faking bold on top of it). Only installed
// fonts do this: a font the host registers keeps the weight it was
// registered with, and an @font-face rule says its own ranges.
func (ff *FontFace) openInstalledAxes() {
	for _, ax := range ff.varAxes {
		if !(ax.Max > ax.Min) {
			continue
		}
		switch ax.Tag.String() {
		case "wght":
			ff.wMin, ff.wMax, ff.autoWeight = float64(ax.Min), float64(ax.Max), true
			ff.fileBold = false
		case "wdth":
			ff.sMin, ff.sMax = float64(ax.Min), float64(ax.Max)
		}
	}
	ff.sync()
}
