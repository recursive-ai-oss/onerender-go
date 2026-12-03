package pdf

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// fontSink is the seam between the writer and font embedding. The writer
// records which glyphs of which face the pages show, with the text of each
// glyph's cluster, and asks for the font objects once, when the file is
// finished. Everything about the font program (subsetting, widths, the
// ToUnicode map) lives behind it.
type fontSink interface {
	// code records that face f shows glyph gid for the cluster text and
	// returns the two-byte string code to write for it.
	code(f *onerender.FontFace, gid uint16, text string) uint16
	// agrees reports whether the ToUnicode map of face f gives glyph gid the
	// text.
	agrees(f *onerender.FontFace, gid uint16, text string) bool
	// width returns the advance of the glyph in thousandths of the font size,
	// as the font object will state it.
	width(f *onerender.FontFace, gid uint16) float64
	// finish creates the font objects and returns each face's reference.
	finish(doc *onepdf.Document, compress bool) (map[*onerender.FontFace]onepdf.Ref, error)
}

// sfntBytes assembles the tables of a parsed face into a font file. The face
// keeps no file bytes, so the directory is rebuilt; the tables are not
// altered.
func sfntBytes(f *onefont.Face) []byte {
	tags := f.Tags()
	n := len(tags)
	ver := uint32(0x00010000)
	for _, t := range tags {
		if t == onefont.MakeTag("CFF ") || t == onefont.MakeTag("CFF2") {
			ver = 0x4F54544F
			break
		}
	}
	sr := 1
	es := 0
	for sr*2 <= n {
		sr *= 2
		es++
	}
	out := make([]byte, 12+16*n)
	binary.BigEndian.PutUint32(out, ver)
	binary.BigEndian.PutUint16(out[4:], uint16(n))
	binary.BigEndian.PutUint16(out[6:], uint16(sr*16))
	binary.BigEndian.PutUint16(out[8:], uint16(es))
	binary.BigEndian.PutUint16(out[10:], uint16(n*16-sr*16))
	for i, t := range tags {
		data := f.Table(t)
		off := len(out)
		out = append(out, data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		var sum uint32
		for k := 0; k < len(data); k += 4 {
			var w [4]byte
			copy(w[:], data[k:])
			sum += binary.BigEndian.Uint32(w[:])
		}
		e := out[12+16*i:]
		binary.BigEndian.PutUint32(e, uint32(t))
		binary.BigEndian.PutUint32(e[4:], sum)
		binary.BigEndian.PutUint32(e[8:], uint32(off))
		binary.BigEndian.PutUint32(e[12:], uint32(len(data)))
	}
	return out
}

// glyphSet is what one face shows.
type glyphSet struct {
	face  *onerender.FontFace
	text  map[uint16]string
	order int
}

// plainFonts writes a Type 0 font with Identity-H encoding, the glyph ids as
// codes, widths from the face and a ToUnicode map from the cluster text. It
// does not embed a font program.
type plainFonts struct {
	sets  map[*onerender.FontFace]*glyphSet
	order []*glyphSet
	adv   map[*onerender.FontFace]map[uint16]float64
}

func newPlainFonts() *plainFonts {
	return &plainFonts{sets: map[*onerender.FontFace]*glyphSet{}, adv: map[*onerender.FontFace]map[uint16]float64{}}
}

func (p *plainFonts) code(f *onerender.FontFace, gid uint16, text string) uint16 {
	s := p.sets[f]
	if s == nil {
		s = &glyphSet{face: f, text: map[uint16]string{}, order: len(p.order)}
		p.sets[f] = s
		p.order = append(p.order, s)
	}
	if old, ok := s.text[gid]; !ok || (old == "" && text != "") {
		s.text[gid] = text
	}
	return gid
}

func (p *plainFonts) agrees(f *onerender.FontFace, gid uint16, text string) bool {
	s := p.sets[f]
	return s != nil && s.text[gid] == text
}

func (p *plainFonts) width(f *onerender.FontFace, gid uint16) float64 {
	m := p.adv[f]
	if m == nil {
		m = map[uint16]float64{}
		p.adv[f] = m
	}
	if v, ok := m[gid]; ok {
		return v
	}
	upem := float64(f.Face.UnitsPerEm())
	if upem <= 0 {
		upem = 1000
	}
	v := float64(int(float64(float64(f.Face.Advance(onefont.GlyphID(gid)))*1000/upem) + 0.5))
	m[gid] = v
	return v
}

func hex16(s string) string {
	var b strings.Builder
	for _, u := range encodeUTF16(s) {
		fmt.Fprintf(&b, "%04X", u)
	}
	return b.String()
}

func encodeUTF16(s string) []uint16 {
	var out []uint16
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
		} else {
			out = append(out, uint16(r))
		}
	}
	return out
}

