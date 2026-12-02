package onerender

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"recursiveai.org/go/onefont"
	imgtext "recursiveai.org/go/oneimage/text"
)

// FontLimits bound what [LoadFont] reads before it allocates. A zero field
// takes its default.
type FontLimits struct {
	// MaxInputBytes is the largest file accepted (default 32 MiB).
	MaxInputBytes int
	// MaxDecodedBytes is the largest font after a WOFF or WOFF2 container is
	// unpacked (default 64 MiB). The size the container declares is checked
	// first, so an oversized font is refused before it is unpacked.
	MaxDecodedBytes int
	// MaxTables is the most tables a font may declare (default 256).
	MaxTables int
}

// Default font limits.
const (
	DefaultMaxFontInput   = 32 << 20
	DefaultMaxFontDecoded = 64 << 20
	DefaultMaxFontTables  = 256
)

func (l FontLimits) filled() FontLimits {
	if l.MaxInputBytes <= 0 {
		l.MaxInputBytes = DefaultMaxFontInput
	}
	if l.MaxDecodedBytes <= 0 {
		l.MaxDecodedBytes = DefaultMaxFontDecoded
	}
	if l.MaxTables <= 0 {
		l.MaxTables = DefaultMaxFontTables
	}
	return l
}

// FontLoadStatus says why a font file was not loaded.
type FontLoadStatus uint8

// The failures [LoadFont] reports.
const (
	// FontLoaded is the zero status: the font loaded.
	FontLoaded FontLoadStatus = iota
	// FontEmpty: no bytes.
	FontEmpty
	// FontInputTooLarge: more bytes than [FontLimits].MaxInputBytes.
	FontInputTooLarge
	// FontUnsupportedFormat: the signature is not TrueType, OpenType, WOFF or
	// WOFF2, or the file is a collection where a single font is wanted.
	FontUnsupportedFormat
	// FontInvalidContainer: a WOFF or WOFF2 container is damaged (truncated,
	// inconsistent lengths, an invalid compressed stream).
	FontInvalidContainer
	// FontLimitExceeded: the decoded font would exceed
	// [FontLimits].MaxDecodedBytes, or declares more than MaxTables tables.
	FontLimitExceeded
	// FontInvalidFont: the sfnt tables are damaged or use something the
	// reader does not support.
	FontInvalidFont
)

var fontStatusNames = [...]string{"ok", "empty", "input-too-large", "unsupported-format", "invalid-container", "limit-exceeded", "invalid-font"}

// String returns the status as a short hyphenated word ("invalid-font").
func (s FontLoadStatus) String() string {
	if int(s) < len(fontStatusNames) {
		return fontStatusNames[s]
	}
	return "unknown"
}

// FontLoadError is the error [LoadFont] and [Fonts.Add] return for a file
// that cannot be used. Match the kind with errors.As and the Status field.
type FontLoadError struct {
	Status FontLoadStatus
	Detail string
	// Err is the underlying error from the font reader, when there is one.
	Err error
}

// Error implements error.
func (e *FontLoadError) Error() string {
	s := "onerender: font " + e.Status.String()
	if e.Detail != "" {
		s += ": " + e.Detail
	}
	return s
}

// Unwrap returns the reader's error.
func (e *FontLoadError) Unwrap() error { return e.Err }

// ErrNoFonts is returned when a font file has no usable face.
var ErrNoFonts = errors.New("onerender: no usable font in the data")

func fontErr(s FontLoadStatus, detail string, err error) *FontLoadError {
	return &FontLoadError{Status: s, Detail: detail, Err: err}
}

// LoadFont parses one font from TrueType, OpenType (CFF) or WOFF/WOFF2 bytes.
// The limits bound input size, unpacked size and table count; the zero value
// uses the defaults. A collection is not a single font and is refused with
// [FontUnsupportedFormat]; add collections with [Fonts.Add]. The bytes must
// not change while the face is in use. The error is a *[FontLoadError].
func LoadFont(data []byte, lim FontLimits) (*onefont.Face, error) {
	sfnt, err := unwrapFont(data, lim.filled(), false)
	if err != nil {
		return nil, err
	}
	return parseSfntFace(sfnt, 0)
}

// parseSfntFace parses face i of sfnt bytes and checks the tables text
// layout cannot work without.
func parseSfntFace(sfnt []byte, i int) (*onefont.Face, error) {
	face, err := onefont.Parse(sfnt, onefont.WithFace(i))
	if err != nil {
		st := FontInvalidFont
		if errors.Is(err, onefont.ErrUnsupportedFormat) {
			st = FontUnsupportedFormat
		}
		return nil, fontErr(st, "", err)
	}
	m := face.Metrics()
	switch {
	case m.UnitsPerEm <= 0 || m.NumGlyphs <= 0:
		return nil, fontErr(FontInvalidFont, "no head or maxp data", nil)
	case !face.HasTable(onefont.MakeTag("hhea")) || len(face.Table(onefont.MakeTag("hhea"))) < 36 || be16(face.Table(onefont.MakeTag("hhea")), 34) == 0:
		return nil, fontErr(FontInvalidFont, "hhea has no horizontal metrics", nil)
	case !fontHasCmapSubtable(face):
		return nil, fontErr(FontInvalidFont, "cmap has no subtable", nil)
	}
	return face, nil
}

