package onerender

import (
	"net/url"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
)

// A use element that points into another file (SVG 2 section 5.5.1): the
// file is read through the host's resolver and its content is written into the
// drawing under definitions, so that the drawing the backend gets refers only
// to itself. Browsers read such a file from the document's own origin only.

const (
	// maxExternalSVGs bounds the files one drawing refers to.
	maxExternalSVGs = 16
	// idMark stands for the prefix of a file's ids until the file has its
	// place in a drawing. XML text cannot hold the character.
	idMark = "\x01"
)

// sameOriginRef reports whether a reference stays on the origin of the
// document's base address.
func sameOriginRef(base, ref string) bool {
	r, err := url.Parse(ref)
	if err != nil {
		return false
	}
	if r.Scheme == "" && r.Host == "" {
		return true
	}
	b, err := url.Parse(base)
	if err != nil || base == "" {
		return false
	}
	r = b.ResolveReference(r)
	return r.Opaque == "" && asciiLower(r.Scheme) == asciiLower(b.Scheme) && asciiLower(r.Host) == asciiLower(b.Host)
}

// withExternalUses writes the files that use elements of the drawing at root
// refer to into its markup.
func (q *painter) withExternalUses(root NodeID, markup string) string {
	t := q.p.tree
	var defs strings.Builder
	files := map[string]string{} // address to id prefix, "" when unreadable
	stack := []NodeID{root}
	for seen := 0; len(stack) > 0 && seen < 1<<16; seen++ {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.nodes[id].first; c != NoNode && len(stack) < 1<<16; c = t.nodes[c].next {
			stack = append(stack, c)
		}
		if t.nodes[id].kind != NodeElement || t.nodes[id].tag != "use" {
			continue
		}
		for _, a := range t.nodes[id].attrs {
			if a.Name != "href" && a.Name != "xlink:href" {
				continue
			}
			file, frag, ok := strings.Cut(trimSpace(a.Value), "#")
			if !ok || file == "" || frag == "" || hasPrefixFold(file, "data:") || !sameOriginRef(q.p.documentBase(), file) {
				continue
			}
			addr := q.p.resolveURL(file)
			prefix, known := files[addr]
			if !known && len(files) < maxExternalSVGs {
				if body, ok := q.p.externalSVG(addr); ok && defs.Len()+len(body) < maxSVGMarkup {
					prefix = "external" + strconv.Itoa(len(files)) + "-"
					defs.WriteString(strings.ReplaceAll(body, idMark, prefix))
				}
				files[addr] = prefix
			}
			if prefix == "" {
				continue
			}
			var from, to strings.Builder
			from.WriteString(a.Name + `="`)
			svgEscape(&from, a.Value, true)
			from.WriteByte('"')
			to.WriteString(a.Name + `="#` + prefix)
			svgEscape(&to, frag, true)
			to.WriteByte('"')
			markup = strings.ReplaceAll(markup, from.String(), to.String())
		}
	}
	if defs.Len() == 0 {
		return markup
	}
	if i := strings.IndexByte(markup, '>'); i >= 0 {
		return markup[:i+1] + "<defs>" + defs.String() + "</defs>" + markup[i+1:]
	}
	return markup
}

// svgFileRoot returns the svg element of a file read by the HTML parser, which
// puts it in a body as foreign content.
func svgFileRoot(doc *onehtml.Document) onehtml.Node {
	var n onehtml.Node
	if html := doc.DocumentElement(); html.Valid() {
		for c := html.FirstChild(); c.Valid(); c = c.NextSibling() {
			if c.Kind() == onehtml.ElementNode && c.Name() == "body" {
				for n = c.FirstChild(); n.Valid(); n = n.NextSibling() {
					if n.Kind() == onehtml.ElementNode && n.Name() == "svg" {
						return n
					}
				}
			}
		}
	}
	return n
}

// externalSVG returns the content of an SVG file's root element with idMark
// before every id and reference to one. Scripts and style sheets are left out:
// a style sheet would apply to the drawing that refers to the file.
func (p *Page) externalSVG(addr string) (string, bool) {
	if body, ok := p.extSVG[addr]; ok {
		return body, true
	}
	data, _, ok := p.resource(addr)
	if !ok || len(data) > maxSVGMarkup {
		return "", false
	}
	doc, err := onehtml.ParseBytes(data, onehtml.WithXML(true))
	if err != nil {
		return "", false
	}
	root := svgFileRoot(doc)
	if !root.Valid() {
		return "", false
	}
	var b strings.Builder
	type frame struct {
		n     onehtml.Node
		close bool
	}
	var stack, kids []frame
	push := func(n onehtml.Node) {
		kids = kids[:0]
		for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
			kids = append(kids, frame{n: c})
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	push(root)
	for count := 0; len(stack) > 0; {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fr.close {
			b.WriteString("</" + fr.n.Name() + ">")
			continue
		}
		if count++; count > 1<<16 || b.Len() > maxSVGMarkup {
			return "", false
		}
		switch fr.n.Kind() {
		case onehtml.TextNode:
			svgEscape(&b, fr.n.Data(), false)
			continue
		case onehtml.ElementNode:
		default:
			continue
		}
		switch fr.n.Name() {
		case "script", "style", "foreignObject":
			continue
		}
		b.WriteString("<" + fr.n.Name())
		for a := range fr.n.Attrs() {
			name, v := a.QualifiedName(), a.Value()
			if name == "xmlns" || strings.HasPrefix(name, "xmlns:") {
				continue
			}
			if name == "xlink:href" {
				name = "href"
			}
			v = strings.ReplaceAll(v, idMark, "")
			switch {
			case name == "id":
				v = idMark + v
			case name == "href" && strings.HasPrefix(v, "#"):
				v = "#" + idMark + v[1:]
			default:
				v = strings.ReplaceAll(v, "url(#", "url(#"+idMark)
			}
			b.WriteString(" " + name + `="`)
			svgEscape(&b, v, true)
			b.WriteByte('"')
		}
		b.WriteByte('>')
		stack = append(stack, frame{fr.n, true})
		push(fr.n)
	}
	if p.extSVG == nil {
		p.extSVG = map[string]string{}
	}
	if len(p.extSVG) < maxExternalSVGs {
		p.extSVG[addr] = b.String()
	}
	return b.String(), true
}
