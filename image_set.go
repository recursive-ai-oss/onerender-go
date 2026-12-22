package onerender

import (
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml/css"
)

// parseImageSetOption reads one option of an image-set(): an image, then an
// optional resolution and an optional type() in either order (CSS Images 4
// section 2.4). ok is false when the option is invalid, which makes the whole
// image-set invalid (a resolution must be positive). An option whose type is
// not one the library decodes yields no image.
func parseImageSetOption(alt string, cur Color) (BgImage, bool) {
	f := fieldsTop(alt)
	if len(f) == 0 {
		return BgImage{}, true
	}
	var im BgImage
	if len(f[0]) >= 2 && (f[0][0] == '"' || f[0][0] == '\'') {
		if u, _, good := readCSSString(f[0]); good {
			im = BgImage{URL: u}
		}
	} else {
		im = parseImageValue(f[0], cur)
	}
	density := 1.0
	for _, w := range f[1:] {
		lw := asciiLower(w)
		switch {
		case strings.HasPrefix(lw, "type(") && strings.HasSuffix(lw, ")"):
			t := trimSpace(w[5 : len(w)-1])
			if len(t) >= 2 && (t[0] == '"' || t[0] == '\'') {
				if u, _, good := readCSSString(t); good {
					t = u
				}
			}
			if !decodableImageType(asciiLower(trimSpace(t))) {
				return BgImage{}, true
			}
		default:
			v, good := parseResolution(lw)
			if !good {
				return BgImage{}, false
			}
			density = v
		}
	}
	if im.URL != "" && density != 1 {
		im.Density = density
	}
	return im, true
}

