package onerender

import (
	"encoding/base64"
	"net/url"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneimage"
)

// svgMaskProps are the longhands of mask-image (CSS Masking 1 section 7) the
// SVG renderer reads from an element's style.
var svgMaskProps = [...]string{"mask-image", "mask-mode", "mask-composite", "mask-size", "mask-position", "mask-repeat", "mask-origin", "mask-clip"}

// maxSVGMaskPicture bounds a picture a mask layer carries into the markup.
const maxSVGMaskPicture = 1 << 20

// svgMaskDecls writes the mask-image longhands a rule gave an element of an
// inline svg through add. The SVG renderer takes pictures only as data: URLs,
// so a url() the host supplies (a file) is fetched here and handed on as one;
// a url() that names a mask element, and gradients, stay as they are.
func (p *Page) svgMaskDecls(cs *onehtml.ComputedStyle, add func(name, v string)) {
	src, ok := cs.Source("mask-image")
	if !ok || src.Initial || src.Inherited {
		return
	}
	img := trimSpace(cs.Get("mask-image"))
	if img == "" || img == "none" {
		return
	}
	imgs, ok := p.svgMaskImages(img)
	if !ok {
		return
	}
	add("mask-image", imgs)
	for _, name := range svgMaskProps[1:] {
		if s, ok := cs.Source(name); ok && !s.Initial && !s.Inherited {
			if v := trimSpace(cs.Get(name)); v != "" {
				add(name, v)
			}
		}
	}
}

// svgMaskImages replaces each url() of a mask-image list that names a file
// with a data: URL of its bytes. A picture that cannot be had or decoded
// (missing, truncated, not an image) leaves the element unmasked, as browsers
// draw it while the image is not there; ok is false then.
func (p *Page) svgMaskImages(v string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(v); {
		j := strings.Index(asciiLower(v[i:]), "url(")
		if j < 0 {
			out.WriteString(v[i:])
			break
		}
		out.WriteString(v[i : i+j])
		k := i + j + 4
		end := strings.IndexByte(v[k:], ')')
		if end < 0 {
			out.WriteString(v[i+j:])
			break
		}
		ref := trimSpace(v[k : k+end])
		if n := len(ref); n >= 2 && (ref[0] == '"' || ref[0] == '\'') && ref[n-1] == ref[0] {
			ref = ref[1 : n-1]
		}
		repl := v[i+j : k+end+1]
		if ref != "" && ref[0] != '#' && !hasPrefixFold(ref, "data:") {
			data, ok := p.fetch(p.resolveURL(ref))
			if !ok || len(data) == 0 || len(data) > maxSVGMaskPicture {
				return "", false
			}
			if !svgLike(data) {
				if _, err := oneimage.DecodeBytes(data); err != nil {
					return "", false
				}
			}
			repl = `url("` + svgPictureDataURL(data) + `")`
		}
		out.WriteString(repl)
		i = k + end + 1
	}
	return out.String(), true
}

// svgPictureDataURL makes a data: URL of a picture's bytes.
func svgPictureDataURL(data []byte) string {
	if svgLike(data) {
		return "data:image/svg+xml," + url.PathEscape(string(data))
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}
