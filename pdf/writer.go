package pdf

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// pageGeom places a page's list in the page: a point (x, y) of the list is at
// ((x-offX)*0.75, hpt-(y-offY)*0.75) points from the bottom left.
type pageGeom struct {
	offX, offY, hpt float64
}

func (g pageGeom) rect(r onerender.Rect) [4]float64 {
	return [4]float64{(r.X - g.offX) * 0.75, g.hpt - (r.Y+r.H-g.offY)*0.75, (r.X + r.W - g.offX) * 0.75, g.hpt - (r.Y-g.offY)*0.75}
}

type pageRec struct {
	dict  *onepdf.Dict
	ref   onepdf.Ref
	mcids int // marked-content sequences in the page
	geom  pageGeom
	res   *onepdf.Dict
}

type linkRec struct {
	page int
	rect [4]float64
	href string
	text string
	elem int
}

type destRec struct {
	page int
	y    float64 // points from the bottom of the page
}

type bookmark struct {
	title string
	level int
	page  int
	y     float64
}

type gsEntry struct {
	name string
	ref  onepdf.Ref
}

// Writer builds a tagged PDF file from display lists, one page at a time. It
// is the low level of the package: a program that makes its own lists, or
// cuts one list into pages, uses it directly; [HTML] is built on it.
//
// A Writer is made by [NewWriter]; the zero Writer is not usable. It is not
// safe for concurrent use. The file is built in memory (its size and the
// object model of its pages are held until [Writer.Finish] writes it), so the
// peak memory of a large document is about the size of the file.
type Writer struct {
	opt       Options
	doc       *onepdf.Document
	kids      *onepdf.Array
	root      *onepdf.Dict
	rootRef   onepdf.Ref
	pages     []*pageRec
	fonts     fontSink
	clusters  clusterScratch // working memory of text emission
	fontNames map[*onerender.FontFace]string
	images    map[onerender.ImageHandle]*imgRes
	gs        map[string]gsEntry
	names     map[string]int
	st        *structure
	// freeTags are tag instances of closed scopes, used again: a page needs
	// only as many at once as its tags nest.
	freeTags  []*tagInst
	links     []linkRec
	dests     map[string]destRec
	marks     []bookmark
	diags     []onerender.Diagnostic
	diagSeen  map[string]bool
	islandPx  int64
	finished  bool
	ctx       context.Context
	fontPatch []fontPatch
	perr      error
}

// NewWriter starts a file. The options are checked here: an error matches
// [onerender.ErrInvalidArgument].
func NewWriter(opt Options) (*Writer, error) {
	return NewWriterContext(context.Background(), opt)
}

// NewWriterContext is [NewWriter] whose page and file work stops when ctx is
// done and returns the context's error. The context is kept: it applies to
// every later AddPage, AddRegion, AddPaged and Finish call of the writer. A
// nil ctx never cancels.
func NewWriterContext(ctx context.Context, opt Options) (*Writer, error) {
	if err := opt.Validate(); err != nil {
		return nil, err
	}
	doc, err := onepdf.New()
	if err != nil {
		return nil, err
	}
	cat := doc.Catalog()
	root, _ := cat.Get("Pages").(*onepdf.Dict)
	if root == nil {
		return nil, fmt.Errorf("pdf: the new document has no page tree")
	}
	kids := onepdf.NewArray()
	if err := root.Set("Kids", kids); err != nil {
		return nil, err
	}
	kids = root.Array("Kids")
	w := &Writer{
		opt: opt, doc: doc, kids: kids, root: root, rootRef: root.Ref(),
		fonts: nil, fontNames: map[*onerender.FontFace]string{}, images: map[onerender.ImageHandle]*imgRes{},
		gs: map[string]gsEntry{}, names: map[string]int{}, st: newStructure(),
		dests: map[string]destRec{}, diagSeen: map[string]bool{}, ctx: ctx,
	}
	w.fonts = newEmbeddedFonts(w.diag)
	return w, nil
}

// PageCount returns the pages added so far.
func (w *Writer) PageCount() int { return len(w.pages) }

// Diagnostics returns what was left out or approximated so far, in the order
// raised.
func (w *Writer) Diagnostics() []onerender.Diagnostic {
	return append([]onerender.Diagnostic(nil), w.diags...)
}

