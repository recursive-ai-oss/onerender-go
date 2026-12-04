package onerender

import (
	"encoding/binary"
	"sync"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// vertMetrics are the vertical advances of a face (the vhea and vmtx tables),
// which set the room an upright glyph takes along a vertical line (CSS
// Writing Modes 4 section 5.1; OpenType vmtx).
type vertMetrics struct {
	once    sync.Once
	advance []byte // the vmtx long metrics, four bytes each
	long    int    // how many glyphs have a metric of their own
}

func (ff *FontFace) vertical() *vertMetrics {
	v := &ff.vm
	v.once.Do(func() {
		if ff.Face == nil {
			return
		}
		v.advance, v.long = parseVMTX(ff.Face.Table(onefont.MakeTag("vhea")), ff.Face.Table(onefont.MakeTag("vmtx")))
	})
	return v
}

// parseVMTX returns the long vertical metrics and their count from the vhea
// and vmtx tables, or none when either is missing or too short.
func parseVMTX(vhea, vmtx []byte) ([]byte, int) {
	if len(vhea) < 36 {
		return nil, 0
	}
	n := int(binary.BigEndian.Uint16(vhea[34:]))
	if n == 0 || len(vmtx) < n*4 {
		return nil, 0
	}
	return vmtx[:n*4], n
}

// verticalAdvance returns the advance height of a glyph in font units; ok is
// false when the face has no vertical metrics. Glyphs past the long metrics
// share the last one's advance.
func (v *vertMetrics) verticalAdvance(gid uint16) (units float64, ok bool) {
	if v.long == 0 {
		return 0, false
	}
	i := int(gid)
	if i >= v.long {
		i = v.long - 1
	}
	return float64(binary.BigEndian.Uint16(v.advance[i*4:])), true
}

// verticalFeatures reports whether the OpenType features that choose the
// glyphs of upright text in a vertical line apply: vert and vrt2 substitute
// vertical forms (CSS Writing Modes 4 section 5.1). Sideways text has none.
// The style's own feature settings still win.
func verticalFeatures(st *Style) bool {
	return st.WritingMode.flow() != flowSLR && st.WritingMode.Vertical() && st.TextOrientation != TextOrientationSideways
}

// uprightAdvances replaces the advances of the upright glyphs of a vertical
// line by their vertical advances when the face has them; the others, and
// faces without vertical metrics, keep the horizontal advance.
func uprightAdvances(p *piece, ps []byte, st *Style, k float64) {
	if !verticalFeatures(st) {
		return
	}
	vm := p.face.vertical()
	if vm.long == 0 {
		return
	}
	for i, g := range p.glyphs {
		cl := int(p.cl[i])
		if cl < 0 || cl >= len(ps) {
			continue
		}
		r, _ := utf8.DecodeRune(ps[cl:])
		if !uprightRune(r, st.TextOrientation) {
			continue
		}
		if u, ok := vm.verticalAdvance(g); ok {
			p.adv[i] = u * k
		}
	}
}
