package pdf

import (
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts" // the default fonts register themselves
)

// releasePages is the page count from which the pages are written after a
// collection: by then the layout the page released is a large share of the
// heap, and the collector would otherwise let the writing phase grow to twice
// what it held at the end of layout.
const releasePages = 32

// HTML lays out html with the extra author style sheet css (either may be
// empty) as paged media and writes it to out as a tagged PDF: the one-call
// path from HTML and CSS to a file. css is added after the document's own
// sheets.
//
// Print style sheets apply: @page size and margins, margin boxes, named
// pages, forced breaks, running strings, page counters, tables of contents
// and repeated table headers. [Options.Page] is the size and margins used
// where the document's @page rules name none.
//
// The title and language come from [Options.Metadata] or, when empty, from
// the document's title element and the lang attribute of its root. In-document
// links (href="#id") become links to named destinations at the target's first
// page and position. Nothing is written to out when an error is returned.
//
// Malformed HTML and CSS are repaired as browsers do; an error means an
// option was refused (it matches [onerender.ErrInvalidArgument]), a limit
// stopped the work ([onerender.ErrLimit]), the file would break a rule it was
// asked to keep ([ErrRender]), or writing to out failed.
func HTML(out io.Writer, html, css string, o Options) (Result, error) {
	return HTMLContext(context.Background(), out, html, css, o)
}

// HTMLContext is [HTML] that stops when ctx is done and returns the context's
// error. A nil ctx never cancels.
func HTMLContext(ctx context.Context, out io.Writer, html, css string, o Options) (Result, error) {
	if out == nil {
		return Result{}, invalid("no destination")
	}
	if err := o.Validate(); err != nil {
		return Result{}, err
	}
	if css != "" {
		html += "<style>" + strings.ReplaceAll(css, "</", `<\/`) + "</style>"
	}
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		return Result{}, fmt.Errorf("pdf: %w", err)
	}
	fonts := o.Fonts
	if fonts == nil {
		fonts = onerender.NewRegisteredFonts()
		if o.SystemFonts != nil {
			fonts.SetSystemFonts(o.SystemFonts)
		}
	}
	setup := o.page()
	if err := setup.Validate(); err != nil {
		return Result{}, err
	}
	cw, ch := setup.Content()
	p := onerender.NewPage(onerender.Options{
		Width: cw, Height: ch, DevicePixelRatio: 1,
		Fonts: fonts, Resources: o.Resources, BaseURL: o.BaseURL, Images: o.Pictures,
		Print: true, Limits: o.Limits,
	})
	if err := p.LoadDocument(doc); err != nil {
		return Result{}, fmt.Errorf("pdf: %w", err)
	}
	if err := p.LayoutContext(ctx); err != nil {
		return Result{}, err
	}
	max := o.maxPages()
	pd, err := p.PaginateContext(ctx, onerender.PagedOptions{Width: setup.Width, Height: setup.Height, Margin: setup.Margin, MaxPages: max})
	if err != nil {
		return Result{}, err
	}
	if pd.Truncated {
		return Result{}, fmt.Errorf("%w: the document needs more than %d pages", ErrMaxPages, max)
	}
	// The pages hold their own fragments; what the page keeps of its layout is
	// no longer needed, and for a long document it is most of the memory.
	p.ReleaseLayout()
	if len(pd.Pages) >= releasePages {
		runtime.GC()
	}
	wo := o
	wo.Images = p
	if wo.Metadata.Title == "" {
		wo.Metadata.Title = documentTitle(doc)
	}
	if wo.Metadata.Language == "" {
		if r := doc.DocumentElement(); r.Valid() {
			if l, ok := r.Get("lang"); ok {
				wo.Metadata.Language = strings.TrimSpace(l)
			}
		}
	}
	w, err := NewWriterContext(ctx, wo)
	if err != nil {
		return Result{}, err
	}
	l := onerender.NewDisplayList()
	for i, pb := range pd.Pages {
		if err := pd.PaintPage(l, i, onerender.PaintOptions{Tags: !o.Untagged}); err != nil {
			return Result{}, err
		}
		if err := w.AddPage(l, pb.Size[0], pb.Size[1]); err != nil {
			return Result{}, err
		}
	}
	if err := addTargets(w, p, pd, doc, o.Outline); err != nil {
		return Result{}, err
	}
	var buf bufferedOut
	res, err := w.Finish(&buf)
	if err != nil {
		return Result{}, err
	}
	if _, err := buf.WriteTo(out); err != nil {
		return Result{}, err
	}
	res.Diagnostics = append(p.Diagnostics(), res.Diagnostics...)
	if o.Diagnose != nil {
		for _, d := range res.Diagnostics {
			o.Diagnose(d)
		}
	}
	if c, ok := out.(io.Closer); ok && o.CloseWriter {
		if err := c.Close(); err != nil {
			return res, err
		}
	}
	return res, nil
}

// Bytes is [HTML] into memory.
func Bytes(html, css string, o Options) ([]byte, Result, error) {
	var b bufferedOut
	res, err := HTML(&b, html, css, o)
	if err != nil {
		return nil, Result{}, err
	}
	return b.b, res, nil
}

type bufferedOut struct{ b []byte }

func (b *bufferedOut) Write(p []byte) (int, error) {
	b.b = append(b.b, p...)
	return len(p), nil
}

func (b *bufferedOut) WriteTo(w io.Writer) (int64, error) {
	n, err := w.Write(b.b)
	return int64(n), err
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
func addTargets(w *Writer, p *onerender.Page, pd *onerender.PagedDocument, doc *onehtml.Document, outline bool) error {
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
		if outline && len(n.Name()) == 2 && n.Name()[0] == 'h' && n.Name()[1] >= '1' && n.Name()[1] <= '6' {
			fr := pd.Fragments(p.NodeOf(n))
			title := strings.Join(strings.Fields(n.TextContent()), " ")
			if len(fr) == 0 || title == "" {
				continue
			}
			if err := w.AddBookmark(title, int(n.Name()[1]-'0'), fr[0].Page, fr[0].Box.Y); err != nil {
				return err
			}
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
		if err := w.Declare(name); err != nil {
			return err
		}
		if err := w.AddDestination(name, fr[0].Page, fr[0].Box.Y); err != nil {
			return err
		}
	}
	return nil
}