func fontHasCmapSubtable(f *onefont.Face) bool {
	t := f.Table(onefont.MakeTag("cmap"))
	if len(t) < 4 || be16(t, 2) == 0 {
		return false
	}
	return true
}

func be16(b []byte, o int) int {
	if o+2 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[o:]))
}

func be32(b []byte, o int) uint32 {
	if o+4 > len(b) {
		return 0
	}
	return binary.BigEndian.Uint32(b[o:])
}

const (
	sigTTF    = 0x00010000
	sigOTTO   = 'O'<<24 | 'T'<<16 | 'T'<<8 | 'O'
	sigTrue   = 't'<<24 | 'r'<<16 | 'u'<<8 | 'e'
	sigTTCF   = 't'<<24 | 't'<<16 | 'c'<<8 | 'f'
	sigWOFF   = 'w'<<24 | 'O'<<16 | 'F'<<8 | 'F'
	sigWOFF2  = 'w'<<24 | 'O'<<16 | 'F'<<8 | '2'
	woffHead  = 44
	woff2Head = 48
)

// unwrapFont checks the container and limits and returns plain sfnt bytes.
// With allowTTC a TrueType collection is passed through.
func unwrapFont(data []byte, lim FontLimits, allowTTC bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, fontErr(FontEmpty, "", nil)
	}
	if len(data) > lim.MaxInputBytes {
		return nil, fontErr(FontInputTooLarge, fmt.Sprintf("%d bytes, limit %d", len(data), lim.MaxInputBytes), nil)
	}
	if len(data) < 4 {
		return nil, fontErr(FontUnsupportedFormat, "too short to have a signature", nil)
	}
	switch sig := be32(data, 0); sig {
	case sigTTF, sigOTTO, sigTrue:
		if len(data) < 12 {
			return nil, fontErr(FontInvalidFont, "file shorter than a table directory header", nil)
		}
		if n := be16(data, 4); n > lim.MaxTables {
			return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d tables, limit %d", n, lim.MaxTables), nil)
		}
		return data, nil
	case sigTTCF:
		if allowTTC {
			return data, nil
		}
		return nil, fontErr(FontUnsupportedFormat, "a collection, not a single font", nil)
	case sigWOFF:
		return unwrapWOFF(data, lim, false)
	case sigWOFF2:
		return unwrapWOFF(data, lim, true)
	}
	return nil, fontErr(FontUnsupportedFormat, "unknown signature", nil)
}

// The WOFF2 known-table list (WOFF2 section 5.1, table 5.1): the low six
// bits of a directory entry's flags index it; 63 means the tag follows.
var woff2Tags = [63]string{
	"cmap", "head", "hhea", "hmtx", "maxp", "name", "OS/2", "post", "cvt ", "fpgm", "glyf", "loca", "prep", "CFF ", "VORG",
	"EBDT", "EBLC", "gasp", "hdmx", "kern", "LTSH", "PCLT", "VDMX", "vhea", "vmtx", "BASE", "GDEF", "GPOS", "GSUB", "EBSC",
	"JSTF", "MATH", "CBDT", "CBLC", "COLR", "CPAL", "SVG ", "sbix", "acnt", "avar", "bdat", "bloc", "bsln", "cvar", "fdsc",
	"feat", "fmtx", "fvar", "gvar", "hsty", "just", "lcar", "mort", "morx", "opbd", "prop", "trak", "Zapf", "Silf", "Glat",
	"Gloc", "Feat", "Sill",
}

