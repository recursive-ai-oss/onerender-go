// Package render is the happy path of onerender: HTML and CSS in, pixels, a
// PNG file or a tagged PDF out, in one call.
//
// It is built only on the public low level (a [onerender.Page] loaded from a
// document, its display list, and [raster]) and adds the default fonts, which
// the low-level packages never link. A program that draws display lists of its
// own imports [raster] or [recursiveai.org/go/onerender/pdf] and leaves this
// package, and its 7 MB of fonts, out.
//
// # Entry points
//
//   - [HTML] renders a page into an [image.NRGBA];
//   - [PNG] renders and writes a PNG file;
//   - [Pages] paginates the document and renders every page;
//   - [PDF] paginates the document and writes it as a tagged PDF file, and
//     [PDFBytes] returns the file in memory.
//
// Each has a ...Context twin that stops when its context is done.
//
// # Options
//
// [Options] is a plain struct passed by value; its zero value renders a 1280
// by 720 CSS px viewport at scale 1 on white with every font package the
// program links. Resources the document names go through [Options.Resources]
// only; nothing is fetched, and relative references resolve against
// [Options.BaseURL] before the resolver is asked, the same for style sheets,
// images and fonts. Anything left out or approximated (a missing image, a
// character no font has) is reported through [Options.Diagnose].
//
// # Text encoding
//
// The html argument is a Go string, so it is UTF-8: it is parsed as UTF-8
// whatever a <meta charset> says, and a document with no charset is not
// guessed to be windows-1252.
//
// # Concurrency
//
// The functions share no state and may be called from many goroutines.
// Options values, and the Fonts and Resources they hold, must not be changed
// during a call.
package render

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts" // the default fonts register themselves
	"recursiveai.org/go/onerender/raster"
)

// Options configure [HTML], [PNG] and [Pages]. The zero value renders a 1280
// by 720 CSS px viewport at scale 1 on white with the default fonts.
type Options struct {
	// Width and Height are the viewport in CSS px (default 1280 by 720). The
	// image is Width*DevicePixelRatio by Height*DevicePixelRatio device
	// pixels, each rounded up. [Pages] sizes its images by the pages instead.
	Width, Height float64
	// DevicePixelRatio is device pixels per CSS px (default 1).
	DevicePixelRatio float64
	// Fonts supplies the faces. Nil means every font package linked into the
	// program: the default Liberation, Carlito and Caladea families, and any
	// opt-in script, CJK or emoji package the program imports. A library
	// should pass an explicit set built with [onerender.NewFonts] instead, so
	// the program's other imports do not change its output.
	Fonts *onerender.Fonts
	// Resources returns the bytes a url names (images, style sheets, web
	// fonts); nil resolves only data: URLs. Nothing is fetched. Each address
	// is asked for as an absolute URL once BaseURL is set. A call renders once
	// and waits for nothing: an address the resolver (or ImageSource) refuses
	// is missing, there being no "not yet" here as [onerender.Options].Pending
	// gives a [onerender.Page].
	Resources onerender.Resolver
	// Documents returns the HTML source of the document an iframe, object or
	// embed names, by absolute address; see [onerender.DocumentResolver]. Nil
	// shows only srcdoc and data: documents.
	Documents onerender.DocumentResolver
	// Charset is the encoding of the html and css strings, by any label of
	// the Encoding Standard ("windows-1252", "shift_jis"). It is certain, as
	// a transport charset is: a meta element cannot change it. Empty means
	// UTF-8, which is what a Go string holds. An unknown label is ignored, so
	// the document's own meta declaration decides, then windows-1252.
	Charset string
	// Language is the language of the document when its root element has no
	// lang attribute, as a Content-Language header would give it: a BCP 47
	// tag such as "fr". It decides :lang() matching and hyphenation, and is
	// the language the PDF writer records. A lang attribute on the root wins.
	Language string
	// BaseURL is the address relative references resolve against; a base
	// element with an href in the document changes it. Empty means
	// references go to Resources as written.
	BaseURL string
	// Images are decoded images by address. They answer for their address
	// before ImageSource and Resources are asked.
	Images map[string]image.Image
	// Background is what shows where the page paints no background (default
	// opaque white).
	Background color.Color
	// Print evaluates media queries for print instead of screen. [Pages]
	// always does.
	Print bool
	// DarkScheme makes the page prefer a dark colour scheme: it answers
	// prefers-color-scheme and decides light-dark() and system colours for a
	// page that opts in with color-scheme. A page that does not opt in stays
	// light.
	DarkScheme bool
	// ReducedMotion makes the page prefer reduced motion: it answers
	// prefers-reduced-motion, which pages use to switch their transitions
	// and animations off.
	ReducedMotion bool
	// Scripting says the host runs scripts, so a canvas is a replaced
	// element of its bitmap size; off (the default) it renders its fallback
	// content.
	Scripting bool
	// Environment gives the values env() reads (CSS Environment Variables 1),
	// such as "safe-area-inset-top": "44px"; see [onerender.Options].Environment.
	// [Pages] and [PDF] paginate under the same values.
	Environment map[string]string
	// Time is the animation clock in ms at which the page is drawn (default
	// 0): transitions and animations the document declares have run for that
	// long. Negative, infinite and NaN values mean 0.
	Time float64
	// ImageSource, when set, is asked for every image address the document
	// names before Resources is; see [onerender.ImageInfo]. A source that
	// answers with pixels is drawn; one that answers with only a handle draws
	// nothing here, as the image's pixels are not known.
	ImageSource func(address string) (onerender.ImageInfo, bool)
	// SystemFonts, when set and Fonts is nil, supplies installed fonts to
	// the default fonts lazily; a Fonts you pass sets its own provider with
	// [onerender.Fonts.SetSystemFonts].
	SystemFonts onerender.SystemFonts
	// ClassicScrollbars shows scrollbars in scroll containers and on the
	// document, taking their room from the content; by default none are
	// shown (nobody scrolls a picture).
	ClassicScrollbars bool
	// XML parses the document as XHTML: element and attribute names keep
	// their case, so a type selector matches only the name as written (CSS
	// Selectors 4 section 6.1). The default is an HTML document.
	XML bool
	// Limits bound the work done on the document; the zero value means
	// [onerender.DefaultLimits].
	Limits onerender.Limits
	// Diagnose, when set, hears about everything left out or approximated:
	// the page's diagnostics in the order raised (missing resources, glyphs
	// no font has, values that could not be used) and the rasterizer's. It
	// is called from the calling goroutine after the work is done, and never
	// changes the pixels.
	Diagnose func(onerender.Diagnostic)
}

