package pdf

import (
	"encoding/binary"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/onepdf"
)

// iccProfile returns a small sRGB display profile (ICC v2, matrix and curve
// model) for the PDF/A output intent.
func iccProfile() []byte {
	fix := func(v float64) uint32 { return uint32(int32(math.Round(v * 65536))) }
	type tag struct {
		sig  string
		data []byte
	}
	xyz := func(x, y, z float64) []byte {
		b := make([]byte, 20)
		copy(b, "XYZ ")
		binary.BigEndian.PutUint32(b[8:], fix(x))
		binary.BigEndian.PutUint32(b[12:], fix(y))
		binary.BigEndian.PutUint32(b[16:], fix(z))
		return b
	}
	text := func(s string) []byte {
		b := make([]byte, 8, 8+len(s)+1)
		copy(b, "text")
		return append(append(b, s...), 0)
	}
	desc := func(s string) []byte {
		b := make([]byte, 12)
		copy(b, "desc")
		binary.BigEndian.PutUint32(b[8:], uint32(len(s)+1))
		b = append(b, s...)
		b = append(b, 0)
		b = append(b, make([]byte, 4+4+2+1+67)...)
		return b
	}
	curve := make([]byte, 12+2*len(srgbCurve))
	copy(curve, "curv")
	binary.BigEndian.PutUint32(curve[8:], uint32(len(srgbCurve)))
	for i, v := range srgbCurve {
		binary.BigEndian.PutUint16(curve[12+2*i:], v)
	}
	tags := []tag{
		{"cprt", text("No copyright, use freely")},
		{"desc", desc("sRGB IEC61966-2.1")},
		{"wtpt", xyz(0.9642, 1, 0.8249)},
		{"rXYZ", xyz(0.43607, 0.22249, 0.01392)},
		{"gXYZ", xyz(0.38515, 0.71687, 0.09708)},
		{"bXYZ", xyz(0.14307, 0.06061, 0.71410)},
		{"rTRC", curve}, {"gTRC", nil}, {"bTRC", nil},
	}
	n := len(tags)
	off := 128 + 4 + 12*n
	table := make([]byte, 4+12*n)
	binary.BigEndian.PutUint32(table, uint32(n))
	var body []byte
	var curveOff, curveLen int
	for i, t := range tags {
		data := t.data
		o := off + len(body)
		if t.sig == "rTRC" {
			curveOff, curveLen = o, len(data)
		}
		if data == nil {
			o, data = curveOff, make([]byte, 0)
			binary.BigEndian.PutUint32(table[4+12*i+8:], uint32(curveLen))
		} else {
			binary.BigEndian.PutUint32(table[4+12*i+8:], uint32(len(data)))
		}
		copy(table[4+12*i:], t.sig)
		binary.BigEndian.PutUint32(table[4+12*i+4:], uint32(o))
		body = append(body, data...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	h := make([]byte, 128)
	binary.BigEndian.PutUint32(h, uint32(128+len(table)+len(body)))
	binary.BigEndian.PutUint32(h[8:], 0x02200000)
	copy(h[12:], "mntr")
	copy(h[16:], "RGB ")
	copy(h[20:], "XYZ ")
	binary.BigEndian.PutUint16(h[24:], 2000)
	binary.BigEndian.PutUint16(h[26:], 1)
	binary.BigEndian.PutUint16(h[28:], 1)
	copy(h[36:], "acsp")
	binary.BigEndian.PutUint32(h[68:], fix(0.9642))
	binary.BigEndian.PutUint32(h[72:], fix(1))
	binary.BigEndian.PutUint32(h[76:], fix(0.8249))
	return append(append(h, table...), body...)
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r < 0x20 && r != '\t' && r != '\n' && r != '\r', r == utf8.RuneError, r == 0xFFFE, r == 0xFFFF:
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// pdfDate formats a time as a PDF date string (ISO 32000-1 7.9.4).
func pdfDate(t time.Time) string {
	return "D:" + t.UTC().Format("20060102150405") + "Z"
}

func xmpDate(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// xmpPacket builds the XMP metadata (ISO 32000-1 14.3.2) with the profile
// identification (ISO 14289-1 section 5, ISO 19005-2 section 6.6.2).
func (w *Writer) xmpPacket() []byte {
	m := w.opt.Metadata
	var b strings.Builder
	b.WriteString("<?xpacket begin=\"\xef\xbb\xbf\" id=\"W5M0MpCehiHzreSzNTczkc9d\"?>\n<x:xmpmeta xmlns:x=\"adobe:ns:meta/\">\n<rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\">\n")
	b.WriteString("<rdf:Description rdf:about=\"\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\" xmlns:pdf=\"http://ns.adobe.com/pdf/1.3/\" xmlns:xmp=\"http://ns.adobe.com/xap/1.0/\">\n")
	b.WriteString("<dc:format>application/pdf</dc:format>\n")
	if m.Title != "" {
		b.WriteString("<dc:title><rdf:Alt><rdf:li xml:lang=\"x-default\">" + xmlEscape(m.Title) + "</rdf:li></rdf:Alt></dc:title>\n")
	}
	if m.Author != "" {
		b.WriteString("<dc:creator><rdf:Seq><rdf:li>" + xmlEscape(m.Author) + "</rdf:li></rdf:Seq></dc:creator>\n")
	}
	if m.Subject != "" {
		b.WriteString("<dc:description><rdf:Alt><rdf:li xml:lang=\"x-default\">" + xmlEscape(m.Subject) + "</rdf:li></rdf:Alt></dc:description>\n")
	}
	b.WriteString("<pdf:Producer>onerender</pdf:Producer>\n")
	if m.Keywords != "" {
		b.WriteString("<pdf:Keywords>" + xmlEscape(m.Keywords) + "</pdf:Keywords>\n")
	}
	if m.Creator != "" {
		b.WriteString("<xmp:CreatorTool>" + xmlEscape(m.Creator) + "</xmp:CreatorTool>\n")
	}
	if !m.Created.IsZero() {
		d := xmpDate(m.Created)
		b.WriteString("<xmp:CreateDate>" + d + "</xmp:CreateDate>\n<xmp:ModifyDate>" + d + "</xmp:ModifyDate>\n")
	}
	b.WriteString("</rdf:Description>\n")
	if w.opt.Profile&PDFA2a != 0 {
		b.WriteString("<rdf:Description rdf:about=\"\" xmlns:pdfaid=\"http://www.aiim.org/pdfa/ns/id/\">\n<pdfaid:part>2</pdfaid:part>\n<pdfaid:conformance>A</pdfaid:conformance>\n</rdf:Description>\n")
	}
	if w.opt.Profile&PDFUA1 != 0 {
		b.WriteString("<rdf:Description rdf:about=\"\" xmlns:pdfuaid=\"http://www.aiim.org/pdfua/ns/id/\">\n<pdfuaid:part>1</pdfuaid:part>\n</rdf:Description>\n")
		if w.opt.Profile&PDFA2a != 0 {
			// PDF/A requires every non-predefined schema to be described.
			b.WriteString(`<rdf:Description rdf:about="" xmlns:pdfaExtension="http://www.aiim.org/pdfa/ns/extension/" xmlns:pdfaSchema="http://www.aiim.org/pdfa/ns/schema#" xmlns:pdfaProperty="http://www.aiim.org/pdfa/ns/property#">
<pdfaExtension:schemas><rdf:Bag><rdf:li rdf:parseType="Resource">
<pdfaSchema:schema>PDF/UA identification schema</pdfaSchema:schema>
<pdfaSchema:namespaceURI>http://www.aiim.org/pdfua/ns/id/</pdfaSchema:namespaceURI>
<pdfaSchema:prefix>pdfuaid</pdfaSchema:prefix>
<pdfaSchema:property><rdf:Seq><rdf:li rdf:parseType="Resource">
<pdfaProperty:name>part</pdfaProperty:name>
<pdfaProperty:valueType>Integer</pdfaProperty:valueType>
<pdfaProperty:category>internal</pdfaProperty:category>
<pdfaProperty:description>Indicates, which part of ISO 14289 standard is followed</pdfaProperty:description>
</rdf:li></rdf:Seq></pdfaSchema:property>
</rdf:li></rdf:Bag></pdfaExtension:schemas>
</rdf:Description>
`)
		}
	}
	b.WriteString("</rdf:RDF>\n</x:xmpmeta>\n<?xpacket end=\"w\"?>")
	return []byte(b.String())
}

// ---- named destinations and outline ------------------------------------

// anchorName returns the destination name of an in-document link target.
func anchorName(href string) (string, bool) {
	if !strings.HasPrefix(href, "#") || len(href) < 2 {
		return "", false
	}
	s := href[1:]
	if u, ok := percentDecode(s); ok {
		return u, true
	}
	return s, true
}

func percentDecode(s string) (string, bool) {
	if !strings.Contains(s, "%") {
		return s, true
	}
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			h, l := unhex(s[i+1]), unhex(s[i+2])
			if h >= 0 && l >= 0 {
				b = append(b, byte(h<<4|l))
				i += 2
				continue
			}
		}
		b = append(b, s[i])
	}
	if !utf8.Valid(b) {
		return s, false
	}
	return string(b), true
}

func unhex(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

const namesPerNode = 64

// buildDests writes the /Dests name tree and returns the /Names dictionary
// entry, or nil when there are no destinations.
func (w *Writer) buildDests() (*onepdf.Dict, error) {
	if len(w.dests) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(w.dests))
	for n := range w.dests {
		names = append(names, n)
	}
	sort.Strings(names)
	leaf := func(ns []string) (*onepdf.Dict, error) {
		arr := onepdf.NewArray()
		for _, n := range ns {
			d := w.dests[n]
			arr.Append(onepdf.TextString(n))
			arr.Append(onepdf.NewArray(w.pages[d.page].ref, onepdf.Name("XYZ"), onepdf.Int(0), onepdf.Real(d.y), onepdf.Int(0)))
		}
		d := onepdf.NewDict()
		d.Set("Names", arr)
		return d, nil
	}
	var root *onepdf.Dict
	if len(names) <= namesPerNode {
		var err error
		root, err = leaf(names)
		if err != nil {
			return nil, err
		}
	} else {
		kids := onepdf.NewArray()
		for k := 0; k < len(names); k += namesPerNode {
			part := names[k:min(k+namesPerNode, len(names))]
			l, err := leaf(part)
			if err != nil {
				return nil, err
			}
			l.Set("Limits", onepdf.NewArray(onepdf.TextString(part[0]), onepdf.TextString(part[len(part)-1])))
			ref, err := w.doc.AddObject(l)
			if err != nil {
				return nil, err
			}
			kids.Append(ref)
		}
		root = onepdf.NewDict()
		root.Set("Kids", kids)
	}
	ref, err := w.doc.AddObject(root)
	if err != nil {
		return nil, err
	}
	out := onepdf.NewDict()
	out.Set("Dests", ref)
	return out, nil
}

// buildOutline writes the bookmarks as an outline and returns its root.
func (w *Writer) buildOutline() (onepdf.Ref, bool, error) {
	if len(w.marks) == 0 {
		return onepdf.Ref{}, false, nil
	}
	doc := w.doc
	rootRef, err := doc.AddObject(onepdf.NewDict())
	if err != nil {
		return onepdf.Ref{}, false, err
	}
	n := len(w.marks)
	refs := make([]onepdf.Ref, n)
	for i := range refs {
		if refs[i], err = doc.AddObject(onepdf.NewDict()); err != nil {
			return onepdf.Ref{}, false, err
		}
	}
	// A level that skips nests one step below the entry before it.
	parent := make([]int, n)
	levels := make([]int, n)
	var stack []int // indexes of open ancestors
	for i, m := range w.marks {
		lv := m.level
		if i == 0 {
			lv = 1
		} else if lv > levels[i-1]+1 {
			lv = levels[i-1] + 1
		}
		levels[i] = lv
		for len(stack) > 0 && levels[stack[len(stack)-1]] >= lv {
			stack = stack[:len(stack)-1]
		}
		parent[i] = -1
		if len(stack) > 0 {
			parent[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	first := make([]int, n+1)
	last := make([]int, n+1)
	count := make([]int, n+1) // index n is the root
	for i := range first {
		first[i], last[i] = -1, -1
	}
	prev := make([]int, n)
	next := make([]int, n)
	for i := range prev {
		prev[i], next[i] = -1, -1
	}
	slot := func(p int) int {
		if p < 0 {
			return n
		}
		return p
	}
	for i := 0; i < n; i++ {
		s := slot(parent[i])
		if first[s] < 0 {
			first[s] = i
		} else {
			prev[i] = last[s]
			next[last[s]] = i
		}
		last[s] = i
		count[s]++
	}
	// Totals count every descendant, from the leaves up.
	total := make([]int, n+1)
	for i := n - 1; i >= 0; i-- {
		total[i] += count[i]
		total[slot(parent[i])] += total[i]
	}
	for i, m := range w.marks {
		d := onepdf.NewDict()
		d.Set("Title", onepdf.TextString(m.title))
		if parent[i] < 0 {
			d.Set("Parent", rootRef)
		} else {
			d.Set("Parent", refs[parent[i]])
		}
		if prev[i] >= 0 {
			d.Set("Prev", refs[prev[i]])
		}
		if next[i] >= 0 {
			d.Set("Next", refs[next[i]])
		}
		if first[i] >= 0 {
			d.Set("First", refs[first[i]])
			d.Set("Last", refs[last[i]])
			d.Set("Count", onepdf.Int(total[i]))
		}
		d.Set("Dest", onepdf.NewArray(w.pages[m.page].ref, onepdf.Name("XYZ"), onepdf.Int(0), onepdf.Real(m.y), onepdf.Int(0)))
		if err := doc.SetObject(refs[i].Number, d); err != nil {
			return onepdf.Ref{}, false, err
		}
	}
	r := onepdf.NewDict()
	r.Set("Type", onepdf.Name("Outlines"))
	r.Set("First", refs[first[n]])
	r.Set("Last", refs[last[n]])
	r.Set("Count", onepdf.Int(total[n]))
	if err := doc.SetObject(rootRef.Number, r); err != nil {
		return onepdf.Ref{}, false, err
	}
	return rootRef, true, nil
}
