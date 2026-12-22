package pdf

import (
	"errors"
	"fmt"
	"math"
	"time"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Errors of the package. Every error a function returns wraps one of these,
// [onerender.ErrInvalidArgument] or [onerender.ErrLimit], or is the context's
// error when the caller cancelled, or is the error the destination returned
// when writing to it failed.
var (
	// ErrRender means the document could not be written as asked: it needs
	// more pages than [Options.MaxPages], or it cannot satisfy the profile
	// that was requested.
	ErrRender = errors.New("pdf: the document cannot be rendered as asked")
	// ErrProfile is the part of [ErrRender] that names a conformance profile
	// the document does not meet (PDF/UA-1 needs a title and tagged output,
	// for example). An error that matches ErrProfile also matches ErrRender.
	ErrProfile = fmt.Errorf("%w: profile not met", ErrRender)
	// ErrMaxPages is raised when the document would need more pages than
	// [Options.MaxPages]. An error that matches ErrMaxPages also matches
	// ErrRender and [onerender.ErrLimit].
	ErrMaxPages = fmt.Errorf("%w: page limit reached: %w", ErrRender, onerender.ErrLimit)
	// ErrFinished is returned by a [Writer] used after Finish.
	ErrFinished = errors.New("pdf: the writer is finished")
)

// Profile selects the conformance claims a file makes. The zero value makes
// none. Profiles combine: PDFUA1 | PDFA2a claims both.
type Profile uint8

// The profiles.
const (
	// PDFUA1 claims PDF/UA-1 (ISO 14289-1): the file is tagged, has a
	// language and a title that the viewer shows, and embeds every font.
	PDFUA1 Profile = 1 << iota
	// PDFA2a claims PDF/A-2a (ISO 19005-2, level A): tagged, a language, an
	// sRGB output intent, XMP metadata and every font embedded. The other
	// PDF/A levels (2b, 2u) are not offered.
	PDFA2a
)

// LinkPolicy chooses which hyperlinks become link annotations. The text of a
// link stays a Link element in the structure tree whichever is chosen.
type LinkPolicy uint8

// The link policies.
const (
	// LinksAll (the default) makes an annotation for every external address
	// and every in-document anchor the writer knows a position for.
	LinksAll LinkPolicy = iota
	// LinksWeb keeps in-document anchors and the http, https, mailto and tel
	// addresses.
	LinksWeb
	// LinksInternalOnly keeps only in-document anchors.
	LinksInternalOnly
	// LinksNone makes no link annotations.
	LinksNone
)

// Metadata is the document information. Every field is optional; an empty one
// is left out of the file.
type Metadata struct {
	Title, Author, Subject, Keywords string
	// Creator names the program that made the source document. Producer
	// is always written as "onerender".
	Creator string
	// Language is the document language as a BCP 47 tag, written as /Lang.
	// The happy path fills it from the html element's lang attribute when
	// empty.
	Language string
	// Created is the creation date. The zero time writes none: output never
	// reads a clock, so the same input gives the same bytes.
	Created time.Time
	// DocumentID is the first file identifier, any non-empty byte string
	// (16 bytes is customary). Empty derives one from the file's content.
	DocumentID []byte
}

// PageSetup is a page size and margins in CSS px (96 per inch). Each edge is
// from 4 to 14400 px, margins are not negative and must leave some content
// area.
type PageSetup struct {
	Width, Height float64
	// Margin is top, right, bottom, left.
	Margin [4]float64
}

// The common paper sizes with 48 px margins. They are values to copy from:
// the defaults of this package do not read them, so changing one affects only
// the code that uses it.
var (
	// A4 is 210 by 297 mm.
	A4 = defaultPage
	// Letter is 8.5 by 11 inches.
	Letter = PageSetup{Width: 816, Height: 1056, Margin: [4]float64{48, 48, 48, 48}}
)

// defaultPage is the page used where no setup is given: A4 with 48 px
// margins. It is never written to.
var defaultPage = PageSetup{Width: 793.7007874015748, Height: 1122.5196850393702, Margin: [4]float64{48, 48, 48, 48}}

// Limits of the writer.
const (
	// MaxPageEdge is the largest page width or height in CSS px; a page is
	// at most 10800 pt, inside the 14400 pt the PDF specification allows.
	MaxPageEdge = 14400
	// MinPageEdge is the smallest page width or height in CSS px: 3 pt, the
	// least ISO 32000-1 Annex C allows.
	MinPageEdge = 4
	// DefaultMaxPages is the default [Options.MaxPages].
	DefaultMaxPages = 100000
	// MinRasterDPI and MaxRasterDPI bound [Options.RasterDPI].
	MinRasterDPI, MaxRasterDPI = 24, 1200
	// DefaultRasterDPI is the resolution of rasterized islands.
	DefaultRasterDPI = 192
	// MaxIslandPixels is the most pixels one rasterized island has; a larger
	// one is drawn at a lower resolution. MaxDocumentIslandPixels bounds all
	// the islands of a file; one over the budget is left out with a
	// diagnostic.
	MaxIslandPixels         = 16 << 20
	MaxDocumentIslandPixels = 400 << 20
)

// Options configure a [Writer]. The zero value writes a tagged, compressed
// file of A4 pages with 48 px margins, up to 100000 pages, with islands at
// 192 dpi, and makes no conformance claim. They are the options of the file;
// where a document is read from (fonts, resources, limits) is the business of
// the caller that makes the display lists, such as the one-call path in
// package render.
type Options struct {
	// Page is the default page size and margins; the zero value means A4.
	// [Writer.AddRegion] pages use it where they are given no setup of their
	// own, and paged documents use it where their @page rules name none.
	Page PageSetup
	// Rotation is the clockwise angle a viewer turns every page by when it
	// shows it, written as the page's /Rotate entry (ISO 32000-1 7.7.3.3):
	// [Rotate0] (the default), [Rotate90], [Rotate180] or [Rotate270]. Validate
	// refuses any other value. The page size and the content are unchanged;
	// only the viewer turns them.
	Rotation Rotation
	// Metadata is the document information.
	Metadata Metadata
	// Profile makes conformance claims; the file is checked against them
	// when finished and refused with [ErrProfile] if it falls short.
	Profile Profile
	// Untagged leaves the structure tree out. Tagged output (the default)
	// needs a display list painted with tags.
	Untagged bool
	// Uncompressed leaves page content and images unfiltered. Compression
	// is on by default.
	Uncompressed bool
	// RasterDPI is the resolution of rasterized islands, 24 to 1200; zero
	// means 192.
	RasterDPI float64
	// MaxPages bounds the pages; zero means 100000 and a negative value is
	// refused.
	MaxPages int
	// Links chooses which hyperlinks become annotations.
	Links LinkPolicy
	// BaseURL resolves relative link addresses.
	BaseURL string
	// Pixels supplies the pixels behind image items; nil draws no images.
	// A [*onerender.Page] is one. It is also asked for SVG images when it
	// implements [raster.SVGSource].
	Pixels raster.PixelSource
}

func (o *Options) page() PageSetup {
	if o.Page == (PageSetup{}) {
		return defaultPage
	}
	return o.Page
}

func (o *Options) dpi() float64 {
	if o.RasterDPI == 0 {
		return DefaultRasterDPI
	}
	return o.RasterDPI
}

func (o *Options) maxPages() int {
	if o.MaxPages == 0 {
		return DefaultMaxPages
	}
	return o.MaxPages
}

func (o *Options) tagged() bool { return !o.Untagged }

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", onerender.ErrInvalidArgument, fmt.Sprintf(format, a...))
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Validate reports why the options cannot be used, or nil. The errors match
// [onerender.ErrInvalidArgument].
func (o Options) Validate() error {
	if o.Page != (PageSetup{}) {
		if err := o.Page.Validate(); err != nil {
			return err
		}
	}
	if r := o.Rotation; r != Rotate0 && r != Rotate90 && r != Rotate180 && r != Rotate270 {
		return invalid("page rotation %d is not 0, 90, 180 or 270", r)
	}
	if d := o.RasterDPI; d != 0 && !(d >= MinRasterDPI && d <= MaxRasterDPI) {
		return invalid("raster dpi %v is outside %d to %d", d, MinRasterDPI, MaxRasterDPI)
	}
	if o.MaxPages < 0 {
		return invalid("max pages %d is negative", o.MaxPages)
	}
	if o.Profile&^(PDFUA1|PDFA2a) != 0 {
		return invalid("unknown profile bits %#x", uint8(o.Profile))
	}
	if o.Links > LinksNone {
		return invalid("unknown link policy %d", o.Links)
	}
	return nil
}

// Validate reports why the setup cannot make a page, or nil. The errors match
// [onerender.ErrInvalidArgument].
func (s PageSetup) Validate() error {
	for _, v := range [2]float64{s.Width, s.Height} {
		if !finite(v) || v < MinPageEdge || v > MaxPageEdge {
			return invalid("page edge %v px is outside %d to %d", v, MinPageEdge, MaxPageEdge)
		}
	}
	for _, m := range s.Margin {
		if !finite(m) || m < 0 {
			return invalid("page margin %v px is negative or not a number", m)
		}
	}
	if !(s.Width-s.Margin[1]-s.Margin[3] > 0) || !(s.Height-s.Margin[0]-s.Margin[2] > 0) {
		return invalid("the margins leave no content area")
	}
	return nil
}

// Content returns the content area's size in CSS px.
func (s PageSetup) Content() (w, h float64) {
	return s.Width - s.Margin[1] - s.Margin[3], s.Height - s.Margin[0] - s.Margin[2]
}

// Result is what a finished file reports.
type Result struct {
	// Pages is the number of pages written.
	Pages int
	// Bytes is the length of the file.
	Bytes int64
	// Diagnostics lists what was left out or approximated, in the order
	// raised: missing resources, characters no font has, islands that were
	// scaled down or skipped.
	Diagnostics []onerender.Diagnostic
}

// Rotation is the clockwise angle, in degrees, a viewer turns pages by. Only
// the four right angles are valid; a conversion from an int is checked by
// [Options.Validate].
type Rotation int

// The valid rotations.
const (
	Rotate0   Rotation = 0
	Rotate90  Rotation = 90
	Rotate180 Rotation = 180
	Rotate270 Rotation = 270
)
