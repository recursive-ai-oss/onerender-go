package pdf

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/url"
	"strings"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// linkAllowed reports whether a link of the policy becomes an annotation.
func (w *Writer) linkAllowed(external bool, scheme string) bool {
	switch w.opt.Links {
	case LinksNone:
		return false
	case LinksInternalOnly:
		return !external
	case LinksWeb:
		if !external {
			return true
		}
		switch scheme {
		case "http", "https", "mailto", "tel":
			return true
		}
		return false
	}
	return scheme != "javascript" && scheme != "data" && scheme != "vbscript"
}

// resolveHref makes a link address absolute against the base address; ok is
// false when it has no scheme afterwards.
func (w *Writer) resolveHref(href string) (string, string, bool) {
	href = strings.TrimSpace(href)
	if href == "" {
		return "", "", false
	}
	u, err := url.Parse(href)
	if err != nil {
		return "", "", false
	}
	if !u.IsAbs() && w.opt.BaseURL != "" {
		if b, err := url.Parse(w.opt.BaseURL); err == nil {
			u = b.ResolveReference(u)
		}
	}
	if !u.IsAbs() {
		return "", "", false
	}
	return u.String(), asciiFold(u.Scheme), true
}

// asciiURI keeps a link address within the 7-bit range a PDF URI string
// holds, percent-encoding what lies outside it (ISO 32000-1 12.6.4.7).
func asciiURI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x21 || c > 0x7e {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// Finish completes the file and writes it to out. It checks the requested
// conformance profile first. The writer cannot be used afterwards.
//
// A file with no pages is refused, after the profile check, with an error
// matching [onerender.ErrInvalidArgument]: readers reject a document whose page
// tree is empty.
func (w *Writer) Finish(out io.Writer) (Result, error) {
	if w.finished {
		return Result{}, ErrFinished
	}
	w.finished = true
	if err := w.checkProfile(); err != nil {
		return Result{}, err
	}
	if len(w.pages) == 0 {
		return Result{}, invalid("the file has no pages")
	}
	if w.ctx != nil {
		if err := w.ctx.Err(); err != nil {
			return Result{}, err
		}
	}
	doc := w.doc
	// ISO 32000-1 section 7.7.3.2: /Count of the root page tree node is the number
	// of leaf pages below it. The root's Kids are flat, so it is the page count.
	if err := w.root.Set("Count", onepdf.Int(len(w.pages))); err != nil {
		return Result{}, err
	}
	compress := !w.opt.Uncompressed
	// Fonts.
	refs, err := w.fonts.finish(doc, compress)
	if err != nil {
		return Result{}, err
	}
	byName := map[string]*onerender.FontFace{}
	for f, n := range w.fontNames {
		byName[n] = f
	}
	for _, p := range w.fontPatch {
		fd := onepdf.NewDict()
		for _, n := range p.names {
			if r, ok := refs[byName[n]]; ok {
				fd.Set(n, r)
			}
		}
		if err := p.res.Set("Font", fd); err != nil {
			return Result{}, err
		}
	}
	// Link annotations.
	annotRef := make([]onepdf.Ref, len(w.links))
	annotKey := make([]int, len(w.links))
	annotPage := make([]int, len(w.links))
	perPage := make([][]onepdf.Object, len(w.pages))
	for k, l := range w.links {
		var action *onepdf.Dict
		if name, ok := anchorName(l.href); ok {
			if !w.linkAllowed(false, "") {
				continue
			}
			if _, have := w.dests[name]; !have {
				continue
			}
			action = onepdf.NewDict()
			action.Set("S", onepdf.Name("GoTo"))
			action.Set("D", onepdf.TextString(name))
		} else {
			uri, scheme, ok := w.resolveHref(l.href)
			if !ok || !w.linkAllowed(true, scheme) {
				continue
			}
			action = onepdf.NewDict()
			action.Set("S", onepdf.Name("URI"))
			action.Set("URI", onepdf.String(asciiURI(uri)))
		}
		a := onepdf.NewDict()
		a.Set("Type", onepdf.Name("Annot"))
		a.Set("Subtype", onepdf.Name("Link"))
		a.Set("Rect", onepdf.NewArray(onepdf.Real(l.rect[0]), onepdf.Real(l.rect[1]), onepdf.Real(l.rect[2]), onepdf.Real(l.rect[3])))
		a.Set("Border", onepdf.NewArray(onepdf.Int(0), onepdf.Int(0), onepdf.Int(0)))
		a.Set("F", onepdf.Int(4))
		a.Set("A", action)
		a.Set("P", w.pages[l.page].ref)
		contents := w.linkContents(k)
		if contents != "" {
			a.Set("Contents", onepdf.TextString(contents))
		}
		annotKey[k] = len(w.pages) + k
		if w.tagged() {
			a.Set("StructParent", onepdf.Int(annotKey[k]))
		}
		ref, err := doc.AddObject(a)
		if err != nil {
			return Result{}, err
		}
		annotRef[k] = ref
		annotPage[k] = l.page
		perPage[l.page] = append(perPage[l.page], ref)
	}
	for p, arr := range perPage {
		if len(arr) > 0 {
			if err := w.pages[p].dict.Set("Annots", onepdf.NewArray(arr...)); err != nil {
				return Result{}, err
			}
		}
	}
	cat := doc.Catalog()
	if w.tagged() {
		if w.st != nil {
			sr, err := w.buildStructure(annotRef, annotKey, annotPage)
			if err != nil {
				return Result{}, err
			}
			w.put(cat, "StructTreeRoot", sr)
			mi := onepdf.NewDict()
			mi.Set("Marked", onepdf.Bool(true))
			w.put(cat, "MarkInfo", mi)
		}
	}
	if w.opt.Metadata.Language != "" {
		w.put(cat, "Lang", onepdf.TextString(w.opt.Metadata.Language))
	}
	if w.opt.Metadata.Title != "" {
		vp := onepdf.NewDict()
		vp.Set("DisplayDocTitle", onepdf.Bool(true))
		w.put(cat, "ViewerPreferences", vp)
	}
	names, err := w.buildDests()
	if err != nil {
		return Result{}, err
	}
	if names != nil {
		w.put(cat, "Names", names)
	}
	if ol, ok, err := w.buildOutline(); err != nil {
		return Result{}, err
	} else if ok {
		w.put(cat, "Outlines", ol)
		w.put(cat, "PageMode", onepdf.Name("UseOutlines"))
	}
	if w.opt.Profile != 0 {
		xs := onepdf.NewStream(onepdf.NewDict(), nil)
		xs.Dict().Set("Type", onepdf.Name("Metadata"))
		xs.Dict().Set("Subtype", onepdf.Name("XML"))
		if err := xs.SetData(w.xmpPacket(), false); err != nil {
			return Result{}, err
		}
		xr, err := doc.AddObject(xs)
		if err != nil {
			return Result{}, err
		}
		w.put(cat, "Metadata", xr)
	}
	if w.opt.Profile&PDFA2a != 0 {
		icc := onepdf.NewDict()
		icc.Set("N", onepdf.Int(3))
		is := onepdf.NewStream(icc, nil)
		if err := is.SetData(iccProfile(), compress); err != nil {
			return Result{}, err
		}
		ir, err := doc.AddObject(is)
		if err != nil {
			return Result{}, err
		}
		oi := onepdf.NewDict()
		oi.Set("Type", onepdf.Name("OutputIntent"))
		oi.Set("S", onepdf.Name("GTS_PDFA1"))
		oi.Set("OutputConditionIdentifier", onepdf.String("sRGB IEC61966-2.1"))
		oi.Set("Info", onepdf.String("sRGB IEC61966-2.1"))
		oi.Set("DestOutputProfile", ir)
		w.put(cat, "OutputIntents", onepdf.NewArray(oi))
	}
	// Document information.
	m := w.opt.Metadata
	for _, kv := range [][2]string{{"Title", m.Title}, {"Author", m.Author}, {"Subject", m.Subject}, {"Keywords", m.Keywords}, {"Creator", m.Creator}, {"Producer", "onerender"}} {
		if kv[1] != "" {
			if err := doc.SetInfo(kv[0], kv[1]); err != nil {
				return Result{}, err
			}
		}
	}
	if !m.Created.IsZero() {
		info := doc.Trailer().Dict("Info")
		if info != nil {
			d := pdfDate(m.Created)
			_ = info.Set("CreationDate", onepdf.String(d))
			_ = info.Set("ModDate", onepdf.String(d))
		}
	}
	id := m.DocumentID
	if len(id) == 0 {
		// A stable identifier from the document's own content.
		h := sha256.New()
		fmt.Fprintf(h, "%d|%s|%s|%d", len(w.pages), m.Title, m.Author, len(w.links))
		for _, p := range w.pages {
			if s, ok := p.dict.Get("Contents").(onepdf.Ref); ok {
				fmt.Fprintf(h, "|%d", s.Number)
			}
		}
		id = h.Sum(nil)[:16]
	}
	if w.perr != nil {
		return Result{}, w.perr
	}
	cw := &countWriter{w: out}
	// A compressed file packs its small objects (the structure tree is tens of
	// thousands of them) into object streams and records them in a
	// cross-reference stream; an uncompressed file stays readable as text with
	// a classic table.
	xref := onepdf.XRefTable
	if compress {
		xref = onepdf.XRefStream
	}
	if err := doc.SaveContext(w.ctx, cw, onepdf.WithXRefFormat(xref), onepdf.WithCompressedStreams(compress), onepdf.WithDocumentID(id), onepdf.WithMinimumVersion(w.version())); err != nil {
		return Result{}, err
	}
	return Result{Pages: len(w.pages), Bytes: cw.n, Diagnostics: w.Diagnostics()}, nil
}

// version is the PDF version the file claims: 1.7, which PDF/A-2 and
// PDF/UA-1 are built on.
func (w *Writer) version() onepdf.Version { return onepdf.PDF17 }

// linkContents returns the description of a link: the address's alternative
// text from the structure when there is one, else the link's own text.
func (w *Writer) linkContents(k int) string {
	l := w.links[k]
	if l.elem >= 0 && l.elem < w.st.elems.n && w.st.elems.at(l.elem).alt() != "" {
		return w.st.elems.at(l.elem).alt()
	}
	return strings.TrimSpace(l.text)
}

// checkProfile refuses a file that cannot meet the claimed profile.
func (w *Writer) checkProfile() error {
	p := w.opt.Profile
	if p == 0 {
		return nil
	}
	name := "PDF/UA-1"
	if p&PDFA2a != 0 {
		name = "PDF/A-2a"
		if p&PDFUA1 != 0 {
			name = "PDF/UA-1 and PDF/A-2a"
		}
	}
	if !w.tagged() {
		return fmt.Errorf("%w: %s needs tagged output", ErrProfile, name)
	}
	if w.opt.Metadata.Language == "" {
		return fmt.Errorf("%w: %s needs a document language", ErrProfile, name)
	}
	if p&PDFUA1 != 0 && w.opt.Metadata.Title == "" {
		return fmt.Errorf("%w: PDF/UA-1 needs a document title", ErrProfile)
	}
	return nil
}

// asciiFold lower-cases ASCII letters only, as URL schemes are compared.
func asciiFold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}