func (o *Options) dpr() float64 {
	if !(o.DevicePixelRatio > 0) {
		return 1
	}
	return math.Min(o.DevicePixelRatio, onerender.MaxDevicePixelRatio)
}

// HTML lays out html with the extra author style sheet css (either may be
// empty) and draws it: the one-call render of a document. css is added after
// the document's own sheets, so it wins ties of specificity.
//
// Malformed HTML and CSS are repaired as browsers do; an error means a limit
// stopped the work (it matches [onerender.ErrLimit]) or the document has no
// root.
func HTML(html, css string, o Options) (*image.NRGBA, error) {
	return HTMLContext(context.Background(), html, css, o)
}

// HTMLContext is [HTML] that stops when ctx is done and returns the context's
// error. A nil ctx never cancels. Parsing is bounded by [Options.Limits]; loading,
// layout, painting and drawing poll ctx, and once it is done the resolvers
// in [Options] are no longer asked.
func HTMLContext(ctx context.Context, html, css string, o Options) (*image.NRGBA, error) {
	p, err := load(ctx, html, css, o)
	if err != nil {
		return nil, err
	}
	l := onerender.NewDisplayList()
	if err := p.PaintContext(ctx, l, onerender.PaintOptions{}); err != nil {
		return nil, err
	}
	vw, vh := p.Viewport()
	dpr := o.dpr()
	img, err := raster.RenderContext(ctx, l, int(math.Ceil(vw*dpr)), int(math.Ceil(vh*dpr)), o.rasterOptions(dpr, p))
	if err != nil {
		return nil, err
	}
	o.report(p)
	return img, nil
}

// PNG renders like [HTML] and writes the image to w as a PNG file.
func PNG(w io.Writer, html, css string, o Options) error {
	return PNGContext(context.Background(), w, html, css, o)
}

// PNGContext is [PNG] that stops when ctx is done. Nothing is written to w
// when the render is cancelled or fails.
func PNGContext(ctx context.Context, w io.Writer, html, css string, o Options) error {
	img, err := HTMLContext(ctx, html, css, o)
	if err != nil {
		return err
	}
	return raster.EncodePNG(w, img)
}

