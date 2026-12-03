package onerender

import (
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
)

// Style classes. Reading a typed Style from the cascade costs a few hundred
// property lookups, and a document of thousands of rows has a handful of
// distinct looks. The computed value of every property follows from the
// parent's computed style and the declarations that won for the element
// (CSS Cascade 5 section 4.4 onwards), so two elements with the same parent
// class, the same tag and language, and the same winning declarations have the
// same typed style. The first such element is parsed; the others copy it.
//
// A class id names a computed style, never an element: ids only grow, so one
// that outlives the element it came from still names the same style.

const (
	styleClassNone   uint32 = 0 // the parent's class is not known: parse in full
	styleClassNoElem uint32 = 1 // the parent is not an element (the root)
	styleClassMax           = 8192
)

type styleClass struct {
	id uint32
	st *Style // the typed style before the per-element adjustments; never handed out
}

// styleClassVerify makes every copy be compared with a full parse; tests set it.
var styleClassVerify bool

// styleClassSame, set by tests, compares two styles deeply (NaN equals NaN).
var styleClassSame func(a, b *Style) bool

// computedShared returns the typed style of element n as ComputedFrom would,
// reusing the style of an earlier element of the same class.
func (p *Page) computedShared(n onehtml.Node, cs *onehtml.ComputedStyle) *Style {
	idx := n.Index()
	p.growDOM(idx)
	for len(p.clsOf) <= idx {
		p.clsOf = append(p.clsOf, 0)
	}
	parent := styleClassNoElem
	if pn := n.Parent(); pn.Valid() && pn.Kind() == onehtml.ElementNode {
		if pi := pn.Index(); pi < len(p.clsOf) {
			parent = p.clsOf[pi]
		} else {
			parent = styleClassNone
		}
	}
	if parent == styleClassNone {
		p.clsOf[idx] = styleClassNone
		return ComputedFrom(cs, p.opts.DevicePixelRatio)
	}
	var kb strings.Builder
	kb.WriteString(strconv.FormatUint(uint64(parent), 10))
	kb.WriteByte(0)
	kb.WriteString(n.Name())
	kb.WriteByte(0)
	if a, ok := n.Attribute("lang"); ok {
		kb.WriteString(a.Value())
	}
	sheetRel := false
	for _, name := range cs.DeclaredProperties() {
		v := cs.Get(name)
		if strings.Contains(v, "url(") {
			sheetRel = true // a sheet-relative address: the class cannot say which sheet
			break
		}
		kb.WriteByte(0)
		kb.WriteString(name)
		kb.WriteByte(1)
		kb.WriteString(v)
	}
	if !sheetRel {
		// Custom properties are read for the host scope; the rest do not reach
		// the typed style.
		kb.WriteByte(2)
		kb.WriteString(cs.Get("--host-scope"))
	}
	if sheetRel {
		p.clsOf[idx] = p.nextClass()
		return ComputedFrom(cs, p.opts.DevicePixelRatio)
	}
	key := kb.String()
	if c, ok := p.classes[key]; ok {
		p.clsOf[idx] = c.id
		st := new(Style)
		*st = *c.st
		if styleClassVerify {
			if full := ComputedFrom(cs, p.opts.DevicePixelRatio); styleClassSame != nil && !styleClassSame(full, st) {
				panic("style class copy differs from a full parse: " + strings.ReplaceAll(key, "\x00", "|"))
			}
		}
		return st
	}
	st := ComputedFrom(cs, p.opts.DevicePixelRatio)
	id := p.nextClass()
	p.clsOf[idx] = id
	if len(p.classes) < styleClassMax {
		if p.classes == nil {
			p.classes = map[string]styleClass{}
		}
		tmpl := new(Style)
		*tmpl = *st
		p.classes[key] = styleClass{id: id, st: tmpl}
	}
	return st
}

func (p *Page) nextClass() uint32 {
	if p.classSeq < 2 {
		p.classSeq = 2
	}
	p.classSeq++
	return p.classSeq
}
