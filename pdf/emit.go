package pdf

import (
	"context"
	"strconv"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// maxQDepth is how deeply graphics states nest on a page before inner clips
// and transforms are dropped; viewers allow 28 (ISO 32000-1 Annex C).
const maxQDepth = 24

// maxFormDepth bounds nested transparency-group forms.
const maxFormDepth = 6

// frame is one open scope of the list being written.
type frame struct {
	kind onerender.ItemKind
	qs   int
	tag  *tagInst
	ctm  matrix
}

// tagInst is one open tag scope of the list.
type tagInst struct {
	elem     int // structure element index, -1 for an artifact
	artifact bool
	role     string
	link     string
	bounds   onerender.Rect
	text     []byte
	parent   *tagInst
	// body is the stand-in for the content of a list item; layoutTable marks
	// the scopes of a table that is only layout.
	body        *tagInst
	layoutTable bool
}

// newTag returns an instance holding v, taking over one of a closed scope when
// there is one.
func (w *Writer) newTag(v tagInst) *tagInst {
	n := len(w.freeTags)
	if n == 0 {
		t := new(tagInst)
		*t = v
		return t
	}
	t := w.freeTags[n-1]
	w.freeTags = w.freeTags[:n-1]
	v.text = t.text[:0]
	*t = v
	return t
}

// freeTag gives back the instance of a scope that has closed, with the body
// instance of a list item. Nothing may hold either afterwards. It keeps no
// pointer to other instances, and no large text.
func (w *Writer) freeTag(t *tagInst) {
	if t.body != nil {
		w.freeTag(t.body) // a body has none of its own
	}
	text := t.text
	if cap(text) > 4096 {
		text = nil
	}
	*t = tagInst{text: text}
	w.freeTags = append(w.freeTags, t)
}

// resSet collects the resources one content stream names.
type resSet struct {
	fonts map[string]bool
	xobj  map[string]onepdf.Ref
	gs    map[string]onepdf.Ref
	sh    map[string]onepdf.Ref
}

func newResSet() *resSet {
	return &resSet{fonts: map[string]bool{}, xobj: map[string]onepdf.Ref{}, gs: map[string]onepdf.Ref{}, sh: map[string]onepdf.Ref{}}
}

// dict builds the /Resources dictionary. Font entries are filled in when the
// file is finished, once the font objects exist.
func (r *resSet) dict() *onepdf.Dict {
	d := onepdf.NewDict()
	put := func(key string, m map[string]onepdf.Ref) {
		if len(m) == 0 {
			return
		}
		sub := onepdf.NewDict()
		for _, k := range sortedKeys(m) {
			sub.Set(k, m[k])
		}
		d.Set(key, sub)
	}
	put("XObject", r.xobj)
	put("ExtGState", r.gs)
	put("Shading", r.sh)
	d.Set("ProcSet", onepdf.NewArray(onepdf.Name("PDF"), onepdf.Name("Text"), onepdf.Name("ImageB"), onepdf.Name("ImageC"), onepdf.Name("ImageI")))
	return d
}

// emitter writes the items of one display list as the content of one page or
// one form.
type emitter struct {
	w    *Writer
	ctx  context.Context
	l    *onerender.DisplayList
	c    content
	res  *resSet
	page int // page index, for marked content
	// pageToPt maps the list's root space to PDF user space (y up, points);
	// the stream starts with it applied, so everything else is in CSS px.
	ctm    matrix // current transform from the local space to root space
	clipPx onerender.Rect
	stack  []frame
	qdepth int
	// fill is the non-stroking colour the stream has set, if it knows it; the
	// states saved by q wait in fills. A colour that is already current is
	// not written again.
	curFill [3]float64
	fillSet bool
	fills   []fillState
	tags    *tagInst
	isForm  bool
	depth   int // form nesting
	// open marked-content sequence
	mcOpen bool
	mcFor  *tagInst
	mcArt  bool
	mcids  int // marked-content sequences of the page so far
	pg     pageGeom
	err    error
}

func (e *emitter) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *emitter) q() {
	e.c.raw("q\n")
	e.qdepth++
	e.fills = append(e.fills, fillState{e.curFill, e.fillSet})
}

