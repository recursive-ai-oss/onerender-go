package onerender

import (
	"hash/maphash"
	"sync"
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

// systemCache holds what the provider has answered. Pages used on different
// goroutines share it, so it locks, and it calls the provider one call at a
// time. It holds answers only: which of them a page draws with, and in what
// order, is the page's own (see pageFonts), so that sharing a [Fonts] changes
// nothing about a page.
type systemCache struct {
	mu     sync.Mutex
	family map[string][]*FontFace // nil for a family that is not installed
	asked  map[sysAsk][]*FontFace // the faces with a glyph for the character
	files  map[sysFile][]*FontFace
	seed   maphash.Seed
	emoji  []*FontFace
	// emojiAsked says the colour emoji font has been asked for.
	emojiAsked bool
}

// sysFile identifies a fallback file by its content, so that a file the
// provider gives for many characters is read and kept once.
type sysFile struct {
	size, face int
	sum        uint64
}

// roundLineMetrics sets the rounding of the faces already read.
func (c *systemCache) roundLineMetrics(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	round := func(faces []*FontFace) {
		for _, ff := range faces {
			ff.roundUp = on
		}
	}
	for _, fs := range c.family {
		round(fs)
	}
	for _, fs := range c.files {
		round(fs)
	}
	round(c.emoji)
}

// pageFonts is the installed fonts one page has taken for fallback, in the
// order its own text asked for them.
type pageFonts struct {
	from       *systemCache // the provider's cache they came from
	fallback   []*FontFace
	emoji      []*FontFace
	asked      map[sysAsk]bool
	emojiAsked bool
	// added counts the times faces were taken; it never goes back.
	added int
}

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
// The answers are kept in the Fonts, and pages that share it may be used at
// the same time: the provider is called from the goroutine of whichever page
// needs an answer first, one call at a time, so it need not be safe for
// concurrent use. Which fallback faces a page draws with, and their order,
// depend on that page's text alone.
func (f *Fonts) SetSystemFonts(s SystemFonts) {
	f.sys, f.sysCache = s, nil
	if s != nil {
		f.sysCache = &systemCache{seed: maphash.MakeSeed()}
	}
	f.gen++
}

// systemFaces returns the faces the provider has for a family (lower-cased
// key), asking once per name.
func (f *Fonts) systemFaces(key string) []*FontFace {
	if f.sys == nil {
		return nil
	}
	c := f.sysCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if fs, ok := c.family[key]; ok {
		return fs
	}
	if c.family == nil {
		c.family = map[string][]*FontFace{}
	}
	var out []*FontFace
	if len(c.family) < MaxFontFaces {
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
		c.family[key] = out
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

// pageSystem returns the page's own record of installed fonts, started again
// when the provider changed.
func (s *fontSet) pageSystem() *pageFonts {
	if s.sys.from != s.host.sysCache {
		s.sys = pageFonts{from: s.host.sysCache, added: s.sys.added}
	}
	return &s.sys
}

// coverSystem asks about the characters of text that no face of the chain
// covers and, when the provider supplies a face, adds it to the page's
// fallback faces. It reports whether the set of faces changed, so the caller
// resolves the chain again.
func (s *fontSet) coverSystem(text string, c *fontChain, lang string) bool {
	f := s.host
	if f.sys == nil {
		return false
	}
	page := s.pageSystem()
	changed := false
	for _, r := range text {
		if r < 0x80 && r >= 0x20 || unicode.IsSpace(r) || r < 0x20 || (r >= 0x7f && r < 0xa0) {
			continue
		}
		ask := sysAsk{r, lang}
		if page.asked[ask] || len(page.asked) >= maxSystemFallbackAsks {
			continue
		}
		if c.anyCovers(r) || facesCover(page.fallback, r) {
			continue
		}
		if page.asked == nil {
			page.asked = map[sysAsk]bool{}
		}
		page.asked[ask] = true
		fs := f.systemFallback(ask)
		if len(fs) == 0 || len(page.fallback) >= 256 {
			continue
		}
		page.fallback = append(page.fallback, fs...)
		changed = true
	}
	if changed {
		s.facesAdded()
	}
	return changed
}

// facesAdded drops the chains resolved before the page took more faces.
func (s *fontSet) facesAdded() {
	s.sys.added++
	s.forgetChains()
}

// systemFallback returns the faces of the provider's answer for a character
// that have a glyph for it, asking the first time only. The bound on how many
// characters are asked about is shared by the pages of one [Fonts].
func (f *Fonts) systemFallback(ask sysAsk) []*FontFace {
	c := f.sysCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if fs, ok := c.asked[ask]; ok {
		return fs
	}
	if len(c.asked) >= maxSystemFallbackAsks {
		return nil
	}
	var file SystemFontFile
	if lf, ok := f.sys.(LanguageFallback); ok {
		file = lf.FallbackFor(ask.r, ask.lang)
	} else {
		file = SystemFontFile{Data: f.sys.Fallback(ask.r), FaceIndex: -1}
	}
	var out []*FontFace
	if len(file.Data) > 0 {
		k := sysFile{len(file.Data), file.FaceIndex, maphash.Bytes(c.seed, file.Data)}
		fs, ok := c.files[k]
		if !ok {
			fs = f.parseSystem(file, true)
			if c.files == nil {
				c.files = map[sysFile][]*FontFace{}
			}
			c.files[k] = fs
		}
		for _, ff := range fs {
			if ff.Face.GlyphIndex(ask.r) != 0 {
				out = append(out, ff)
			}
		}
	}
	if c.asked == nil {
		c.asked = map[sysAsk][]*FontFace{}
	}
	c.asked[ask] = out
	return out
}

// facesCover reports whether one of the faces has a glyph for r.
func facesCover(faces []*FontFace, r rune) bool {
	for _, ff := range faces {
		if ff.Face.GlyphIndex(r) != 0 {
			return true
		}
	}
	return false
}

// coverEmoji takes the provider's colour emoji font for the page the first
// time it shapes text that asks for the emoji presentation, and reports
// whether it added a face, so the caller resolves the chain again.
func (s *fontSet) coverEmoji(text string, st *Style) bool {
	f := s.host
	ce, ok := f.sys.(ColorEmojiFont)
	if !ok {
		return false
	}
	page := s.pageSystem()
	if page.emojiAsked {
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
	page.emojiAsked = true
	if page.emoji = f.systemEmoji(ce); len(page.emoji) == 0 {
		return false
	}
	s.facesAdded()
	return true
}

// systemEmoji returns the faces of the installed colour emoji font, asking
// for it once.
func (f *Fonts) systemEmoji(ce ColorEmojiFont) []*FontFace {
	c := f.sysCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.emojiAsked {
		c.emojiAsked = true
		if file := ce.ColorEmojiFace(); len(file.Data) > 0 {
			c.emoji = f.parseSystem(file, true)
		}
	}
	return c.emoji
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