// unwrapWOFF validates a WOFF or WOFF2 header and table directory against the
// limits, then has the image library's reader unpack the tables, which this
// package reassembles into a plain sfnt.
func unwrapWOFF(data []byte, lim FontLimits, v2 bool) ([]byte, error) {
	head := woffHead
	if v2 {
		head = woff2Head
	}
	if len(data) < head {
		return nil, fontErr(FontInvalidContainer, "shorter than the container header", nil)
	}
	if int(be32(data, 8)) > len(data) || int(be32(data, 8)) < head {
		return nil, fontErr(FontInvalidContainer, "length field disagrees with the file size", nil)
	}
	flavor := be32(data, 4)
	if flavor == sigTTCF {
		return nil, fontErr(FontUnsupportedFormat, "a collection, not a single font", nil)
	}
	n := be16(data, 12)
	if n == 0 {
		return nil, fontErr(FontInvalidContainer, "no tables", nil)
	}
	if n > lim.MaxTables {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d tables, limit %d", n, lim.MaxTables), nil)
	}
	total := int64(be32(data, 16))
	if total > int64(lim.MaxDecodedBytes) {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d bytes decoded, limit %d", total, lim.MaxDecodedBytes), nil)
	}
	var tags []string
	var sum int64
	if !v2 {
		if head+20*n > len(data) {
			return nil, fontErr(FontInvalidContainer, "table directory outside the file", nil)
		}
		for i := 0; i < n; i++ {
			e := head + 20*i
			tags = append(tags, string(data[e:e+4]))
			sum += int64(be32(data, e+12))
		}
	} else {
		p := head
		for i := 0; i < n; i++ {
			if p >= len(data) {
				return nil, fontErr(FontInvalidContainer, "table directory outside the file", nil)
			}
			fl := data[p]
			p++
			var tag string
			if fl&63 == 63 {
				if p+4 > len(data) {
					return nil, fontErr(FontInvalidContainer, "table directory outside the file", nil)
				}
				tag = string(data[p : p+4])
				p += 4
			} else {
				tag = woff2Tags[fl&63]
			}
			orig, np, ok := woff2Base128(data, p)
			if !ok {
				return nil, fontErr(FontInvalidContainer, "bad table length in the directory", nil)
			}
			p = np
			// A table with a transform carries a second length (WOFF2 section
			// 5.1): version 0 is the transform for glyf and loca, and the null
			// transform for every other table.
			transformed := fl>>6 != 0
			if tag == "glyf" || tag == "loca" {
				transformed = fl>>6 == 0
			}
			if transformed {
				_, np, ok = woff2Base128(data, p)
				if !ok {
					return nil, fontErr(FontInvalidContainer, "bad transformed length in the directory", nil)
				}
				p = np
			}
			tags = append(tags, tag)
			sum += int64(orig)
		}
	}
	if sum > int64(lim.MaxDecodedBytes) {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d bytes decoded, limit %d", sum, lim.MaxDecodedBytes), nil)
	}
	fc := imgtext.NewFontCollection()
	fam, err := fc.Add(data)
	if err != nil {
		return nil, fontErr(FontInvalidContainer, "the container does not unpack", err)
	}
	f, err := fam.Font(12, 0)
	if err != nil {
		return nil, fontErr(FontInvalidContainer, "the container does not unpack", err)
	}
	type tab struct {
		tag  string
		data []byte
	}
	var tabs []tab
	seen := map[string]bool{}
	for _, t := range tags {
		if seen[t] {
			continue
		}
		seen[t] = true
		if b := f.Table(t); b != nil {
			tabs = append(tabs, tab{t, b})
		}
	}
	if len(tabs) == 0 {
		return nil, fontErr(FontInvalidFont, "no tables after unpacking", nil)
	}
	sort.Slice(tabs, func(i, j int) bool { return tabs[i].tag < tabs[j].tag })
	size := 12 + 16*len(tabs)
	for _, t := range tabs {
		size += (len(t.data) + 3) &^ 3
	}
	if size > lim.MaxDecodedBytes {
		return nil, fontErr(FontLimitExceeded, fmt.Sprintf("%d bytes decoded, limit %d", size, lim.MaxDecodedBytes), nil)
	}
	out := make([]byte, size)
	binary.BigEndian.PutUint32(out, flavor)
	binary.BigEndian.PutUint16(out[4:], uint16(len(tabs)))
	// searchRange, entrySelector and rangeShift as the OpenType header states.
	sel := 0
	for 1<<(sel+1) <= len(tabs) {
		sel++
	}
	binary.BigEndian.PutUint16(out[6:], uint16(16<<sel))
	binary.BigEndian.PutUint16(out[8:], uint16(sel))
	binary.BigEndian.PutUint16(out[10:], uint16(16*len(tabs)-16<<sel))
	off := 12 + 16*len(tabs)
	for i, t := range tabs {
		r := 12 + 16*i
		copy(out[r:], t.tag)
		binary.BigEndian.PutUint32(out[r+4:], sfntChecksum(t.data))
		binary.BigEndian.PutUint32(out[r+8:], uint32(off))
		binary.BigEndian.PutUint32(out[r+12:], uint32(len(t.data)))
		copy(out[off:], t.data)
		off += (len(t.data) + 3) &^ 3
	}
	return out, nil
}

func sfntChecksum(b []byte) uint32 {
	var s uint32
	for i := 0; i+4 <= len(b); i += 4 {
		s += binary.BigEndian.Uint32(b[i:])
	}
	if r := len(b) & 3; r != 0 {
		var w [4]byte
		copy(w[:], b[len(b)&^3:])
		s += binary.BigEndian.Uint32(w[:])
	}
	return s
}

// woff2Base128 reads a UIntBase128 (WOFF2 section 4.1).
func woff2Base128(b []byte, p int) (v uint32, next int, ok bool) {
	for i := 0; i < 5; i++ {
		if p >= len(b) {
			return 0, p, false
		}
		c := b[p]
		p++
		if i == 0 && c == 0x80 {
			return 0, p, false
		}
		if v&0xFE000000 != 0 {
			return 0, p, false
		}
		v = v<<7 | uint32(c&0x7F)
		if c&0x80 == 0 {
			return v, p, true
		}
	}
	return 0, p, false
}
