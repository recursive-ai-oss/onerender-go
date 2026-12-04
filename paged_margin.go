package onerender

import (
	"math"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Margin boxes (CSS Paged Media 3 section 5). Each box's content is laid out
// as a small document of its own, in a page that inherits the root
// element's inherited properties; the sizes of the boxes along one side of
// the page follow the algorithm of section 5.3.

// marginSides groups the boxes of one side of the page area: start, centre
// and end.
var marginSides = [4][3]string{
	{"top-left", "top-center", "top-right"},
	{"bottom-left", "bottom-center", "bottom-right"},
	{"left-top", "left-middle", "left-bottom"},
	{"right-top", "right-middle", "right-bottom"},
}

var marginCorners = [4]string{"top-left-corner", "top-right-corner", "bottom-left-corner", "bottom-right-corner"}

// defaultBoxDecls is the user-agent style of each margin box (CSS Paged
// Media 3 section 5.2).
func defaultBoxDecls(name string) string {
	align, valign := "center", "middle"
	switch name {
	case "top-left", "bottom-left":
		align = "left"
	case "top-right", "bottom-right":
		align = "right"
	case "top-left-corner", "bottom-left-corner":
		align = "right"
	case "top-right-corner", "bottom-right-corner":
		align = "left"
	case "left-top", "right-top":
		valign = "top"
	case "left-bottom", "right-bottom":
		valign = "bottom"
	}
	return "text-align:" + align + ";vertical-align:" + valign + ";"
}

// inheritedRootProps are the properties a margin box inherits from the
// root element.
var inheritedRootProps = []string{"font-family", "font-size", "font-style", "font-weight", "font-variant", "font-stretch",
	"line-height", "color", "direction", "letter-spacing", "word-spacing", "text-transform", "quotes", "hyphens"}

func escapeAttr(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '"':
			b.WriteString("&quot;")
		case '<':
			b.WriteString("&lt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func escapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// mbDoc is one margin box laid out as a small document.
type mbDoc struct {
	rect  Rect // the box's border box in the small page
	text  Rect // union of its text, in the box's own coordinates
	hasT  bool
	frag  *Fragment
	valid bool
}

// rootInherit returns the style attribute text carrying the root element's
// inherited properties.
func (pg *paginator) rootInherit() string {
	if pg.rootProps != "" || pg.p.styles == nil {
		return pg.rootProps
	}
	var b strings.Builder
	id := pg.p.rootBox.Node
	for _, name := range inheritedRootProps {
		if v, ok := pg.p.computedValue(id, "", name); ok && v != "" {
			b.WriteString(name + ":" + v + ";")
		}
	}
	pg.rootProps = b.String()
	if pg.rootProps == "" {
		pg.rootProps = " "
	}
	return pg.rootProps
}

// layoutBox lays one margin box out: decls are the author's declarations,
// text the generated text. width is the used width, or -1 for max-content.
// Heights are never forced: the caller places the content.
func (pg *paginator) layoutBox(name string, decls []pageDecl, text string, width float64) mbDoc {
	var st strings.Builder
	st.WriteString(defaultBoxDecls(name))
	for _, d := range decls {
		if d.name == "content" || d.name == "margin" || strings.HasPrefix(d.name, "margin-") || d.name == "position" || d.name == "float" || d.name == "display" {
			continue
		}
		st.WriteString(d.name + ":" + d.value + ";")
	}
	st.WriteString("margin:0!important;display:block!important;box-sizing:border-box!important;height:auto!important;")
	w := width
	if width < 0 {
		st.WriteString("width:max-content!important;")
		w = 1e5
	} else {
		st.WriteString("width:" + formatPx(width) + "!important;")
	}
	key := st.String() + "\x00" + text
	if m, ok := pg.mbCache[key]; ok {
		return m
	}
	out := pg.measureBox(st.String(), text, w)
	pg.mbCache[key] = out
	return out
}

// mbDiv finds the margin box's element in its small page.
func mbDiv(mp *Page) NodeID {
	t := mp.Tree()
	for c := t.FirstChild(t.Root()); c != NoNode; c = t.NextSibling(c) {
		if t.Tag(c) == "body" {
			for d := t.FirstChild(c); d != NoNode; d = t.NextSibling(d) {
				if t.Kind(d) == NodeElement {
					return d
				}
			}
		}
	}
	return NoNode
}

// findFragment returns the first box fragment of node id in a fragment tree.
func findFragment(root *Fragment, id NodeID) *Fragment {
	if root == nil {
		return nil
	}
	stack := []*Fragment{root}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Node == id && f.Kind == FragBox {
			return f
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			stack = append(stack, f.Children[i])
		}
	}
	return nil
}

// boxSpec describes one margin box along the axis a side is shared on.
type boxSpec struct {
	gen    bool
	fixed  bool
	fixedV float64
	maxC   float64
}

// distribute shares total among the start, centre and end boxes of a side
// (CSS Paged Media 3 section 5.3.1). The centre box stays centred, so the
// outer two take equal room unless one of them has a size of its own.
func distribute(total float64, s [3]boxSpec) [3]float64 {
	var out [3]float64
	val := func(x boxSpec) float64 {
		if !x.gen {
			return 0
		}
		if x.fixed {
			return x.fixedV
		}
		return x.maxC
	}
	fill := func(i int, auto float64) {
		if !s[i].gen {
			return
		}
		if s[i].fixed {
			out[i] = s[i].fixedV
		} else {
			out[i] = auto
		}
	}
	if s[1].gen {
		a, c := s[0], s[2]
		m := math.Max(val(a), val(c))
		var b float64
		switch {
		case s[1].fixed:
			b = s[1].fixedV
		case a.gen && a.fixed || c.gen && c.fixed:
			b = math.Max(0, total-2*m)
		default:
			bm := s[1].maxC
			if sum := bm + 2*m; sum > 0 {
				b = total * bm / sum
			} else {
				b = total
			}
		}
		out[1] = b
		side := math.Max(0, (total-b)/2)
		fill(0, side)
		fill(2, side)
		return out
	}
	a, c := s[0], s[2]
	switch {
	case a.gen && c.gen:
		switch {
		case a.fixed && c.fixed:
			out[0], out[2] = a.fixedV, c.fixedV
		case a.fixed:
			out[0], out[2] = a.fixedV, math.Max(0, total-a.fixedV)
		case c.fixed:
			out[2], out[0] = c.fixedV, math.Max(0, total-c.fixedV)
		default:
			if sum := a.maxC + c.maxC; sum > 0 {
				out[0] = total * a.maxC / sum
			} else {
				out[0] = total / 2
			}
			out[2] = total - out[0]
		}
	case a.gen:
		fill(0, total)
	case c.gen:
		fill(2, total)
	}
	return out
}

func lastDecl(decls []pageDecl, name string) (string, bool) {
	for i := len(decls) - 1; i >= 0; i-- {
		if decls[i].name == name {
			return decls[i].value, true
		}
	}
	return "", false
}

// declLength reads a width or height declaration against a basis; ok is
// false for auto and anything that is not a length.
func declLength(decls []pageDecl, name string, basis float64) (float64, bool) {
	v, ok := lastDecl(decls, name)
	if !ok {
		return 0, false
	}
	l, ok := ParseLength(v)
	if !ok || (l.Kind != LengthPx && l.Kind != LengthPercent && l.Kind != LengthCalc) {
		return 0, false
	}
	return math.Max(0, l.Resolve(basis)), true
}

// buildMarginBoxes generates and lays out the margin boxes of a page.
func (pg *paginator) buildMarginBoxes(pb *PageBox, ev *pageEval) {
	type mbInfo struct {
		name  string
		decls []pageDecl
		text  string
	}
	info := map[string]*mbInfo{}
	for _, name := range marginBoxNames {
		decls, ok := pb.style.boxes[name]
		if !ok {
			continue
		}
		cv, ok := lastDecl(decls, "content")
		if !ok {
			continue
		}
		items, ok := parsePageContent(cv)
		if !ok {
			continue
		}
		// A margin box inherits the page's own text properties; its own
		// declarations come after and win (CSS Paged Media 3 section 5.2).
		var all []pageDecl
		for _, d := range pb.style.decls {
			for _, ip := range inheritedRootProps {
				if d.name == ip {
					all = append(all, d)
					break
				}
			}
		}
		info[name] = &mbInfo{name: name, decls: append(all, decls...), text: evalPageContent(items, ev)}
	}
	if len(info) == 0 {
		return
	}
	place := func(name string, r Rect) {
		if mi := info[name]; mi != nil {
			pg.placeBox(pb, mi.name, mi.decls, mi.text, r)
		}
	}
	size := pb.Size
	m := pb.Margin
	ax, ay, aw, ah := pb.Area.X, pb.Area.Y, pb.Area.W, pb.Area.H
	// Corners are fixed in size.
	corners := [4]Rect{{0, 0, m[3], m[0]}, {size[0] - m[1], 0, m[1], m[0]}, {0, size[1] - m[2], m[3], m[2]}, {size[0] - m[1], size[1] - m[2], m[1], m[2]}}
	for i, n := range marginCorners {
		place(n, corners[i])
	}
	// Top and bottom boxes share the area's width.
	for si := 0; si < 2; si++ {
		names := marginSides[si]
		y, h := 0.0, m[0]
		if si == 1 {
			y, h = size[1]-m[2], m[2]
		}
		var specs [3]boxSpec
		for k, n := range names {
			mi := info[n]
			if mi == nil {
				continue
			}
			specs[k].gen = true
			if v, ok := declLength(mi.decls, "width", aw); ok {
				specs[k].fixed, specs[k].fixedV = true, v
			} else {
				d := pg.layoutBox(n, mi.decls, mi.text, -1)
				specs[k].maxC = d.rect.W
			}
		}
		ws := distribute(aw, specs)
		xs := [3]float64{ax, ax + (aw-ws[1])/2, ax + aw - ws[2]}
		for k, n := range names {
			if specs[k].gen {
				place(n, Rect{xs[k], y, ws[k], h})
			}
		}
	}
	// Left and right boxes share the area's height.
	for si := 2; si < 4; si++ {
		names := marginSides[si]
		x, w := 0.0, m[3]
		if si == 3 {
			x, w = size[0]-m[1], m[1]
		}
		var specs [3]boxSpec
		for k, n := range names {
			mi := info[n]
			if mi == nil {
				continue
			}
			specs[k].gen = true
			if v, ok := declLength(mi.decls, "height", ah); ok {
				specs[k].fixed, specs[k].fixedV = true, v
			} else {
				d := pg.layoutBox(n, mi.decls, mi.text, w)
				specs[k].maxC = d.rect.H
			}
		}
		hs := distribute(ah, specs)
		ys := [3]float64{ay, ay + (ah-hs[1])/2, ay + ah - hs[2]}
		for k, n := range names {
			if specs[k].gen {
				place(n, Rect{x, ys[k], w, hs[k]})
			}
		}
	}
	// Keep the paint order of the page context.
	order := map[string]int{}
	for i, n := range marginBoxNames {
		order[n] = i
	}
	boxes := pb.MarginBoxes
	for i := 1; i < len(boxes); i++ {
		for j := i; j > 0 && order[boxes[j].Name] < order[boxes[j-1].Name]; j-- {
			boxes[j], boxes[j-1] = boxes[j-1], boxes[j]
		}
	}
}

// placeBox lays a margin box out at its used size and records it on the
// page.
func (pg *paginator) placeBox(pb *PageBox, name string, decls []pageDecl, text string, r Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	d := pg.layoutBox(name, decls, text, r.W)
	mb := MarginBox{Name: name, Rect: r, Content: d.frag}
	if v, ok := lastDecl(decls, "background-color"); ok {
		if c, ok := authorColor(v); ok {
			mb.Background = c
		}
	}
	if v, ok := lastDecl(decls, "background"); ok {
		for _, tok := range splitTokens(v) {
			if c, ok := authorColor(tok); ok && c.A > 0 {
				mb.Background = c
			}
		}
	}
	va := "middle"
	if v, ok := lastDecl(decls, "vertical-align"); ok {
		va = asciiLower(trimSpace(v))
	} else if i := strings.Index(defaultBoxDecls(name), "vertical-align:"); i >= 0 {
		va = strings.TrimSuffix(defaultBoxDecls(name)[i+len("vertical-align:"):], ";")
	}
	off := 0.0
	switch va {
	case "top":
	case "bottom":
		off = r.H - d.rect.H
	default:
		off = (r.H - d.rect.H) / 2
	}
	if d.valid && mb.Content != nil {
		c := new(Fragment)
		*c = *mb.Content
		c.X, c.Y = 0, off
		mb.Content = c
	}
	if d.valid && d.hasT {
		mb.Text = collapseSpace(text)
		// Text bounds as a PDF text extractor reports them: the line's
		// centre sits a little below the middle of its box.
		mb.TextCenter = [2]float64{r.X + d.text.X + d.text.W/2, r.Y + off + d.text.Y + d.text.H/2 + 0.07*pg.fontSizeOf(decls)}
	}
	pb.MarginBoxes = append(pb.MarginBoxes, mb)
}

func (pg *paginator) fontSizeOf(decls []pageDecl) float64 {
	if v, ok := lastDecl(decls, "font-size"); ok {
		if l, ok := ParseLength(v); ok && l.Kind == LengthPx {
			return l.Px
		}
	}
	return pg.p.rootBox.Style.FontSize
}

// mbPage is a small page that measures margin boxes of one style and width:
// only the text changes from one box to the next, so the page is loaded once
// and the text edited, which restyles and relays out just that text.
type mbPage struct {
	doc *onehtml.Document
	p   *Page
	div NodeID
	txt NodeID
}

// measureBox lays one margin box's text out in a page of width w, with the
// box styled by decls (a style attribute), and reports its geometry.
func (pg *paginator) measureBox(decls, text string, w float64) mbDoc {
	// The page depends on the style text and the width, never on the text.
	key := decls + "\x00" + formatPx(w)
	mp := pg.p.paged.mbPages[key]
	if mp != nil && text != "" {
		if mp.setText(text) {
			return mp.measure()
		}
	}
	if mp == nil || text == "" {
		html := "<!doctype html><html style=\"" + escapeAttr(pg.rootInherit()) + "\"><body style=\"margin:0;padding:0\"><div style=\"" + escapeAttr(decls) + "\">" + escapeText(text) + "</div></body></html>"
		doc, err := onehtml.ParseBytes([]byte(html))
		if err != nil {
			return mbDoc{}
		}
		opts := pg.p.opts
		opts.Width, opts.Height, opts.Print = w, 1e5, true
		opts.Resources = nil
		page := NewPage(opts)
		// A measuring page's fragments are copied out, never reclaimed.
		page.fpool.off = true
		if page.LoadDocument(doc) != nil {
			return mbDoc{}
		}
		page.Layout()
		div := mbDiv(page)
		if div == NoNode {
			return mbDoc{}
		}
		mp = &mbPage{doc: doc, p: page, div: div, txt: NoNode}
		if t := page.Tree().FirstChild(div); t != NoNode && page.Tree().Kind(t) == NodeText && page.Tree().NextSibling(t) == NoNode {
			mp.txt = t
		}
		if text != "" && mp.txt != NoNode {
			if pg.p.paged.mbPages == nil {
				pg.p.paged.mbPages = map[string]*mbPage{}
			}
			if len(pg.p.paged.mbPages) < 64 {
				pg.p.paged.mbPages[key] = mp
			}
		}
	}
	return mp.measure()
}

// setText edits the page's text and brings its layout up to date; false
// means the edit could not be made and the caller loads a fresh page.
func (m *mbPage) setText(text string) bool {
	if m.txt == NoNode {
		return false
	}
	n := m.p.DOMNode(m.txt)
	ed := m.doc.Edit()
	if ed.ReplaceText(n, text) != nil {
		return false
	}
	cs := ed.Commit()
	m.doc = cs.New
	if _, err := m.p.Update(m.doc, cs); err != nil {
		return false
	}
	m.p.Layout()
	t := m.p.Tree()
	m.div = mbDiv(m.p)
	m.txt = NoNode
	if m.div != NoNode {
		if c := t.FirstChild(m.div); c != NoNode && t.Kind(c) == NodeText && t.NextSibling(c) == NoNode {
			m.txt = c
		}
	}
	return m.txt != NoNode
}

// measure reads the box's geometry from the page's current layout.
func (m *mbPage) measure() mbDoc {
	var out mbDoc
	mp, div := m.p, m.div
	if div == NoNode {
		return out
	}
	r, ok := mp.BoundingClientRect(div)
	if !ok {
		return out
	}
	out.rect, out.valid = r, true
	for c := mp.Tree().FirstChild(div); c != NoNode; c = mp.Tree().NextSibling(c) {
		for _, tr := range mp.TextRects(c) {
			if tr.W <= 0 {
				continue
			}
			if !out.hasT {
				out.text, out.hasT = tr, true
			} else {
				out.text = unionRect(out.text, tr)
			}
		}
	}
	if out.hasT {
		out.text.X -= r.X
		out.text.Y -= r.Y
	}
	if f := findFragment(mp.Root(), div); f != nil {
		// The page lays out again for the next box, so the caller keeps a copy.
		out.frag = copyFragment(f)
	}
	return out
}
