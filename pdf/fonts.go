package pdf

import (
	"encoding/binary"
	"errors"
	"fmt"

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

// embeddedFonts writes each face as an embedded, subset Type 0 font through
// onepdf's embedder: the codes are the face's own glyph ids (Identity-H), the
// widths are the embedder's own whole thousandths so text positioned with them
// agrees with the file, and /ToUnicode maps each glyph to the text of its
// cluster. The face keeps no file bytes, so the sfnt is rebuilt from its tables
// (see sfntBytes); a face from a collection therefore becomes a single font
// at index 0.
type embeddedFonts struct {
	faces map[*onerender.FontFace]*faceEmbed
	order []*faceEmbed
	note  func(onerender.DiagnosticKind, string)
	err   error
}

type faceEmbed struct {
	face *onerender.FontFace
	emb  *onepdf.FontEmbedder // nil when the face could not be embedded
	// text is what the embedder's ToUnicode map holds for each glyph used.
	text map[uint16]string
}

func newEmbeddedFonts(note func(onerender.DiagnosticKind, string)) *embeddedFonts {
	return &embeddedFonts{faces: map[*onerender.FontFace]*faceEmbed{}, note: note}
}

// open returns the embedder record of f, creating it on first use. A font whose
// OS/2 fsType restricts embedding is embedded anyway, with a diagnostic, so
// that the glyphs are never missing from the file and the profiles that
// require embedded fonts can be met; the licence is the caller's to check.
func (p *embeddedFonts) open(f *onerender.FontFace) *faceEmbed {
	if fe := p.faces[f]; fe != nil {
		return fe
	}
	fe := &faceEmbed{face: f}
	p.faces[f] = fe
	p.order = append(p.order, fe)
	name := f.Face.PostScriptName()
	file, err := onepdf.OpenFontFile(sfntBytes(f.Face), 0)
	if err != nil {
		p.fail(fmt.Errorf("font %q cannot be embedded: %w", name, err))
		return fe
	}
	emb, err := onepdf.NewFontEmbedder(file)
	if errors.Is(err, onepdf.ErrFontEmbed) {
		p.note(onerender.DiagUnsupported, fmt.Sprintf("font %q restricts embedding (%s); it was embedded anyway", name, file.EmbeddingRights()))
		emb, err = onepdf.NewFontEmbedder(file, onepdf.WithIgnoreEmbeddingRestrictions())
	}
	if err != nil {
		p.fail(fmt.Errorf("font %q cannot be embedded: %w", name, err))
		return fe
	}
	fe.emb = emb
	return fe
}

func (p *embeddedFonts) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

func (p *embeddedFonts) code(f *onerender.FontFace, gid uint16, text string) uint16 {
	if fe := p.open(f); fe.emb != nil {
		if err := fe.emb.Use(int(gid), text); err != nil {
			p.note(onerender.DiagMissingGlyph, fmt.Sprintf("glyph %d is not in font %q", gid, f.Face.PostScriptName()))
		} else {
			if fe.text == nil {
				fe.text = map[uint16]string{}
			}
			if old, seen := fe.text[gid]; !seen || (old == "" && text != "") {
				fe.text[gid] = text
			}
		}
	}
	return gid
}

// agrees reports whether the ToUnicode map gives glyph gid the text, by the
// embedder's own rule: a glyph keeps the first non-empty text it was used for.
func (p *embeddedFonts) agrees(f *onerender.FontFace, gid uint16, text string) bool {
	fe := p.open(f)
	return fe.emb != nil && fe.text[gid] == text
}

func (p *embeddedFonts) width(f *onerender.FontFace, gid uint16) float64 {
	if fe := p.open(f); fe.emb != nil {
		return fe.emb.Advance(int(gid))
	}
	return 0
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

func (p *embeddedFonts) finish(doc *onepdf.Document, compress bool) (map[*onerender.FontFace]onepdf.Ref, error) {
	if p.err != nil {
		return nil, p.err
	}
	out := map[*onerender.FontFace]onepdf.Ref{}
	for _, fe := range p.order {
		// Subsetting keeps the component glyphs that composite glyphs name,
		// and those can have higher numbers than any glyph shown; the
		// embedder sizes its code-to-glyph map by the highest glyph shown.
		// Marking the face's last glyph as used makes that map cover every
		// glyph, at the cost of one more glyph in the subset.
		if n := fe.face.Face.NumGlyphs(); n > 0 {
			_ = fe.emb.Use(n-1, "")
		}
		ref, err := finishFont(fe.emb, doc)
		if err != nil {
			return nil, fmt.Errorf("font %q: %w", fe.face.Face.PostScriptName(), err)
		}
		out[fe.face] = ref
	}
	return out, nil
}

// finishFont writes one font. The font program is untrusted, so a failure
// inside the embedder, however it shows, is an error of this font and never
// a panic of the caller.
func finishFont(e *onepdf.FontEmbedder, doc *onepdf.Document) (ref onepdf.Ref, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the font program is not usable: %v", r)
		}
	}()
	return e.Finish(doc)
}