func (w *Writer) tagged() bool { return w.opt.tagged() }

// diag records a note once per distinct message.
func (w *Writer) diag(k onerender.DiagnosticKind, msg string) {
	key := strconv.Itoa(int(k)) + msg
	if w.diagSeen[key] {
		return
	}
	w.diagSeen[key] = true
	if len(w.diags) < onerender.MaxDiagnostics {
		w.diags = append(w.diags, onerender.Diagnostic{Kind: k, Message: msg})
	}
}

// nextName returns a fresh resource name with the prefix.
func (w *Writer) nextName(prefix string) string {
	w.names[prefix]++
	return prefix + strconv.Itoa(w.names[prefix])
}

// gstate returns the name and object of an extended graphics state.
func (w *Writer) gstate(ca, CA float64, blend string, smask *onepdf.Dict) (string, onepdf.Ref) {
	if smask == nil {
		key := fmt.Sprintf("%.4f/%.4f/%s", ca, CA, blend)
		if g, ok := w.gs[key]; ok {
			return g.name, g.ref
		}
		d := onepdf.NewDict()
		d.Set("Type", onepdf.Name("ExtGState"))
		d.Set("ca", onepdf.Real(ca))
		d.Set("CA", onepdf.Real(CA))
		if blend != "" {
			d.Set("BM", onepdf.Name(blend))
		}
		ref, err := w.doc.AddObject(d)
		if err != nil {
			return "G0", onepdf.Ref{}
		}
		g := gsEntry{w.nextName("G"), ref}
		w.gs[key] = g
		return g.name, g.ref
	}
	d := onepdf.NewDict()
	d.Set("Type", onepdf.Name("ExtGState"))
	d.Set("SMask", smask)
	ref, err := w.doc.AddObject(d)
	if err != nil {
		return "G0", onepdf.Ref{}
	}
	return w.nextName("G"), ref
}

// fontName returns the resource name of a face.
func (w *Writer) fontName(f *onerender.FontFace) string {
	if n, ok := w.fontNames[f]; ok {
		return n
	}
	n := w.nextName("F")
	w.fontNames[f] = n
	return n
}

// addForm stores the emitter's content as a transparency-group form XObject
// over the area (local space) and returns the name to draw it by; the form's
// resources are noted in the parent's.
func (w *Writer) addForm(c *emitter, area onerender.Rect, group bool, parent *resSet) string {
	d := onepdf.NewDict()
	d.Set("Type", onepdf.Name("XObject"))
	d.Set("Subtype", onepdf.Name("Form"))
	d.Set("BBox", onepdf.NewArray(onepdf.Real(area.X), onepdf.Real(area.Y), onepdf.Real(area.X+area.W), onepdf.Real(area.Y+area.H)))
	res := c.res.dict()
	d.Set("Resources", res)
	if len(c.res.fonts) > 0 {
		w.fontPatch = append(w.fontPatch, fontPatch{res, sortedBool(c.res.fonts)})
	}
	if group {
		g := onepdf.NewDict()
		g.Set("S", onepdf.Name("Transparency"))
		g.Set("I", onepdf.Bool(true))
		g.Set("K", onepdf.Bool(false))
		d.Set("Group", g)
	}
	st := onepdf.NewStream(d, nil)
	if err := st.SetData(c.c.b, !w.opt.Uncompressed); err != nil {
		c.fail(err)
		return ""
	}
	ref, err := w.doc.AddObject(st)
	if err != nil {
		c.fail(err)
		return ""
	}
	name := w.nextName("Fm")
	parent.xobj[name] = ref
	return name
}

type fontPatch struct {
	res   *onepdf.Dict
	names []string
}

