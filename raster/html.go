package raster

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts" // the default fonts register themselves
)

// HTMLOptions configure [RenderHTML] and [RenderPNG]. The zero value renders
// a 1280 by 720 CSS px viewport at scale 1 on white with the default fonts.
type HTMLOptions struct {
	// Width and Height are the viewport in CSS px (default 1280 by 720). The
	// image is Width*DevicePixelRatio by Height*DevicePixelRatio device
	// pixels, each rounded up.
	Width, Height float64
	// DevicePixelRatio is device pixels per CSS px (default 1).
	DevicePixelRatio float64
	// Fonts supplies the faces. Nil means every font package linked into the
	// program: the default Liberation, Carlito and Caladea families, and any
	// opt-in script, CJK or emoji package the program imports.
	Fonts *onerender.Fonts
	// Resources returns the bytes a url names (images, style sheets, web
	// fonts); nil resolves only data: URLs. Nothing is fetched.
	Resources func(url string) ([]byte, bool)
	// BaseURL is the address relative references resolve against.
	BaseURL string
	// Background is what shows where the page paints no background (default
	// opaque white).
	Background color.Color
	// Print evaluates media queries for print instead of screen.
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
}

// RenderHTML lays out html with the extra author style sheet css (either may
// be empty) and draws it: the one-call render of a document. css is added
// after the document's own sheets, so it wins ties of specificity.
//
// Malformed HTML and CSS are repaired as browsers do; an error means a limit
// stopped the work (a wrapped [ErrLimit]) or the document has no root.
func RenderHTML(html, css string, o *HTMLOptions) (*image.NRGBA, error) {
	if o == nil {
		o = &HTMLOptions{}
	}
	p, err := loadHTML(html, css, o)
	if err != nil {
		return nil, err
	}
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLimit, err)
	}
	vw, vh := p.Viewport()
	dpr := o.dpr()
	return Render(l, int(math.Ceil(vw*dpr)), int(math.Ceil(vh*dpr)), &Options{DevicePixelRatio: dpr, Background: o.Background, Images: p})
}

// RenderPNG renders like [RenderHTML] and writes the image to w as a PNG file.
func RenderPNG(w io.Writer, html, css string, o *HTMLOptions) error {
	img, err := RenderHTML(html, css, o)
	if err != nil {
		return err
	}
	return EncodePNG(w, img)
}

// EncodePNG writes any image to w as a PNG file through oneimage.
func EncodePNG(w io.Writer, img image.Image) error {
	return oneimage.EncodePNG(w, img, nil)
}

func (o *HTMLOptions) dpr() float64 {
	if !(o.DevicePixelRatio > 0) {
		return 1
	}
	return math.Min(o.DevicePixelRatio, onerender.MaxDevicePixelRatio)
}

func loadHTML(html, css string, o *HTMLOptions) (*onerender.Page, error) {
	if css != "" {
		html += "<style>" + strings.ReplaceAll(css, "</", `<\/`) + "</style>"
	}
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		return nil, fmt.Errorf("raster: %w", err)
	}
	fonts := o.Fonts
	if fonts == nil {
		fonts = onerender.NewRegisteredFonts()
		if o.SystemFonts != nil {
			fonts.SetSystemFonts(o.SystemFonts)
		}
	}
	p := onerender.NewPage(onerender.Options{
		Width: o.Width, Height: o.Height, DevicePixelRatio: o.dpr(),
		Fonts: fonts, Resources: o.Resources, Print: o.Print, DarkScheme: o.DarkScheme,
		ReducedMotion: o.ReducedMotion, ImageSource: o.ImageSource,
		Scrollbars: scrollbarMode(o.ClassicScrollbars),
	})
	var so []onehtml.StyleOption
	if o.BaseURL != "" {
		so = append(so, onehtml.WithBaseURL(o.BaseURL))
	}
	if o.Resources != nil {
		so = append(so, onehtml.WithStylesheetResolver(o.Resources))
	}
	if err := p.LoadDocument(doc, so...); err != nil {
		return nil, fmt.Errorf("raster: %w", err)
	}
	p.Layout()
	if t := o.Time; t > 0 && !math.IsInf(t, 0) {
		p.SetTime(t)
		p.Layout()
	}
	return p, nil
}

func scrollbarMode(classic bool) onerender.ScrollbarMode {
	if classic {
		return onerender.ScrollbarsClassic
	}
	return onerender.ScrollbarsHidden
}