// parseResolution reads a positive <resolution> as dppx.
func parseResolution(s string) (float64, bool) {
	var unit float64
	switch {
	case strings.HasSuffix(s, "dppx"):
		s, unit = s[:len(s)-4], 1
	case strings.HasSuffix(s, "dpcm"):
		s, unit = s[:len(s)-4], 2.54/96
	case strings.HasSuffix(s, "dpi"):
		s, unit = s[:len(s)-3], 1.0/96
	case strings.HasSuffix(s, "x"):
		s, unit = s[:len(s)-1], 1
	default:
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || !(v > 0) || v > 1e9 {
		return 0, false
	}
	return v * unit, true
}

// decodableImageType reports whether a lower-case MIME type names an image
// format the library can draw.
func decodableImageType(t string) bool {
	switch t {
	case "image/png", "image/x-png", "image/apng", "image/jpeg", "image/jpg", "image/pjpeg", "image/gif", "image/webp", "image/svg+xml", "image/bmp", "image/x-icon", "image/vnd.microsoft.icon":
		return true
	}
	return false
}

// sourceTypeSkipped reports whether the type attribute of a source element
// rules it out: it names something that is not an image format the library
// draws. Parameters do not count, and a blank attribute rules nothing out
// (HTML Standard section 4.8.3; observed in browsers).
func sourceTypeSkipped(ty string) bool {
	if trimSpace(ty) == "" {
		return false
	}
	ty, _, _ = strings.Cut(ty, ";")
	return !decodableImageType(asciiLower(strings.Trim(ty, " \t\n\f\r")))
}

// pickImageSet chooses the option for a display of dpr device pixels per CSS
// px: the lowest density that is at least dpr, else the highest one (CSS
// Images 4 section 2.4; observed in browsers). Ties keep the first.
func pickImageSet(c []BgImage, dpr float64) BgImage {
	if len(c) == 0 {
		return BgImage{}
	}
	if !(dpr > 0) {
		dpr = 1
	}
	dens := func(b BgImage) float64 {
		if b.Density > 0 {
			return b.Density
		}
		return 1
	}
	best := -1
	for i, b := range c {
		d := dens(b)
		if best < 0 {
			best = i
			continue
		}
		bd := dens(c[best])
		switch {
		case bd >= dpr && d >= dpr:
			if d < bd {
				best = i
			}
		case bd < dpr && d >= dpr:
			best = i
		case bd < dpr && d < dpr:
			if d > bd {
				best = i
			}
		}
	}
	return c[best]
}

// imgSource returns the image an img element draws and its density: the best
// candidate of srcset for the display, else src at 1x (HTML Standard section
// 4.8.4.3). wait is true when the choice needs a layout first.
func (p *Page) imgSource(id NodeID) (src string, density float64, wait bool) {
	// An element whose content is an image draws that image, an img
	// included: the content value replaces what src names (CSS Generated
	// Content 3 section 2).
	if u, d, ok := p.elementContentImage(id); ok {
		return u, d, false
	}
	return p.imgAttrSource(id)
}

// imgAttrSource is the source the element's own attributes name, whatever its
// content property draws.
func (p *Page) imgAttrSource(id NodeID) (string, float64, bool) {
	t := p.tree
	srcAttr := "src"
	if t.nodes[id].tag != "img" {
		// Embedded content that is an image resource shows the image: an
		// object names it in data, a video that has no frames yet shows its
		// poster (HTML Standard sections 4.8.7, 4.8.8 and 4.8.9).
		switch t.nodes[id].tag {
		case "object":
			srcAttr = "data"
		case "video":
			srcAttr = "poster"
		}
	}
	src, _ := t.Attr(id, srcAttr)
	ss, ok := t.Attr(id, "srcset")
	// The sizes attribute that applies is the one beside the srcset used.
	from := id
	if t.nodes[id].tag == "img" {
		if s := p.pictureSource(id); s != NoNode {
			from = s
			ss, ok = t.Attr(s, "srcset")
		}
	}
	if !ok || trimSpace(ss) == "" {
		return src, 1, false
	}
	parsed := parseSrcset(ss)
	widths := false
	for _, c := range parsed {
		widths = widths || c.width > 0
	}
	var slot float32
	if widths {
		sizes, _ := t.Attr(from, "sizes")
		w, wait := p.imgSlot(id, sizes)
		if wait {
			return "", 1, true
		}
		// An empty slot still leaves a finite density.
		slot = float32(max(w, 1e-6))
	}
	var cands []BgImage
	for _, c := range parsed {
		d := c.density
		if c.width > 0 {
			d = float64(float32(c.width) / slot)
		}
		cands = append(cands, BgImage{URL: c.url, Density: d})
	}
	// src is a 1x candidate of the img's own list only, and not beside width
	// descriptors: the list of a source element holds its srcset alone (HTML
	// Standard section 4.8.4.3, "update the source set").
	if src != "" && !widths && from == id {
		cands = append(cands, BgImage{URL: src, Density: 1})
	}
	if len(cands) == 0 {
		return src, 1, false
	}
	b := pickImageSet(cands, p.opts.DevicePixelRatio)
	d := b.Density
	if !(d > 0) {
		d = 1
	}
	return b.URL, d, false
}

// pictureSrcset returns the srcset of the source element that applies to an img,
// or nothing.
func (p *Page) pictureSrcset(id NodeID) string {
	if s := p.pictureSource(id); s != NoNode {
		ss, _ := p.tree.Attr(s, "srcset")
		return ss
	}
	return ""
}

// pictureSource returns the first source sibling before an img inside a picture
// that applies (HTML Standard section 4.8.3, "update the source set"), or
// NoNode: it must name at least one candidate, its media condition, if it has one,
// must match the environment, and it must have no type or a type of an image
// format the library draws.
func (p *Page) pictureSource(id NodeID) NodeID {
	t := p.tree
	par := t.Parent(id)
	if par == NoNode || t.nodes[par].tag != "picture" {
		return NoNode
	}
	for c := t.FirstChild(par); c != NoNode && c != id; c = t.NextSibling(c) {
		if t.nodes[c].tag != "source" {
			continue
		}
		// A source whose srcset names no candidate is passed over.
		ss, _ := t.Attr(c, "srcset")
		if len(parseSrcset(ss)) == 0 {
			continue
		}
		if m, ok := t.Attr(c, "media"); ok && !p.sourceMediaMatches(m) {
			continue
		}
		if ty, ok := t.Attr(c, "type"); ok && sourceTypeSkipped(ty) {
			continue
		}
		return c
	}
	return NoNode
}

// sourceMediaCache remembers what the media attributes of source elements
// answered, so that painting a picture does not parse and match them again.
type sourceMediaCache struct {
	env     css.Environment // what the answers are for
	lists   map[string]css.MediaQueryList
	answers map[string]bool
}

// maxSourceMedia bounds the distinct media attributes a page remembers.
const maxSourceMedia = 256

// sourceEnv is the environment a source element's media attribute is matched
// in, the one the media rules of the style sheets see.
func (p *Page) sourceEnv() css.Environment {
	env := p.cssEnv()
	if p.unitVP != nil {
		env.Width, env.Height = p.unitVP[0], p.unitVP[1]
	}
	if p.mediaVP != nil {
		env.Width, env.Height = p.mediaVP[0], p.mediaVP[1]
	}
	if env.Print && env.DevicePixelRatio < printResolution {
		env.DevicePixelRatio = printResolution
	}
	return env
}

// sourceMediaMatches reports whether a media attribute matches now. An empty
// one matches; one that does not parse does not.
func (p *Page) sourceMediaMatches(media string) bool {
	if trimSpace(media) == "" {
		return true
	}
	c := &p.sourceMedia
	if env := p.sourceEnv(); env != c.env {
		c.env = env
		clear(c.answers)
	}
	if m, ok := c.answers[media]; ok {
		return m
	}
	list, ok := c.lists[media]
	if !ok {
		var err error
		if list, err = css.ParseMediaQueries(media); err != nil {
			return false
		}
		if c.lists == nil || len(c.lists) >= maxSourceMedia {
			c.lists, c.answers = map[string]css.MediaQueryList{}, map[string]bool{}
		}
		c.lists[media] = list
	}
	m := list.Matches(c.env)
	c.answers[media] = m
	return m
}

// reselectPictures is called when what media queries read has changed: an img
// whose picture or srcset now names another candidate takes the path of a
// changed src (HTML Standard section 4.8.4.3, "reacting to environment
// changes").
func (p *Page) reselectPictures() {
	t := p.tree
	if t == nil {
		return
	}
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.kind != NodeElement || n.tag != "img" || n.parent == NoNode {
			continue
		}
		id := NodeID(i)
		if t.nodes[n.parent].tag != "picture" {
			if _, ok := t.Attr(id, "srcset"); !ok {
				continue
			}
		}
		if n.style != nil {
			p.syncPictureSize(id)
		}
		if n.cd().img == nil {
			t.touchImage(id)
		} else if _, _, _, _, key := p.imageKey(id); key != n.cd().imgSrc {
			t.mark(id, dirtyAttrs)
		}
	}
}
