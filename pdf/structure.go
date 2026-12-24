package pdf

import (
	"fmt"
	"math"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// The structure tree is built while the pages are written and turned into
// objects when the file is finished (ISO 32000-1 14.7). Elements are numbered
// in creation order, so a parent always has a lower number than its children
// and no walk needs recursion.

const (
	kidElem = iota + 1
	kidMCID
	kidAnnot
)

// structKid is one child of an element. The children of all elements share
// one list, each naming the next child of the same parent, so that an element
// with a child or two has no slice of its own.
type structKid struct {
	kind uint8
	ref  int32 // kidElem: the child; kidAnnot: index in the writer's link list
	page int32 // kidMCID: the page
	mcid int32
	next int32 // index of the next child, 0 after the last
}

type structElem struct {
	role string
	// text holds the alternative text and language, which few elements have.
	text     *elemText
	owner    uint32
	parent   int32
	page     int32 // page of the first marked content, -1 none
	first    int32 // first and last child, 0 none
	last     int32
	col, row int32
	scope    string // a constant: "Row", "Column", "Both" or empty
}

type elemText struct{ alt, lang string }

func (e *structElem) alt() string {
	if e.text == nil {
		return ""
	}
	return e.text.alt
}

// blockSize is how many entries one block of a blockList holds.
const blockSize = 256

// blockList is a list that grows by whole blocks: a tagged long document has
// tens of thousands of entries, and growing one slice would copy them over
// and over.
type blockList[T any] struct {
	blocks []*[blockSize]T
	n      int
}

func (l *blockList[T]) add(v T) int {
	if l.n == len(l.blocks)*blockSize {
		l.blocks = append(l.blocks, new([blockSize]T))
	}
	*l.at(l.n) = v
	l.n++
	return l.n - 1
}

// at returns entry i; the pointer stays good while the list grows.
func (l *blockList[T]) at(i int) *T { return &l.blocks[i/blockSize][i%blockSize] }

type mergeKey struct {
	parent int32
	owner  uint32
	role   string
}

type structure struct {
	elems blockList[structElem]
	// kids holds the children of every element; entry 0 is unused, so that 0
	// means none.
	kids  blockList[structKid]
	merge map[mergeKey]int32
	// dataTables holds the boxes of tables that have a header cell.
	dataTables map[uint32]bool
}

func newStructure() *structure {
	s := &structure{merge: map[mergeKey]int32{}, dataTables: map[uint32]bool{}}
	s.elems.add(structElem{role: "Document", parent: -1, page: -1})
	s.kids.add(structKid{})
	return s
}

// addKid appends a child to an element.
func (s *structure) addKid(elem int, k structKid) {
	i := int32(s.kids.add(k))
	e := s.elems.at(elem)
	if e.first == 0 {
		e.first = i
	} else {
		s.kids.at(int(e.last)).next = i
	}
	e.last = i
}

// maxStructDepth is how deep an element may nest; deeper ones fold into their
// parent, as no consumer follows a chain longer than this.
const maxStructDepth = 96

func (s *structure) depth(i int) int {
	d := 0
	for ; i > 0 && d <= maxStructDepth+1; i = int(s.elems.at(i).parent) {
		d++
	}
	return d
}

// elem returns the element for a tag scope: an existing one when the same
// box was already tagged under the same parent (a box that continues on the
// next page is one element), else a new child of parent.
func (s *structure) elem(parent int, td *onerender.TagData, role string, owner uint32) int {
	if parent < 0 {
		parent = 0
	}
	if role == "Document" {
		return 0
	}
	if s.depth(parent) >= maxStructDepth {
		return parent
	}
	k := mergeKey{int32(parent), owner, role}
	if owner != 0 {
		if i, ok := s.merge[k]; ok {
			return int(i)
		}
	}
	e := structElem{role: role, parent: int32(parent), owner: owner, page: -1}
	if td.Alt != "" || td.Lang != "" {
		e.text = &elemText{alt: td.Alt, lang: td.Lang}
	}
	switch td.Scope {
	case "row", "rowgroup", "Row":
		e.scope = "Row"
	case "col", "colgroup", "Column":
		e.scope = "Column"
	case "both", "Both":
		e.scope = "Both"
	}
	if role == "TH" && e.scope == "" {
		e.scope = "Column"
	}
	if td.ColSpan > 1 {
		e.col = clamp32(td.ColSpan)
	}
	if td.RowSpan > 1 {
		e.row = clamp32(td.RowSpan)
	}
	i := s.elems.add(e)
	s.addKid(parent, structKid{kind: kidElem, ref: int32(i)})
	if owner != 0 {
		s.merge[k] = int32(i)
	}
	return i
}

// clamp32 keeps a span within what an element stores.
func clamp32(n int) int32 { return int32(min(n, math.MaxInt32)) }

func (s *structure) addMCID(elem, page, mcid int) {
	e := s.elems.at(elem)
	if e.page < 0 {
		e.page = int32(page)
	}
	s.addKid(elem, structKid{kind: kidMCID, page: int32(page), mcid: int32(mcid)})
}

func (s *structure) addAnnot(elem, ann int) {
	s.addKid(elem, structKid{kind: kidAnnot, ref: int32(ann)})
}

// structRole maps a tag to the structure type written for it. The painter's
// role is the starting point; the element name refines it with the HTML
// mapping of PDF 2.0 and HTML-AAM.
func structRole(td *onerender.TagData) string {
	switch e := td.Element; e {
	case "h1":
		return "H1"
	case "h2":
		return "H2"
	case "h3":
		return "H3"
	case "h4":
		return "H4"
	case "h5":
		return "H5"
	case "h6":
		return "H6"
	case "p", "pre", "dt", "dd":
		return "P"
	case "blockquote":
		return "BlockQuote"
	case "ul", "ol", "menu":
		return "L"
	case "li":
		return "LI"
	case "table":
		return "Table"
	case "thead":
		return "THead"
	case "tbody":
		return "TBody"
	case "tfoot":
		return "TFoot"
	case "tr":
		return "TR"
	case "th":
		return "TH"
	case "td":
		return "TD"
	case "caption", "figcaption":
		return "Caption"
	case "a":
		return "Link"
	case "code", "kbd", "samp":
		return "Code"
	case "img", "svg", "picture", "figure":
		return "Figure"
	case "section", "article":
		return "Sect"
	case "div", "main", "nav", "aside", "header", "footer", "form", "fieldset", "address", "dl":
		return "Div"
	case "::marker":
		return "Lbl"
	}
	return string(td.Role)
}

func isTableRole(r string) bool {
	switch r {
	case "Table", "THead", "TBody", "TFoot", "TR", "TH", "TD":
		return true
	}
	return false
}

// hasHeaderCell reports whether a table scope holds a header cell: only a
// table with one is a data table; the others are layout and stay untagged
// (ISO 14289-1 7.5).
func (e *emitter) hasHeaderCell(from, to int) bool {
	items := e.l.Items()
	for k := from + 1; k < to && k < len(items); k++ {
		if items[k].Kind == onerender.ItemBeginTag {
			if td := e.l.TagOf(k); td != nil && td.Role == onerender.TagTH {
				return true
			}
		}
	}
	return false
}

// holdsImage reports whether a described image or SVG is tagged inside the
// scope.
func (e *emitter) holdsImage(from, to int) bool {
	items := e.l.Items()
	for k := from + 1; k < to && k < len(items); k++ {
		if items[k].Kind == onerender.ItemBeginTag {
			if td := e.l.TagOf(k); td != nil && td.Role == onerender.TagFigure && (td.Element == "img" || td.Element == "svg") {
				return true
			}
		}
	}
	return false
}

// bodyOf returns the instance that stands for the body of a list item: the
// item's content that is not its label.
func (e *emitter) bodyOf(li *tagInst) *tagInst {
	if li.body == nil {
		idx := e.w.st.elem(li.elem, &onerender.TagData{}, "LBody", 0)
		li.body = e.w.newTag(tagInst{elem: idx, role: "LBody", parent: li})
	}
	return li.body
}

// openTag starts the structure element of a tag scope and returns its
// instance; nil when the scope adds no element (untagged output, or inside a
// form). A scope that is not structure here (a layout table) returns an
// instance that stands for its parent.
func (e *emitter) openTag(i int, it *onerender.Item, td *onerender.TagData) *tagInst {
	if !e.w.tagged() || e.isForm {
		return nil
	}
	if td.Role == onerender.TagArtifact || (e.tags != nil && e.tags.artifact) {
		return e.w.newTag(tagInst{elem: -1, artifact: true, parent: e.tags})
	}
	role := structRole(td)
	if td.Element == "figure" && !e.holdsImage(i, int(it.Match)) {
		// A figure with no picture in it is only a container.
		role = "Div"
	}
	parent := e.tags
	if parent != nil && parent.role == "LI" && role != "Lbl" {
		parent = e.bodyOf(parent)
	}
	pelem := 0
	if parent != nil {
		pelem = parent.elem
	}
	layout := parent != nil && parent.layoutTable
	if role == "Table" && !layout {
		// A table that continues on a later page is the data table it was
		// on the first, though the header row may lie on that one.
		owner := it.ID.Owner()
		if e.hasHeaderCell(i, int(it.Match)) {
			e.w.st.dataTables[owner] = true
		}
		layout = !e.w.st.dataTables[owner]
	}
	if layout && (isTableRole(role) || (role == "Caption" && parent != nil && parent.layoutTable)) {
		t := e.w.newTag(tagInst{elem: pelem, layoutTable: true, parent: e.tags})
		if parent != nil {
			t.role = parent.role
			t.link = ""
		}
		if t.role == "" {
			t.role = "Document"
		}
		return t
	}
	idx := e.w.st.elem(pelem, td, role, it.ID.Owner())
	t := e.w.newTag(tagInst{elem: idx, role: e.w.st.elems.at(idx).role, parent: e.tags})
	if role == "Link" && td.Link != "" {
		t.link = td.Link
	}
	if idx == 0 {
		t.role = "Document"
	}
	return t
}

// closeTag ends a tag scope: a link becomes an annotation over the area its
// content covered.
func (e *emitter) closeTag(t *tagInst) {
	if t == nil || t.link == "" || e.isForm {
		return
	}
	if !(t.bounds.W > 0 && t.bounds.H > 0) {
		return
	}
	idx := e.w.addLink(e.page, e.pg, t.bounds, t.link, string(t.text), t.elem)
	if idx >= 0 {
		e.w.st.addAnnot(t.elem, idx)
	}
}

// buildStructure writes the structure tree objects and returns the
// StructTreeRoot reference. annots maps a link index to its annotation
// reference and StructParent key.
func (w *Writer) buildStructure(annotRef []onepdf.Ref, annotKey []int, annotPage []int) (onepdf.Ref, error) {
	doc := w.doc
	s := w.st
	rootRef, err := doc.AddObject(onepdf.NewDict())
	if err != nil {
		return onepdf.Ref{}, err
	}
	// The elements take the object numbers that follow the root's, in order,
	// so a parent can name its children before they are written and each
	// element is one dictionary. A reference or name used many times is put in
	// an interface once.
	refs := make([]onepdf.Object, s.elems.n)
	for i := range refs {
		refs[i] = onepdf.Ref{Number: rootRef.Number + 1 + i}
	}
	var root onepdf.Object = rootRef
	pageRefs := make([]onepdf.Object, len(w.pages))
	for p := range w.pages {
		pageRefs[p] = w.pages[p].ref
	}
	names := map[string]onepdf.Object{}
	name := func(n string) onepdf.Object {
		o, ok := names[n]
		if !ok {
			o = onepdf.Name(n)
			names[n] = o
		}
		return o
	}
	// Marked content of each page, to give the parent tree.
	pageMC := make([][]onepdf.Object, len(w.pages))
	for p := range w.pages {
		pageMC[p] = make([]onepdf.Object, w.pages[p].mcids)
	}
	var kids []onepdf.Object // the children of one element, reused
	for i := range refs {
		el := s.elems.at(i)
		d := onepdf.NewDict()
		d.Set("Type", onepdf.Name("StructElem"))
		d.Set("S", name(el.role))
		if el.parent < 0 {
			d.Set("P", root)
		} else {
			d.Set("P", refs[el.parent])
		}
		if el.page >= 0 && int(el.page) < len(w.pages) {
			d.Set("Pg", pageRefs[el.page])
		}
		if t := el.text; t != nil {
			if t.alt != "" {
				d.Set("Alt", onepdf.TextString(t.alt))
			}
			if t.lang != "" {
				d.Set("Lang", onepdf.TextString(t.lang))
			}
		}
		if el.scope != "" || el.col > 0 || el.row > 0 {
			a := onepdf.NewDict()
			a.Set("O", onepdf.Name("Table"))
			if el.scope != "" {
				a.Set("Scope", name(el.scope))
			}
			if el.col > 0 {
				a.Set("ColSpan", onepdf.Int(el.col))
			}
			if el.row > 0 {
				a.Set("RowSpan", onepdf.Int(el.row))
			}
			d.Set("A", a)
		}
		kids = kids[:0]
		for n := el.first; n != 0; {
			k := s.kids.at(int(n))
			n = k.next
			switch k.kind {
			case kidElem:
				kids = append(kids, refs[k.ref])
			case kidMCID:
				if k.page == el.page {
					kids = append(kids, onepdf.Int(k.mcid))
				} else {
					m := onepdf.NewDict()
					m.Set("Type", onepdf.Name("MCR"))
					m.Set("Pg", pageRefs[k.page])
					m.Set("MCID", onepdf.Int(k.mcid))
					kids = append(kids, m)
				}
				if int(k.page) < len(pageMC) && int(k.mcid) < len(pageMC[k.page]) {
					pageMC[k.page][k.mcid] = refs[i]
				}
			case kidAnnot:
				if a := int(k.ref); a < len(annotRef) && !annotRef[a].IsZero() {
					o := onepdf.NewDict()
					o.Set("Type", onepdf.Name("OBJR"))
					o.Set("Obj", annotRef[a])
					o.Set("Pg", pageRefs[annotPage[a]])
					kids = append(kids, o)
				}
			}
		}
		switch len(kids) {
		case 0:
		case 1:
			d.Set("K", kids[0])
		default:
			d.Set("K", onepdf.NewArray(kids...)) // NewArray copies
		}
		ref, err := doc.AddObject(d)
		if err != nil {
			return onepdf.Ref{}, err
		}
		if ref.Number != rootRef.Number+1+i {
			return onepdf.Ref{}, fmt.Errorf("pdf: structure element %d is object %d", i, ref.Number)
		}
	}
	// The parent tree maps each page's and annotation's key to its elements.
	nums := onepdf.NewArray()
	for p := range w.pages {
		if len(pageMC[p]) == 0 {
			continue
		}
		for i, o := range pageMC[p] {
			if o == nil {
				pageMC[p][i] = onepdf.Int(0)
			}
		}
		nums.Append(onepdf.Int(p))
		nums.Append(onepdf.NewArray(pageMC[p]...))
	}
	for k, key := range annotKey {
		if annotRef[k].IsZero() {
			continue
		}
		ownerElem := w.links[k].elem
		nums.Append(onepdf.Int(key))
		nums.Append(refs[ownerElem])
	}
	pt := onepdf.NewDict()
	pt.Set("Nums", nums)
	ptRef, err := doc.AddObject(pt)
	if err != nil {
		return onepdf.Ref{}, err
	}
	tree := onepdf.NewDict()
	tree.Set("Type", onepdf.Name("StructTreeRoot"))
	tree.Set("K", refs[0])
	tree.Set("ParentTree", ptRef)
	tree.Set("ParentTreeNextKey", onepdf.Int(len(w.pages)+len(annotKey)))
	if err := doc.SetObject(rootRef.Number, tree); err != nil {
		return onepdf.Ref{}, err
	}
	return rootRef, nil
}
