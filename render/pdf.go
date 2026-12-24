package render

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
)

// releasePages is the page count from which the pages are written after a
// collection: by then the layout the page released is a large share of the
// heap, and the collector would otherwise let the writing phase grow to twice
// what it held at the end of layout.
const releasePages = 32

// PDFOptions configure [PDF] and its twins beside [Options].
type PDFOptions struct {
	// File is the options of the PDF file: page setup, metadata, conformance
	// profile, tagging, link policy and limits on pages and islands. Its
	// Pixels field is set by the call and any value is replaced. Its BaseURL,
	// when empty, is [Options.BaseURL].
	File pdf.Options
	// Outline writes bookmarks: one per rendered h1 to h6 in document order,
	// titled with the heading's text. A level that skips nests one step
	// below the entry before it.
	Outline bool
	// OutlineOptions limit the bookmarks Outline writes; the zero value means
	// the defaults. Values out of range are refused even without Outline.
	OutlineOptions OutlineOptions
}

// OutlineOptions configure the bookmarks of [PDFOptions.Outline].
type OutlineOptions struct {
	// MinLevel and MaxLevel limit the outline to the headings h<min> to
	// h<max>. Zero means 1 and 6. A heading outside the range makes no entry,
	// and levels count from MinLevel: with 2 an h2 is a top-level entry.
	// Negative values, a MaxLevel above 6 and a MinLevel above MaxLevel are
	// refused with [onerender.ErrInvalidArgument].
	MinLevel, MaxLevel int
	// MaxEntries is the most bookmarks written; the headings after it make
	// none. Zero means 10000, and a negative value is refused.
	MaxEntries int
}

// PDF lays out html with the extra author style sheet css (either may be
// empty) as paged media and writes it to w as a tagged PDF: the one-call path
// from HTML and CSS to a file. css is added after the document's own sheets.
//
// The document is read through o as for [HTML]: fonts, resources, base
// address, limits, colour scheme, reduced motion, animation time and image
// sources all apply, and diagnostics go to [Options.Diagnose]. The viewport
// is the content area of the page, so Width, Height, DevicePixelRatio,
// Background and ClassicScrollbars are not used; media queries evaluate for
// print.
//
// Print style sheets apply: @page size and margins, margin boxes, named
// pages, forced breaks, running strings, page counters, tables of contents
// and repeated table headers. po.File.Page is the size and margins used
// where the document's @page rules name none.
//
// The title and language come from po.File.Metadata or, when empty, from the
// document's title element and the lang attribute of its root. In-document
// links (href="#id") become links to named destinations at the target's first
// page and position.
//
// Malformed HTML and CSS are repaired as browsers do. An error means an
// option was refused (it matches [onerender.ErrInvalidArgument]), a limit
// stopped the work ([onerender.ErrLimit]; a document that needs more than
// po.File.MaxPages pages is refused with [pdf.ErrMaxPages], where [Pages]
// ends on the last page it may make), the file would break a rule it was
// asked to keep ([pdf.ErrRender]), or writing to w failed. The file is built
// in memory and written once at the end, so nothing is written when the
// document is refused, but a failure while writing to w may leave a partial
// file; [PDFBytes] returns the whole file or none.
//
// The default page limit is high, so a caller printing HTML it does not
// control should set po.File.MaxPages.
func PDF(w io.Writer, html, css string, o Options, po PDFOptions) (pdf.Result, error) {
	return PDFContext(context.Background(), w, html, css, o, po)
}