func (e *emitter) bigQ() {
	e.c.raw("Q\n")
	e.qdepth--
	if n := len(e.fills); n > 0 {
		e.curFill, e.fillSet = e.fills[n-1].col, e.fills[n-1].set
		e.fills = e.fills[:n-1]
	} else {
		e.fillSet = false
	}
}

type fillState struct {
	col [3]float64
	set bool
}

// closeMC ends the open marked-content sequence, if any.
func (e *emitter) closeMC() {
	if e.mcOpen {
		e.c.raw("EMC\n")
		e.mcOpen = false
		e.mcFor = nil
	}
}

// mark opens the marked content the next drawing belongs to: the innermost
// open element's, or an artifact when there is none. Neighbouring drawings of
// one element share a sequence.
func (e *emitter) mark(bounds onerender.Rect, text string) {
	if !e.w.tagged() || e.isForm {
		return
	}
	t := e.tags
	// Every open scope learns the area and text drawn inside it; links use
	// both for their annotation.
	for x := t; x != nil; x = x.parent {
		if x.link == "" {
			continue
		}
		if bounds.W > 0 && bounds.H > 0 {
			x.bounds = unionR(x.bounds, bounds)
		}
		if text != "" && len(x.text) < 512 {
			x.text = append(x.text, text...)
		}
	}
	if t != nil && !t.artifact && t.role == "LI" {
		// Content of a list item that is not a tag of its own: the label
		// is a tag of its own, so this is the body.
		t = e.bodyOf(t)
	}
	art := t == nil || t.artifact
	if e.mcOpen && e.mcFor == t && e.mcArt == art {
		return
	}
	e.closeMC()
	if art {
		e.c.raw("/Artifact BMC\n")
	} else {
		mcid := e.mcids
		e.mcids++
		e.w.st.addMCID(t.elem, e.page, mcid)
		e.c.name(t.role)
		e.c.raw("<</MCID ")
		e.c.b = strconv.AppendInt(e.c.b, int64(mcid), 10)
		e.c.raw(">> BDC\n")
	}
	e.mcOpen, e.mcFor, e.mcArt = true, t, art
}

// run writes items from..to-1.
func (e *emitter) run(from, to int) {
	items := e.l.Items()
	for i := from; i < to && e.err == nil; i++ {
		if e.ctx != nil && i&255 == 0 {
			if err := e.ctx.Err(); err != nil {
				e.fail(err)
				return
			}
		}
		it := &items[i]
		k := it.Kind
		switch {
		case k.IsPush():
			if next := e.push(i, it); next > i {
				i = next
			}
		case k.IsPop():
			e.pop()
		default:
			e.leaf(i, it)
		}
	}
}

func (e *emitter) pop() {
	if len(e.stack) == 0 {
		return
	}
	f := e.stack[len(e.stack)-1]
	e.stack = e.stack[:len(e.stack)-1]
	e.closeMC()
	for k := 0; k < f.qs; k++ {
		e.bigQ()
	}
	if f.kind == onerender.ItemBeginTag {
		e.tags = f.tag.parent
		e.closeTag(f.tag)
		e.w.freeTag(f.tag)
	}
	e.ctm = f.ctm
}

