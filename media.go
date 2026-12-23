package onerender

import (
	"maps"
	"reflect"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onehtml/css"
)

// Contrast is the value of the prefers-contrast media feature (Media Queries
// 5 section 11.3).
type Contrast string

// The values of prefers-contrast. The zero value is no preference.
const (
	ContrastNoPreference Contrast = ""
	ContrastMore         Contrast = "more"
	ContrastLess         Contrast = "less"
	ContrastCustom       Contrast = "custom"
)

// PointerKind is the value of the pointer and any-pointer media features.
// The zero value is a fine pointer, as on a desktop.
type PointerKind string

// The values of pointer and any-pointer.
const (
	PointerFine   PointerKind = ""
	PointerCoarse PointerKind = "coarse"
	PointerNone   PointerKind = "none"
)

// MediaFeatures are the user-preference and interaction media features a host
// tells the page about (Media Queries 5 sections 11 and 12). The zero value
// is a desktop with the light scheme and no preferences: a fine pointer that
// can hover, 8-bit colour. The viewport size, the resolution and the media
// type are not here: [Options] and [Page.SetViewport] own them.
type MediaFeatures struct {
	// DarkScheme is prefers-color-scheme: dark. It also selects the dark side
	// of light-dark() and the dark look of controls that ask for it.
	DarkScheme bool
	// ReducedMotion is prefers-reduced-motion: reduce.
	ReducedMotion bool
	// ReducedTransparency is prefers-reduced-transparency: reduce.
	ReducedTransparency bool
	// ReducedData is prefers-reduced-data: reduce.
	ReducedData bool
	// Contrast is prefers-contrast.
	Contrast Contrast
	// ForcedColors is forced-colors: active (CSS Color Adjust 1 section 3).
	// It is forced colors mode end to end: rules gated by the media feature
	// match, an element whose forced-color-adjust is auto computes every colour
	// that is not a system colour to one, shadows and background images go,
	// and native controls and focus rings draw with the system colours.
	ForcedColors bool
	// SystemColors replaces system colours by keyword (CSS Color 4 section
	// 6.2, "Canvas", "CanvasText", "Highlight", "ButtonFace" and the like, in
	// any letter case) with a CSS colour such as "#202124". Entries that do
	// not parse or name no system colour are ignored. It works with or without
	// ForcedColors; in forced colors mode the keywords it leaves out take the
	// emulation palettes of CSS Color Adjust 1 section 5.2, light or dark by
	// DarkScheme.
	SystemColors map[string]string
	// NoHover and NoAnyHover make hover and any-hover "none".
	NoHover, NoAnyHover bool
	// Pointer and AnyPointer are the pointer and any-pointer features.
	Pointer, AnyPointer PointerKind
	// ColorBits is the bits per colour component the color feature reads; zero
	// means 8. Monochrome makes the display monochrome.
	ColorBits  int
	Monochrome bool

	// anyPointers is the set of device accuracies from Options.InputDevices,
	// zero when none was given.
	anyPointers uint8
}

// equal reports whether two sets of features are the same.
func (m MediaFeatures) equal(o MediaFeatures) bool {
	if len(m.SystemColors) == 0 {
		m.SystemColors = nil
	}
	if len(o.SystemColors) == 0 {
		o.SystemColors = nil
	}
	return reflect.DeepEqual(m, o)
}

// mediaOf returns the features the options describe: Media when set, else
// the DarkScheme and ReducedMotion flags alone.
func (o *Options) mediaOf() MediaFeatures {
	m := MediaFeatures{DarkScheme: o.DarkScheme, ReducedMotion: o.ReducedMotion}
	if o.Media != nil {
		m = *o.Media
	}
	if o.InputDevices != nil {
		m.AnyPointer, m.NoAnyHover = o.InputDevices.anyPointer(), !o.InputDevices.AnyHover
		m.anyPointers = uint8(o.InputDevices.Pointers)
	}
	return m
}

// Media returns the media features the page is evaluated against now.
func (p *Page) Media() MediaFeatures { return p.opts.mediaOf() }

// styleMedia copies the features into a cascade context.
func (m MediaFeatures) styleMedia(ctx *onehtml.StyleContext) {
	ctx.DarkScheme, ctx.ReducedMotion = m.DarkScheme, m.ReducedMotion
	ctx.ReducedTransparency, ctx.ReducedData = m.ReducedTransparency, m.ReducedData
	ctx.Contrast = onehtml.Contrast(m.Contrast)
	ctx.ForcedColors, ctx.ApplyForcedColors = m.ForcedColors, m.ForcedColors
	if len(m.SystemColors) > 0 {
		styleLists(ctx).SystemColors = m.SystemColors
	}
	ctx.NoHover, ctx.NoAnyHover = m.NoHover, m.NoAnyHover
	ctx.Pointer, ctx.AnyPointer = onehtml.PointerKind(m.Pointer), onehtml.PointerKind(m.AnyPointer)
	ctx.AnyPointers = onehtml.PointerCapabilities(m.anyPointers)
	ctx.ColorBits, ctx.Monochrome = m.ColorBits, m.Monochrome
}