func (p *plainFonts) finish(doc *onepdf.Document, compress bool) (map[*onerender.FontFace]onepdf.Ref, error) {
	out := map[*onerender.FontFace]onepdf.Ref{}
	for _, s := range p.order {
		f := s.face
		upem := float64(f.Face.UnitsPerEm())
		if upem <= 0 {
			upem = 1000
		}
		m := f.Face.Metrics()
		gids := make([]int, 0, len(s.text))
		for g := range s.text {
			gids = append(gids, int(g))
		}
		sort.Ints(gids)
		name := f.Face.PostScriptName()
		if name == "" {
			name = "Font"
		}
		name = strings.Map(func(r rune) rune {
			if r > 32 && r < 127 && !strings.ContainsRune("()<>[]{}/%#", r) {
				return r
			}
			return '-'
		}, name)
		var cm strings.Builder
		cm.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n1 begincodespacerange\n<0000> <FFFF>\nendcodespacerange\n")
		for k := 0; k < len(gids); k += 100 {
			end := min(k+100, len(gids))
			cnt := 0
			var blk strings.Builder
			for _, g := range gids[k:end] {
				if t := s.text[uint16(g)]; t != "" {
					fmt.Fprintf(&blk, "<%04X> <%s>\n", g, hex16(t))
					cnt++
				}
			}
			if cnt > 0 {
				fmt.Fprintf(&cm, "%d beginbfchar\n%sendbfchar\n", cnt, blk.String())
			}
		}
		cm.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
		tu := onepdf.NewStream(onepdf.NewDict(), nil)
		if err := tu.SetData([]byte(cm.String()), compress); err != nil {
			return nil, err
		}
		tuRef, err := doc.AddObject(tu)
		if err != nil {
			return nil, err
		}
		sc := func(v int32) onepdf.Object { return onepdf.Int(int64(float64(v)*1000/upem + 0.5*sign(float64(v)))) }
		fd := onepdf.NewDict()
		fd.Set("Type", onepdf.Name("FontDescriptor"))
		fd.Set("FontName", onepdf.Name(name))
		flags := 32
		if m.IsFixedPitch {
			flags |= 1
		}
		if m.IsItalic {
			flags |= 64
		}
		fd.Set("Flags", onepdf.Int(flags))
		asc, desc := m.Ascender, m.Descender
		fd.Set("FontBBox", onepdf.NewArray(onepdf.Int(0), sc(desc), onepdf.Int(1000), sc(asc)))
		fd.Set("ItalicAngle", onepdf.Real(float64(m.ItalicAngle)))
		fd.Set("Ascent", sc(asc))
		fd.Set("Descent", sc(desc))
		cap := m.CapHeight
		if cap == 0 {
			cap = asc
		}
		fd.Set("CapHeight", sc(cap))
		fd.Set("StemV", onepdf.Int(80))
		fdRef, err := doc.AddObject(fd)
		if err != nil {
			return nil, err
		}
		w := onepdf.NewArray()
		for _, g := range gids {
			w.Append(onepdf.Int(g))
			w.Append(onepdf.NewArray(onepdf.Real(p.width(f, uint16(g)))))
		}
		cid := onepdf.NewDict()
		cid.Set("Type", onepdf.Name("Font"))
		cid.Set("Subtype", onepdf.Name("CIDFontType2"))
		cid.Set("BaseFont", onepdf.Name(name))
		si := onepdf.NewDict()
		si.Set("Registry", onepdf.String("Adobe"))
		si.Set("Ordering", onepdf.String("Identity"))
		si.Set("Supplement", onepdf.Int(0))
		cid.Set("CIDSystemInfo", si)
		cid.Set("FontDescriptor", fdRef)
		cid.Set("CIDToGIDMap", onepdf.Name("Identity"))
		cid.Set("W", w)
		cidRef, err := doc.AddObject(cid)
		if err != nil {
			return nil, err
		}
		t0 := onepdf.NewDict()
		t0.Set("Type", onepdf.Name("Font"))
		t0.Set("Subtype", onepdf.Name("Type0"))
		t0.Set("BaseFont", onepdf.Name(name))
		t0.Set("Encoding", onepdf.Name("Identity-H"))
		t0.Set("DescendantFonts", onepdf.NewArray(cidRef))
		t0.Set("ToUnicode", tuRef)
		ref, err := doc.AddObject(t0)
		if err != nil {
			return nil, err
		}
		out[f] = ref
	}
	return out, nil
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}