// Pages paginates the document as print media (CSS Paged Media 3) and renders
// each page into its own image, in order: the page box with its margin boxes,
// borders and background, at [Options.DevicePixelRatio]. po sets the page size
// and margins used where the document's @page rules set none; its zero value
// is A4 with no margin. A document that needs more than po.MaxPages pages ends
// on the last one and [Options.Diagnose] hears a limit-exceeded diagnostic
// ([onerender.PagedDocument.Truncated] on the page API); [PDF] refuses such a
// document instead.
//
// Every page is a full image held in memory (about 3.6 MB for an A4 page at a
// pixel ratio of 1), and the default bound is high, so a caller printing HTML
// it does not control should set po.MaxPages.
func Pages(html, css string, o Options, po onerender.PagedOptions) ([]*image.NRGBA, error) {
	return PagesContext(context.Background(), html, css, o, po)
}

// PagesContext is [Pages] that stops when ctx is done.
func PagesContext(ctx context.Context, html, css string, o Options, po onerender.PagedOptions) ([]*image.NRGBA, error) {
	o.Print = true
	p, err := load(ctx, html, css, o)
	if err != nil {
		return nil, err
	}
	doc, err := p.PaginateContext(ctx, po)
	if err != nil {
		return nil, err
	}
	dpr := o.dpr()
	ro := o.rasterOptions(dpr, p)
	out := make([]*image.NRGBA, 0, len(doc.Pages))
	l := onerender.NewDisplayList()
	for i, pb := range doc.Pages {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if err := doc.PaintPage(l, i, onerender.PaintOptions{}); err != nil {
			return nil, err
		}
		img, err := raster.RenderContext(ctx, l, int(math.Ceil(pb.PrintSize()[0]*dpr)), int(math.Ceil(pb.PrintSize()[1]*dpr)), ro)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	o.report(p)
	return out, nil
}

func (o *Options) rasterOptions(dpr float64, p *onerender.Page) raster.Options {
	return raster.Options{DevicePixelRatio: dpr, Background: o.Background, Images: p, Diagnose: o.Diagnose}
}

// report hands the page's diagnostics to the caller.
func (o *Options) report(p *onerender.Page) {
	if o.Diagnose == nil {
		return
	}
	for _, d := range p.Diagnostics() {
		o.Diagnose(d)
	}
}

func load(ctx context.Context, html, css string, o Options) (*onerender.Page, error) {
	p, _, err := loadDoc(ctx, html, css, o)
	return p, err
}

// loadDoc is load that also returns the parsed document.
func loadDoc(ctx context.Context, html, css string, o Options) (*onerender.Page, *onehtml.Document, error) {
	if css != "" {
		html += "<style>" + strings.ReplaceAll(css, "</", `<\/`) + "</style>"
	}
	charset := o.Charset
	if charset == "" {
		charset = "utf-8"
	}
	doc, err := onehtml.ParseBytes([]byte(html), onehtml.WithEncoding(charset), onehtml.WithXML(o.XML), onehtml.WithScripting(o.Scripting))
	if err != nil {
		return nil, nil, fmt.Errorf("render: %w", err)
	}
	if lang := strings.TrimSpace(o.Language); lang != "" {
		if root := doc.DocumentElement(); root.Valid() {
			if _, ok := root.Get("lang"); !ok {
				ed := doc.Edit()
				if ed.SetAttribute(root, "lang", lang) == nil {
					doc = ed.Commit().New
				}
			}
		}
	}
	fonts := o.Fonts
	if fonts == nil {
		fonts = onerender.NewRegisteredFonts()
		if o.SystemFonts != nil {
			fonts.SetSystemFonts(o.SystemFonts)
		}
	}
	// The page reads the base address and the resolver from its options for
	// every route (style sheets, images, fonts), so they are given once here.
	p := onerender.NewPage(onerender.Options{
		Width: o.Width, Height: o.Height, DevicePixelRatio: o.dpr(),
		Fonts: fonts, Resources: o.Resources, Documents: o.Documents, BaseURL: o.BaseURL, Images: o.Images,
		Print: o.Print, DarkScheme: o.DarkScheme, ReducedMotion: o.ReducedMotion,
		Scripting: o.Scripting, ImageSource: o.ImageSource, Limits: o.Limits,
		Scrollbars: scrollbarMode(o.ClassicScrollbars), Environment: o.Environment,
	})
	if err := p.LoadDocumentContext(ctx, doc); err != nil {
		if ctx != nil && ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, fmt.Errorf("render: %w", err)
	}
	if err := p.LayoutContext(ctx); err != nil {
		return nil, nil, err
	}
	if t := o.Time; t > 0 && !math.IsInf(t, 0) {
		p.SetTime(t)
		if err := p.LayoutContext(ctx); err != nil {
			return nil, nil, err
		}
	}
	return p, doc, nil
}

func scrollbarMode(classic bool) onerender.ScrollbarMode {
	if classic {
		return onerender.ScrollbarsClassic
	}
	return onerender.ScrollbarsHidden
}
