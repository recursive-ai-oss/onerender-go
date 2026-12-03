package pdf

import (
	"slices"
	"strconv"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// The structure tree is built while the pages are written and turned into
// objects when the file is finished (ISO 32000-1 14.7). Elements are numbered
// in creation order, so a parent always has a lower number than its children
// and no walk needs recursion.

const (
	kidElem = iota
	kidMCID
	kidAnnot
)

type structKid struct {
	kind int
	elem int // kidElem: the child
	page int // kidMCID: the page
	mcid int
	ann  int // kidAnnot: index in the writer's link list
}

type structElem struct {
	role     string
	parent   int
	alt      string
	lang     string
	scope    string
	col, row int
	owner    uint32
	kids     []structKid
	page     int // page of the first marked content, -1 none
}

type mergeKey struct {
	parent int
	role   string
	owner  uint32
}

type structure struct {
	elems []structElem
	merge map[mergeKey]int
	// dataTables holds the boxes of tables that have a header cell.
	dataTables map[uint32]bool
}

func newStructure() *structure {
	return &structure{elems: []structElem{{role: "Document", parent: -1, page: -1}}, merge: map[mergeKey]int{}, dataTables: map[uint32]bool{}}
}

// maxStructDepth is how deep an element may nest; deeper ones fold into their
// parent, as no consumer follows a chain longer than this.
const maxStructDepth = 96

func (s *structure) depth(i int) int {
	d := 0
	for ; i > 0 && d <= maxStructDepth+1; i = s.elems[i].parent {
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
	k := mergeKey{parent, role, owner}
	if owner != 0 {
		if i, ok := s.merge[k]; ok {
			return i
		}
	}
	e := structElem{role: role, parent: parent, alt: td.Alt, lang: td.Lang, owner: owner, page: -1}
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
		e.col = td.ColSpan
	}
	if td.RowSpan > 1 {
		e.row = td.RowSpan
	}
	i := len(s.elems)
	if len(s.elems) == cap(s.elems) {
		// Double the list: append's gentler growth for long lists copies it
		// many more times, and a tagged long document has tens of thousands.
		s.elems = slices.Grow(s.elems, max(len(s.elems), 64))
	}
	s.elems = append(s.elems, e)
	s.elems[parent].kids = append(s.elems[parent].kids, structKid{kind: kidElem, elem: i})
	if owner != 0 {
		s.merge[k] = i
	}
	return i
}

func (s *structure) addMCID(elem, page, mcid int) {
	e := &s.elems[elem]
	if e.page < 0 {
		e.page = page
	}
	e.kids = append(e.kids, structKid{kind: kidMCID, page: page, mcid: mcid})
}

func (s *structure) addAnnot(elem, ann int) {
	s.elems[elem].kids = append(s.elems[elem].kids, structKid{kind: kidAnnot, ann: ann})
}

// structRole maps a tag to the structure type written for it. The painter's
// role is the starting point; the element name refines it with the HTML
// mapping of PDF 2.0 and HTML-AAM.
func structRole(td *onerender.TagData) string {
	switch e := td.Element; e {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return "H" + e[1:]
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
		li.body = &tagInst{elem: idx, role: "LBody", parent: li}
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
		return &tagInst{elem: -1, artifact: true, parent: e.tags}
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
		t := &tagInst{elem: pelem, role: "", layoutTable: true, parent: e.tags}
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
	t := &tagInst{elem: idx, role: e.w.st.elems[idx].role, parent: e.tags}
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
	refs := make([]onepdf.Ref, len(s.elems))
	for i := range s.elems {
		refs[i], err = doc.AddObject(onepdf.NewDict())
		if err != nil {
			return onepdf.Ref{}, err
		}
	}
	// Marked content of each page, to give the parent tree.
	pageMC := make([][]onepdf.Object, len(w.pages))
	for p := range w.pages {
		pageMC[p] = make([]onepdf.Object, len(w.pages[p].mcids))
	}
	for i := range s.elems {
		el := &s.elems[i]
		d := onepdf.NewDict()
		d.Set("Type", onepdf.Name("StructElem"))
		d.Set("S", onepdf.Name(el.role))
		if el.parent < 0 {
			d.Set("P", rootRef)
		} else {
			d.Set("P", refs[el.parent])
		}
		if el.page >= 0 && el.page < len(w.pages) {
			d.Set("Pg", w.pages[el.page].ref)
		}
		if el.alt != "" {
			d.Set("Alt", onepdf.TextString(el.alt))
		}
		if el.lang != "" {
			d.Set("Lang", onepdf.TextString(el.lang))
		}
		if el.scope != "" || el.col > 0 || el.row > 0 {
			a := onepdf.NewDict()
			a.Set("O", onepdf.Name("Table"))
			if el.scope != "" {
				a.Set("Scope", onepdf.Name(el.scope))
			}
			if el.col > 0 {
				a.Set("ColSpan", onepdf.Int(el.col))
			}
			if el.row > 0 {
				a.Set("RowSpan", onepdf.Int(el.row))
			}
			d.Set("A", a)
		}
		var kids []onepdf.Object
		for _, k := range el.kids {
			switch k.kind {
			case kidElem:
				kids = append(kids, refs[k.elem])
			case kidMCID:
				if k.page == el.page {
					kids = append(kids, onepdf.Int(k.mcid))
				} else {
					m := onepdf.NewDict()
					m.Set("Type", onepdf.Name("MCR"))
					m.Set("Pg", w.pages[k.page].ref)
					m.Set("MCID", onepdf.Int(k.mcid))
					kids = append(kids, m)
				}
				if k.page < len(pageMC) && k.mcid < len(pageMC[k.page]) {
					pageMC[k.page][k.mcid] = refs[i]
				}
			case kidAnnot:
				if k.ann < len(annotRef) && !annotRef[k.ann].IsZero() {
					o := onepdf.NewDict()
					o.Set("Type", onepdf.Name("OBJR"))
					o.Set("Obj", annotRef[k.ann])
					o.Set("Pg", w.pages[annotPage[k.ann]].ref)
					kids = append(kids, o)
				}
			}
		}
		switch len(kids) {
		case 0:
		case 1:
			d.Set("K", kids[0])
		default:
			d.Set("K", onepdf.NewArray(kids...))
		}
		if err := doc.SetObject(refs[i].Number, d); err != nil {
			return onepdf.Ref{}, err
		}
	}
	// The parent tree maps each page's and annotation's key to its elements.
	nums := onepdf.NewArray()
	for p := range w.pages {
		if len(pageMC[p]) == 0 {
			continue
		}
		arr := onepdf.NewArray()
		for _, o := range pageMC[p] {
			if o == nil {
				arr.Append(onepdf.Int(0))
				continue
			}
			arr.Append(o)
		}
		nums.Append(onepdf.Int(p))
		nums.Append(arr)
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
	root := onepdf.NewDict()
	root.Set("Type", onepdf.Name("StructTreeRoot"))
	root.Set("K", refs[0])
	root.Set("ParentTree", ptRef)
	root.Set("ParentTreeNextKey", onepdf.Int(len(w.pages)+len(annotKey)))
	if err := doc.SetObject(rootRef.Number, root); err != nil {
		return onepdf.Ref{}, err
	}
	return rootRef, nil
}

var _ = strconv.Itoa