// push opens a scope. It returns the index to continue after when the whole
// scope was written already (an island or a form), or -1.
func (e *emitter) push(i int, it *onerender.Item) int {
	f := frame{kind: it.Kind, ctm: e.ctm}
	skip := func() int {
		if m := int(it.Match); m > i {
			return m
		}
		return len(e.l.Items())
	}
	switch it.Kind {
	case onerender.ItemPushClipRect, onerender.ItemPushClipRRect, onerender.ItemPushClipPath:
		e.closeMC()
		if e.qdepth < maxQDepth {
			e.q()
			f.qs = 1
			switch it.Kind {
			case onerender.ItemPushClipRect:
				e.c.rectOp(it.Rect)
				e.c.op("W")
			case onerender.ItemPushClipRRect:
				e.c.rrectOp(it.Rect, it.Radii)
				e.c.op("W")
			default:
				e.c.pathOps(e.l.PathOf(i))
				if it.Rule == onerender.FillEvenOdd {
					e.c.op("W*")
				} else {
					e.c.op("W")
				}
			}
			e.c.op("n")
		} else {
			e.w.diag(onerender.DiagLimitExceeded, "a clip is nested too deeply and was left out")
		}
	case onerender.ItemPushTransform, onerender.ItemPushTransform3D:
		var m matrix
		if it.Kind == onerender.ItemPushTransform {
			m = fromCSS(it.Matrix)
		} else {
			m3 := e.l.Matrix3D(i)
			if m3 == nil {
				m = identity
			} else {
				w := m3[15]
				if !(w > 0) {
					w = 1
				}
				m = matrix{m3[0] / w, m3[1] / w, m3[4] / w, m3[5] / w, m3[12] / w, m3[13] / w}
				e.w.diag(onerender.DiagUnsupported, "a 3D transform was flattened to its 2D part")
			}
		}
		e.closeMC()
		if e.qdepth < maxQDepth {
			e.q()
			f.qs = 1
			e.c.op("cm", m[0], m[1], m[2], m[3], m[4], m[5])
			e.ctm = m.mul(e.ctm)
		} else {
			e.w.diag(onerender.DiagLimitExceeded, "a transform is nested too deeply and was left out")
		}
	case onerender.ItemPushGroup:
		op, bm := it.Opacity, it.Blend
		if op >= 0.9999 && bm == onerender.BlendNormal {
			// nothing to isolate
			break
		}
		return e.group(i, it, op, blendName(bm), nil)
	case onerender.ItemPushFilter:
		ops := e.l.FilterOf(i)
		if op, ok := opacityOnly(ops); ok {
			if op >= 0.9999 {
				break
			}
			return e.group(i, it, op, "", nil)
		}
		return e.islandRange(i, int(it.Match))
	case onerender.ItemPushMask:
		return e.islandRange(i, int(it.Match))
	case onerender.ItemPushMaskLayer:
		return skip()
	case onerender.ItemPushHost:
		// draws nothing
	case onerender.ItemBeginTag:
		td := e.l.TagOf(i)
		var t *tagInst
		if td != nil {
			t = e.openTag(i, it, td)
		}
		if t == nil {
			t = e.w.newTag(tagInst{elem: -1, artifact: true, parent: e.tags})
			if e.tags != nil {
				t.artifact = e.tags.artifact
				t.elem = e.tags.elem
				t.role = e.tags.role
			}
		}
		e.closeMC()
		f.tag = t
		e.tags = t
	}
	e.stack = append(e.stack, f)
	return -1
}

func blendName(b onerender.BlendMode) string {
	switch b {
	case onerender.BlendMultiply:
		return "Multiply"
	case onerender.BlendScreen:
		return "Screen"
	case onerender.BlendOverlay:
		return "Overlay"
	case onerender.BlendDarken:
		return "Darken"
	case onerender.BlendLighten:
		return "Lighten"
	case onerender.BlendColorDodge:
		return "ColorDodge"
	case onerender.BlendColorBurn:
		return "ColorBurn"
	case onerender.BlendHardLight:
		return "HardLight"
	case onerender.BlendSoftLight:
		return "SoftLight"
	case onerender.BlendDifference:
		return "Difference"
	case onerender.BlendExclusion:
		return "Exclusion"
	case onerender.BlendHue:
		return "Hue"
	case onerender.BlendSaturation:
		return "Saturation"
	case onerender.BlendColor:
		return "Color"
	case onerender.BlendLuminosity:
		return "Luminosity"
	}
	return ""
}

// opacityOnly reports whether a filter chain only changes opacity, and by how
// much (Filter Effects 1 section 5.6).
func opacityOnly(ops []onerender.FilterOp) (float64, bool) {
	if len(ops) == 0 {
		return 1, false
	}
	o := 1.0
	for _, op := range ops {
		if op.Kind != onerender.FilterOpacity {
			return 0, false
		}
		a := op.A
		if !(a > 0) {
			a = 0
		}
		if a > 1 {
			a = 1
		}
		o = float64(o * a)
	}
	return o, true
}

