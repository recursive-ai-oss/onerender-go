package onerender

import (
	"maps"
	"slices"
	"strings"
)

// Fonts returns the fonts the page shows text in: a new set holding those of
// [Options.Fonts] and the @font-face faces of the document that are loaded, for
// text a host lays out outside the document, such as the text of a canvas
// drawn on a page of its own. Give it to another page as its Options.Fonts.
//
// The document's faces answer to their family names with the descriptors of
// their rules (weight, style, stretch, unicode-range and the metric overrides),
// and come before a font of the set with the same family name. A face that is
// not loaded yet is left out; [Page.LoadDocumentFonts] loads one that nothing
// on the page has used. Faces declared inside shadow trees are left out too.
//
// The set is a snapshot: a face loaded later is in the next call's set, and
// adding to the returned set changes neither the page nor [Options.Fonts].
func (p *Page) Fonts() *Fonts {
	p.Layout()
	var host *Fonts
	if p.fonts != nil {
		host = p.fonts.host
	}
	if host == nil {
		host = &Fonts{}
	}
	f := &Fonts{
		faces: slices.Clone(host.faces), fallback: slices.Clone(host.fallback),
		generic: maps.Clone(host.generic), files: maps.Clone(host.files),
		roundUp: host.roundUp, gen: host.gen, sys: host.sys, sysCache: host.sysCache,
	}
	if host.byName != nil {
		f.byName = make(map[string][]*FontFace, len(host.byName))
		for k, v := range host.byName {
			f.byName[k] = slices.Clone(v)
		}
	}
	// A set taken from a page that was itself given one keeps what it was given.
	if p.fonts == nil {
		return f
	}
	for family, ds := range p.fonts.docBy {
		if strings.HasPrefix(family, scopedFamilyPrefix) {
			continue
		}
		for _, d := range ds {
			if d.state != 1 {
				continue
			}
			if f.web == nil {
				f.web = map[string][]*docFace{}
			}
			f.web[family] = append(f.web[family], d.snapshot())
		}
	}
	return f
}

// snapshot copies a loaded face record and the faces made from it, so that the
// copy shares nothing a page writes to.
func (d *docFace) snapshot() *docFace {
	c := *d
	c.used, c.forced = false, false
	own := func(ff *FontFace) *FontFace {
		if ff == nil {
			return nil
		}
		n := ff.clone()
		n.doc = &c
		return n
	}
	c.face = own(d.face)
	c.more = nil
	for _, ff := range d.more {
		c.more = append(c.more, own(ff))
	}
	return &c
}