// PDFContext is [PDF] that stops when ctx is done and returns the context's
// error. A nil ctx never cancels. Parsing is bounded by
// Options.Limits; loading, layout, pagination and writing poll ctx, and once
// it is done the resolvers in [Options] are no longer asked.
func PDFContext(ctx context.Context, w io.Writer, html, css string, o Options, po PDFOptions) (pdf.Result, error) {
	if w == nil {
		return pdf.Result{}, fmt.Errorf("%w: no destination", onerender.ErrInvalidArgument)
	}
	fo := po.File
	if err := fo.Validate(); err != nil {
		return pdf.Result{}, err
	}
	if ol := po.OutlineOptions; ol.MinLevel < 0 || ol.MaxLevel < 0 || ol.MaxLevel > 6 || ol.MaxEntries < 0 ||
		(ol.MaxLevel != 0 && ol.MinLevel > ol.MaxLevel) {
		return pdf.Result{}, fmt.Errorf("%w: outline levels %d to %d, at most %d entries", onerender.ErrInvalidArgument,
			ol.MinLevel, ol.MaxLevel, ol.MaxEntries)
	}
	setup := fo.Page
	if setup == (pdf.PageSetup{}) {
		setup = pdf.A4
	}
	if err := setup.Validate(); err != nil {
		return pdf.Result{}, err
	}
	cw, ch := setup.Content()
	o.Width, o.Height, o.DevicePixelRatio = cw, ch, 1
	o.Print = true
	o.ClassicScrollbars = false
	p, doc, err := loadDoc(ctx, html, css, o)
	if err != nil {
		return pdf.Result{}, err
	}
	max := fo.MaxPages
	if max == 0 {
		max = pdf.DefaultMaxPages
	}
	pd, err := p.PaginateContext(ctx, onerender.PagedOptions{Width: setup.Width, Height: setup.Height, Margin: setup.Margin, MaxPages: max})
	if err != nil {
		return pdf.Result{}, err
	}
	if pd.Truncated {
		return pdf.Result{}, fmt.Errorf("%w: the document needs more than %d pages", pdf.ErrMaxPages, max)
	}
	// The pages hold their own fragments; what the page keeps of its layout is
	// no longer needed, and for a long document it is most of the memory.
	p.ReleaseLayout()
	if len(pd.Pages) >= releasePages {
		runtime.GC()
	}
	fo.Pixels = p
	if fo.BaseURL == "" {
		fo.BaseURL = o.BaseURL
	}
	if fo.Metadata.Title == "" {
		fo.Metadata.Title = documentTitle(doc)
	}
	if fo.Metadata.Language == "" {
		fo.Metadata.Language = strings.TrimSpace(o.Language)
		if r := doc.DocumentElement(); r.Valid() {
			if l, ok := r.Get("lang"); ok {
				fo.Metadata.Language = strings.TrimSpace(l)
			}
		}
	}
	fw, err := pdf.NewWriterContext(ctx, fo)
	if err != nil {
		return pdf.Result{}, err
	}
	if err := fw.AddPaged(pd); err != nil {
		return pdf.Result{}, err
	}
	if err := addTargets(fw, p, pd, doc, po); err != nil {
		return pdf.Result{}, err
	}
	res, err := fw.Finish(w)
	if err != nil {
		return pdf.Result{}, err
	}
	res.Diagnostics = append(p.Diagnostics(), res.Diagnostics...)
	if o.Diagnose != nil {
		for _, d := range res.Diagnostics {
			o.Diagnose(d)
		}
	}
	return res, nil
}

// PDFBytes is [PDF] into memory: the whole file, or nil and an error.
func PDFBytes(html, css string, o Options, po PDFOptions) ([]byte, pdf.Result, error) {
	return PDFBytesContext(context.Background(), html, css, o, po)
}

// PDFBytesContext is [PDFBytes] that stops when ctx is done.
func PDFBytesContext(ctx context.Context, html, css string, o Options, po PDFOptions) ([]byte, pdf.Result, error) {
	var b sliceWriter
	res, err := PDFContext(ctx, &b, html, css, o, po)
	if err != nil {
		return nil, pdf.Result{}, err
	}
	return b.b, res, nil
}

type sliceWriter struct{ b []byte }

func (s *sliceWriter) Write(p []byte) (int, error) {
	s.b = append(s.b, p...)
	return len(p), nil
}

// documentTitle returns the text of the first title element.
func documentTitle(doc *onehtml.Document) string {
	for n := range doc.Nodes() {
		if n.Name() == "title" {
			return strings.Join(strings.Fields(n.TextContent()), " ")
		}
	}
	return ""
}

// addTargets gives the writer the destinations links point to and the
// bookmarks of the headings.
func addTargets(w *pdf.Writer, p *onerender.Page, pd *onerender.PagedDocument, doc *onehtml.Document, po PDFOptions) error {
	outline, ol := po.Outline, po.OutlineOptions
	minLevel, maxLevel, maxEntries := max(ol.MinLevel, 1), ol.MaxLevel, ol.MaxEntries
	if maxLevel == 0 {
		maxLevel = 6
	}
	if maxEntries == 0 {
		maxEntries = 10000
	}
	entries := 0
	wanted := map[string]bool{}
	for _, n := range w.LinkTargets() {
		wanted[n] = true
	}
	if len(wanted) == 0 && !outline {
		return nil
	}
	found := map[string]onehtml.Node{}
	for n := range doc.Nodes() {
		if n.Name() == "" {
			continue
		}
		if len(wanted) > len(found) {
			if id := n.ID(); id != "" && wanted[id] {
				if _, ok := found[id]; !ok {
					found[id] = n
				}
			}
			if n.Name() == "a" {
				if nm, ok := n.Get("name"); ok && wanted[nm] {
					if _, ok := found[nm]; !ok {
						found[nm] = n
					}
				}
			}
		}
		if outline && len(n.Name()) == 2 && n.Name()[0] == 'h' && n.Name()[1] >= '1' && n.Name()[1] <= '6' &&
			int(n.Name()[1]-'0') >= minLevel && int(n.Name()[1]-'0') <= maxLevel && entries < maxEntries {
			fr := pd.Fragments(p.NodeOf(n))
			title := strings.Join(strings.Fields(n.TextContent()), " ")
			if len(fr) == 0 || title == "" {
				continue
			}
			if err := w.AddBookmark(title, int(n.Name()[1]-'0')-minLevel+1, fr[0].Page, fr[0].Box.Y); err != nil {
				return err
			}
			entries++
		}
	}
	for _, name := range w.LinkTargets() {
		n, ok := found[name]
		if !ok {
			continue
		}
		fr := pd.Fragments(p.NodeOf(n))
		if len(fr) == 0 {
			continue
		}
		if err := w.AddDestination(name, fr[0].Page, fr[0].Box.Y); err != nil {
			return err
		}
	}
	return nil
}