// group writes the scope at i as an isolated group of the given opacity and
// blend mode. A group of one drawing needs no form; a bigger one becomes a
// transparency-group form so overlapping children do not show through each
// other.
func (e *emitter) group(i int, it *onerender.Item, opacity float64, blend string, _ any) int {
	m := int(it.Match)
	if m <= i {
		m = len(e.l.Items())
	}
	leaves := 0
	items := e.l.Items()
	for k := i + 1; k < m && leaves < 2; k++ {
		if !items[k].Kind.IsPush() && !items[k].Kind.IsPop() {
			leaves++
		}
	}
	e.closeMC()
	if leaves == 0 {
		return m
	}
	if leaves == 1 && blend == "" {
		// A single drawing takes the opacity itself.
		e.q()
		e.useGS(opacity, opacity, "")
		e.runInline(i+1, m)
		e.closeMC()
		e.bigQ()
		return m
	}
	if e.depth >= maxFormDepth {
		e.w.diag(onerender.DiagLimitExceeded, "groups are nested too deeply; the inner ones were flattened")
		return -1
	}
	// A form that draws the group's content in the current local space.
	child := e.child()
	child.run(i+1, m)
	child.closeMC()
	if child.err != nil {
		e.fail(child.err)
		return m
	}
	name := e.w.addForm(child, e.localPage(), true, e.res)
	e.mark(onerender.Rect{}, "")
	e.q()
	e.useGS(opacity, opacity, blend)
	e.c.name(name)
	e.c.raw("Do\n")
	e.bigQ()
	return m
}

// runInline writes the items between a scope's push and pop in this emitter,
// with the scope already open around them.
func (e *emitter) runInline(from, to int) {
	base := len(e.stack)
	e.run(from, to)
	for len(e.stack) > base {
		e.pop()
	}
}

// child returns an emitter for a form XObject drawn in the current local
// space.
func (e *emitter) child() *emitter {
	return &emitter{w: e.w, ctx: e.ctx, l: e.l, res: newResSet(), page: e.page, ctm: identity, isForm: true, depth: e.depth + 1, clipPx: e.clipPx}
}

// localPage returns the part of the local space the page shows: the page
// rectangle seen through the inverse of the current transform, with a margin.
func (e *emitter) localPage() onerender.Rect {
	inv, ok := e.ctm.invert()
	r := e.clipPx
	if !ok {
		return r
	}
	x0, y0, x1, y1 := 1e18, 1e18, -1e18, -1e18
	for _, p := range [4][2]float64{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X + r.W, r.Y + r.H}, {r.X, r.Y + r.H}} {
		x, y := inv.apply(p[0], p[1])
		x0, x1 = min(x0, x), max(x1, x)
		y0, y1 = min(y0, y), max(y1, y)
	}
	return onerender.Rect{X: x0 - 1, Y: y0 - 1, W: x1 - x0 + 2, H: y1 - y0 + 2}
}

// leaf writes one drawing item.
func (e *emitter) leaf(i int, it *onerender.Item) {
	if !(it.Root.W > 0 && it.Root.H > 0) && it.Kind != onerender.ItemBackdropFilter {
		return
	}
	if it.Root.X > e.clipPx.X+e.clipPx.W || it.Root.Y > e.clipPx.Y+e.clipPx.H || it.Root.X+it.Root.W < e.clipPx.X || it.Root.Y+it.Root.H < e.clipPx.Y {
		return
	}
	switch it.Kind {
	case onerender.ItemFillRect, onerender.ItemFillRoundedRect, onerender.ItemFillPath:
		e.fill(i, it)
	case onerender.ItemBorder:
		e.border(i, it)
	case onerender.ItemBoxShadow:
		e.shadow(i, it)
	case onerender.ItemImage:
		e.image(i, it)
	case onerender.ItemGlyphRun:
		e.run1(i, it)
	case onerender.ItemSVG:
		e.islandLeaf(i, it)
	case onerender.ItemBackdropFilter:
		e.w.diag(onerender.DiagUnsupported, "a backdrop filter is not drawn in PDF")
	}
}

func (e *emitter) run1(i int, it *onerender.Item) {
	e.text(i, it)
}