// put sets a key of a dictionary that already belongs to the document, which
// records the change; the first failure is kept for Finish to report.
func (w *Writer) put(d *onepdf.Dict, key string, v onepdf.Object) {
	if err := d.Set(key, v); err != nil && w.perr == nil {
		w.perr = err
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedBool(m map[string]bool) []string { return sortedKeys(m) }

// AddPage writes l as one page of width by height CSS px: the list's point
// (0, 0) is the page's top-left corner. Paged documents paint each page's
// list this way.
func (w *Writer) AddPage(l *onerender.DisplayList, width, height float64) error {
	if err := (PageSetup{Width: width, Height: height}).Validate(); err != nil {
		return err
	}
	g := pageGeom{hpt: height * 0.75}
	return w.addPage(l, g, width, height, onerender.Rect{X: 0, Y: 0, W: width, H: height}, onerender.Rect{})
}

// AddRegion writes the part of l inside region (CSS px) as one page of the
// given setup: the region's top-left corner is at the page's content origin,
// and what lies outside the content area vertically is cut off. Sideways the
// cut reaches the page edges, so content that overflows the content box into
// a margin stays visible. A zero setup means [Options.Page]. Pages of
// different setups may follow one another in one file.
func (w *Writer) AddRegion(l *onerender.DisplayList, region onerender.Rect, setup PageSetup) error {
	s := setup
	if s == (PageSetup{}) {
		s = w.opt.page()
	}
	if err := s.Validate(); err != nil {
		return err
	}
	if !finite(region.X) || !finite(region.Y) || !finite(region.W) || !finite(region.H) || !(region.W > 0) || !(region.H > 0) {
		return invalid("the region %v is empty or not a number", region)
	}
	_, ch := s.Content()
	g := pageGeom{offX: region.X - s.Margin[3], offY: region.Y - s.Margin[0], hpt: s.Height * 0.75}
	vis := onerender.Rect{X: g.offX, Y: region.Y, W: s.Width, H: ch}
	return w.addPage(l, g, s.Width, s.Height, onerender.Rect{X: g.offX, Y: g.offY, W: s.Width, H: s.Height}, vis)
}

// AddPaged writes every page of a paged document, in order: each page's list
// (page box, margin boxes and content) is painted with tags unless
// [Options.Untagged] is set, and written as a page of the size the page box
// has. A document whose pagination stopped at its page limit
// ([onerender.PagedDocument.Truncated]) is refused with [ErrMaxPages], so a
// file never silently lacks its last pages. Set [Options.Pixels] to the page
// that made the document so its images draw.
//
// Links, destinations and bookmarks are the caller's to add, since they depend
// on which elements the caller means. The recipe, for a document made from
// HTML: write the pages, then for each name in [Writer.LinkTargets] find the
// element with that id, take its first fragment from
// [onerender.PagedDocument.Fragments] and call [Writer.AddDestination] with
// the fragment's page and box top; for each heading take the same fragment
// and call [Writer.AddBookmark] with the heading's level and text. Package
// render does this for its PDF functions.
func (w *Writer) AddPaged(pd *onerender.PagedDocument) error {
	if w.finished {
		return ErrFinished
	}
	if pd == nil {
		return invalid("no paged document")
	}
	if pd.Truncated {
		return fmt.Errorf("%w: the document needs more than %d pages", ErrMaxPages, len(pd.Pages))
	}
	l := onerender.NewDisplayList()
	for i, pb := range pd.Pages {
		if err := pd.PaintPage(l, i, onerender.PaintOptions{Tags: w.tagged()}); err != nil {
			return err
		}
		if err := w.AddPage(l, pb.PrintSize()[0], pb.PrintSize()[1]); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) addPage(l *onerender.DisplayList, g pageGeom, width, height float64, view, clip onerender.Rect) error {
	if w.finished {
		return ErrFinished
	}
	if l == nil {
		return invalid("no display list")
	}
	if err := l.Validate(); err != nil {
		return err
	}
	if len(w.pages) >= w.opt.maxPages() {
		return fmt.Errorf("%w: the document needs more than %d pages", ErrMaxPages, w.opt.maxPages())
	}
	if w.ctx != nil {
		if err := w.ctx.Err(); err != nil {
			return err
		}
	}
	idx := len(w.pages)
	e := &emitter{w: w, ctx: w.ctx, l: l, res: newResSet(), page: idx, ctm: identity, pg: g, clipPx: view}
	e.c.raw("q\n")
	e.c.op("cm", 0.75, 0, 0, -0.75, -g.offX*0.75, g.hpt+g.offY*0.75)
	if clip.W > 0 {
		e.c.rectOp(clip)
		e.c.op("W")
		e.c.op("n")
		e.clipPx = intersect(view, clip)
	}
	e.run(0, len(l.Items()))
	e.closeMC()
	for len(e.stack) > 0 {
		e.pop()
	}
	e.c.raw("Q\n")
	if e.err != nil {
		return e.err
	}
	cs := onepdf.NewStream(onepdf.NewDict(), nil)
	if err := cs.SetData(e.c.b, !w.opt.Uncompressed); err != nil {
		return err
	}
	csRef, err := w.doc.AddObject(cs)
	if err != nil {
		return err
	}
	res := e.res.dict()
	pd := onepdf.NewDict()
	pd.Set("Type", onepdf.Name("Page"))
	pd.Set("Parent", w.rootRef)
	pd.Set("MediaBox", onepdf.NewArray(onepdf.Int(0), onepdf.Int(0), onepdf.Real(width*0.75), onepdf.Real(height*0.75)))
	if w.opt.Rotation != 0 {
		pd.Set("Rotate", onepdf.Int(w.opt.Rotation))
	}
	pd.Set("Contents", csRef)
	pd.Set("Resources", res)
	grp := onepdf.NewDict()
	grp.Set("S", onepdf.Name("Transparency"))
	grp.Set("CS", onepdf.Name("DeviceRGB"))
	pd.Set("Group", grp)
	if w.tagged() {
		pd.Set("Tabs", onepdf.Name("S"))
		pd.Set("StructParents", onepdf.Int(idx))
	}
	ref, err := w.doc.AddObject(pd)
	if err != nil {
		return err
	}
	if err := w.kids.Append(ref); err != nil {
		return err
	}
	rec := &pageRec{dict: pd, ref: ref, mcids: e.mcids, geom: g, res: res}
	if len(e.res.fonts) > 0 {
		w.fontPatch = append(w.fontPatch, fontPatch{res, sortedBool(e.res.fonts)})
	}
	w.pages = append(w.pages, rec)
	return nil
}

func intersect(a, b onerender.Rect) onerender.Rect {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return onerender.Rect{}
	}
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// addLink notes a hyperlink over an area of a page.
func (w *Writer) addLink(page int, g pageGeom, area onerender.Rect, href, text string, elem int) int {
	if len(w.links) >= 1<<20 {
		return -1
	}
	w.links = append(w.links, linkRec{page: page, rect: g.rect(area), href: href, text: text, elem: elem})
	return len(w.links) - 1
}

// LinkTargets returns the in-document anchor names the pages link to, in the
// order first linked. A caller that knows where the anchors are adds each
// with [Writer.AddDestination] before Finish; a link whose name has no
// destination when the file is finished is left out.
func (w *Writer) LinkTargets() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range w.links {
		if n, ok := anchorName(l.href); ok && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// AddDestination names a place: y CSS px from the top of the page's list
// space on page (0-based, already added). An existing name is replaced.
func (w *Writer) AddDestination(name string, page int, y float64) error {
	if w.finished {
		return ErrFinished
	}
	if name == "" {
		return invalid("a destination needs a name")
	}
	if page < 0 || page >= len(w.pages) {
		return invalid("page %d does not exist", page)
	}
	if !finite(y) {
		return invalid("destination position %v", y)
	}
	if len(w.dests) >= 1<<20 {
		return fmt.Errorf("%w: too many destinations", onerender.ErrLimit)
	}
	g := w.pages[page].geom
	w.dests[name] = destRec{page: page, y: g.hpt - (y-g.offY)*0.75}
	return nil
}

// AddBookmark adds an outline entry that goes to y CSS px from the top of a
// page. Level 1 is a top-level entry; a level that skips nests one step below
// the entry before it.
func (w *Writer) AddBookmark(title string, level, page int, y float64) error {
	if w.finished {
		return ErrFinished
	}
	if page < 0 || page >= len(w.pages) {
		return invalid("page %d does not exist", page)
	}
	if level < 1 {
		return invalid("bookmark level %d is below 1", level)
	}
	if !finite(y) {
		return invalid("bookmark position %v", y)
	}
	if len(w.marks) >= 1<<20 {
		return fmt.Errorf("%w: too many bookmarks", onerender.ErrLimit)
	}
	g := w.pages[page].geom
	w.marks = append(w.marks, bookmark{title: title, level: level, page: page, y: g.hpt - (y-g.offY)*0.75})
	return nil
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