// cssEnv is the environment the page's own condition checks (@font-face and
// @page rules) read.
func (p *Page) cssEnv() css.Environment {
	m := p.opts.mediaOf()
	env := css.Environment{
		Print: p.opts.Print, Width: p.opts.Width, Height: p.opts.Height, DevicePixelRatio: p.opts.DevicePixelRatio,
		ReducedMotion: m.ReducedMotion, ReducedTransparency: m.ReducedTransparency, ReducedData: m.ReducedData,
		ForcedColors: m.ForcedColors, ColorBits: m.ColorBits, Monochrome: m.Monochrome,
		Pointer: string(m.Pointer), AnyPointer: string(m.AnyPointer),
		AnyFine: m.anyPointers&uint8(PointerCapFine) != 0, AnyCoarse: m.anyPointers&uint8(PointerCapCoarse) != 0,
	}
	switch m.Contrast {
	case ContrastMore, ContrastLess, ContrastCustom:
		env.Contrast = string(m.Contrast)
	default:
		env.Contrast = "no-preference"
	}
	if m.DarkScheme {
		env.ColorScheme = "dark"
	}
	if m.NoHover {
		env.Hover = "none"
	}
	if m.NoAnyHover {
		env.AnyHover = "none"
	}
	return env
}

// SetMedia replaces the media features the page is evaluated against, as
// [Page.SetViewport] replaces the viewport: the document, listeners, focus,
// hover and form state, scroll positions and node identities stay, and the
// cascade runs again so that rules gated by a media condition, the color
// scheme and light-dark() follow. Equal features change nothing. The result
// equals a page made with the same features in [Options.Media].
func (p *Page) SetMedia(m MediaFeatures) {
	if m.equal(p.opts.mediaOf()) {
		return
	}
	m.SystemColors = maps.Clone(m.SystemColors)
	p.opts.Media = &m
	p.mediaChanged()
}

// mediaChanged applies the features in the options to a page that already
// has a document.
func (p *Page) mediaChanged() {
	m := p.opts.mediaOf()
	p.classes = nil // shared styles embed the old scheme
	// What controls and generated content read from the options changed with them.
	p.tree.shapeGen++
	p.opts.DarkScheme, p.opts.ReducedMotion = m.DarkScheme, m.ReducedMotion
	if p.doc != nil && p.styles != nil {
		p.applyViewport()
	} else {
		p.refreshFontFaces()
	}
	if p.rootBox != nil {
		p.rootBox.markDirty()
	}
	p.tree.dirty = true
	p.reselectPictures()
	p.evalWatches()
}

// MediaWatch is the answer to a media query that stays up to date
// (CSSOM View section 4.2, matchMedia). Make one with [Page.MatchMedia].
type MediaWatch struct {
	p       *Page
	list    css.MediaQueryList
	matches bool
	fn      func(matches bool)
	closed  bool
}

// MatchMedia evaluates a media query list against the page's viewport,
// resolution, media type and [MediaFeatures]. An invalid query never matches,
// as the standard says. The watch keeps answering as the environment
// changes: [Page.SetMedia], [Page.SetViewport] and a new document re-evaluate
// it (and [Page.Resize]), and when the answer flips the function set with [MediaWatch.OnChange]
// is called once, after the page has restyled. Close releases the watch.
//
// The watch is never nil. Past [Limits].MaxMediaWatches open watches it is
// closed, never matches, and the error matches [ErrLimit]; no other error is
// returned.
func (p *Page) MatchMedia(query string) (*MediaWatch, error) {
	w := &MediaWatch{p: p}
	list, err := css.ParseMediaQueries(query)
	if err != nil {
		w.closed = true
		return w, nil
	}
	if len(p.watches) >= p.limits.MaxMediaWatches {
		w.closed = true
		return w, &limitError{"onerender: too many media watches"}
	}
	w.list = list
	w.matches = list.Matches(p.cssEnv())
	p.watches = append(p.watches, w)
	return w, nil
}

// Matches reports whether the query matches now.
func (w *MediaWatch) Matches() bool { return w.matches }

// OnChange sets the function called with the new answer when it flips; nil
// removes it.
func (w *MediaWatch) OnChange(fn func(matches bool)) { w.fn = fn }

// Close stops the watch and frees its slot. It is safe to call twice.
func (w *MediaWatch) Close() {
	if w.closed {
		return
	}
	w.closed, w.fn = true, nil
	for i, o := range w.p.watches {
		if o == w {
			w.p.watches = append(w.p.watches[:i], w.p.watches[i+1:]...)
			return
		}
	}
}

// evalWatches re-evaluates the open watches and reports the flips, in the
// order the watches were made.
func (p *Page) evalWatches() {
	if len(p.watches) == 0 {
		return
	}
	env := p.cssEnv()
	var flipped []*MediaWatch
	for _, w := range p.watches {
		if m := w.list.Matches(env); m != w.matches {
			w.matches = m
			flipped = append(flipped, w)
		}
	}
	for _, w := range flipped {
		if w.fn != nil && !w.closed {
			w.fn(w.matches)
		}
	}
}
