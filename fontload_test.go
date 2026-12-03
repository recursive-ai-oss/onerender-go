package onerender

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func readTestFont(tb testing.TB, name string) []byte {
	tb.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "fonts", name))
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// zeroTable returns a copy of an sfnt with one table's bytes cleared.
func zeroTable(tb testing.TB, font []byte, tag string) []byte {
	tb.Helper()
	out := append([]byte(nil), font...)
	n := be16(out, 4)
	for i := 0; i < n; i++ {
		r := 12 + 16*i
		if string(out[r:r+4]) == tag {
			off, ln := int(be32(out, r+8)), int(be32(out, r+12))
			clear(out[off : off+ln])
			return out
		}
	}
	tb.Fatalf("no table %s", tag)
	return nil
}

// makeWOFF wraps an sfnt in a WOFF 1.0 container with stored (uncompressed)
// tables, which the format allows when compLength equals origLength.
func makeWOFF(font []byte) []byte {
	n := be16(font, 4)
	head := 44 + 20*n
	out := make([]byte, head)
	copy(out, "wOFF")
	binary.BigEndian.PutUint32(out[4:], be32(font, 0))
	binary.BigEndian.PutUint16(out[12:], uint16(n))
	binary.BigEndian.PutUint32(out[16:], uint32(len(font)))
	binary.BigEndian.PutUint16(out[20:], 1)
	for i := 0; i < n; i++ {
		r := 12 + 16*i
		off, ln := int(be32(font, r+8)), int(be32(font, r+12))
		e := 44 + 20*i
		copy(out[e:], font[r:r+4])
		binary.BigEndian.PutUint32(out[e+4:], uint32(len(out)))
		binary.BigEndian.PutUint32(out[e+8:], uint32(ln))
		binary.BigEndian.PutUint32(out[e+12:], uint32(ln))
		binary.BigEndian.PutUint32(out[e+16:], be32(font, r+4))
		out = append(out, font[off:off+ln]...)
		for len(out)&3 != 0 {
			out = append(out, 0)
		}
	}
	binary.BigEndian.PutUint32(out[8:], uint32(len(out)))
	return out
}

func TestLoadFontStatuses(t *testing.T) {
	sans := readTestFont(t, "LiberationSans-Regular.ttf")
	woff := makeWOFF(sans)
	setU32 := func(b []byte, off int, v uint32) []byte {
		b = append([]byte(nil), b...)
		binary.BigEndian.PutUint32(b[off:], v)
		return b
	}
	cases := []struct {
		name string
		data []byte
		lim  FontLimits
		want FontLoadStatus
	}{
		{"ttf", sans, FontLimits{}, FontLoaded},
		{"empty", nil, FontLimits{}, FontEmpty},
		{"four bytes", []byte{0, 1, 2, 3}, FontLimits{}, FontUnsupportedFormat},
		{"png", []byte("\x89PNG\r\n\x1a\n0000000000"), FontLimits{}, FontUnsupportedFormat},
		{"collection", []byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x00\x00\x00\x0c"), FontLimits{}, FontUnsupportedFormat},
		{"input at limit", sans, FontLimits{MaxInputBytes: len(sans)}, FontLoaded},
		{"input over limit", sans, FontLimits{MaxInputBytes: len(sans) - 1}, FontInputTooLarge},
		{"tables over limit", sans, FontLimits{MaxTables: 3}, FontLimitExceeded},
		{"header only", sans[:12], FontLimits{}, FontInvalidFont},
		{"tables cut off", sans[:3000], FontLimits{}, FontInvalidFont},
		{"cmap zeroed", zeroTable(t, sans, "cmap"), FontLimits{}, FontInvalidFont},
		{"head zeroed", zeroTable(t, sans, "head"), FontLimits{}, FontInvalidFont},
		{"hhea zeroed", zeroTable(t, sans, "hhea"), FontLimits{}, FontInvalidFont},
		{"no tables", func() []byte { b := append([]byte(nil), sans...); b[4], b[5] = 0, 0; return b }(), FontLimits{}, FontInvalidFont},
		{"woff", woff, FontLimits{}, FontLoaded},
		{"woff truncated header", woff[:20], FontLimits{}, FontInvalidContainer},
		{"woff length too large", setU32(woff, 8, 0x00ffffff), FontLimits{}, FontInvalidContainer},
		{"woff truncated", woff[:len(woff)/2], FontLimits{}, FontInvalidContainer},
		{"woff wrong signature", append([]byte("wOFX"), woff[4:]...), FontLimits{}, FontUnsupportedFormat},
		{"woff decoded limit", woff, FontLimits{MaxDecodedBytes: 1000}, FontLimitExceeded},
		{"woff tables limit", woff, FontLimits{MaxTables: 3}, FontLimitExceeded},
		{"woff many tables", func() []byte { b := append([]byte(nil), woff...); b[12], b[13] = 0xea, 0x60; return b }(), FontLimits{}, FontLimitExceeded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			face, err := LoadFont(c.data, c.lim)
			if c.want == FontLoaded {
				if err != nil || face == nil {
					t.Fatalf("got %v, want a face", err)
				}
				if face.Family() != "Liberation Sans" {
					t.Fatalf("family %q", face.Family())
				}
				return
			}
			var fe *FontLoadError
			if !errors.As(err, &fe) {
				t.Fatalf("got %v, want a FontLoadError", err)
			}
			if fe.Status != c.want {
				t.Fatalf("status %v (%v), want %v", fe.Status, fe, c.want)
			}
		})
	}
}

func TestFontsAddFaceDescriptors(t *testing.T) {
	var f Fonts
	serif := readTestFont(t, "LiberationSerif-Regular.ttf")
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	if err := f.AddFace(serif, FaceOptions{Family: "Host"}); err != nil {
		t.Fatal(err)
	}
	if err := f.AddFace(mono, FaceOptions{Family: "Host", Weight: 700, Style: FontStyleItalic, StyleSet: true, Stretch: 75}); err != nil {
		t.Fatal(err)
	}
	faces := f.byName["host"]
	if len(faces) != 2 {
		t.Fatalf("got %d faces", len(faces))
	}
	if got := matchFace(faces, 400, FontStyleNormal, 100); got != faces[0] {
		t.Error("regular request should pick the first face")
	}
	if got := matchFace(faces, 700, FontStyleItalic, 75); got != faces[1] {
		t.Error("bold italic condensed request should pick the second face")
	}
	if f.Len() != 2 {
		t.Errorf("Len = %d", f.Len())
	}
}

func TestMatchFaceWeightSearch(t *testing.T) {
	mk := func(w float64) *FontFace {
		ff := &FontFace{wMin: w, wMax: w, sMin: 100, sMax: 100, style: FontStyleNormal}
		ff.sync()
		return ff
	}
	f300, f400, f500, f700, f900 := mk(300), mk(400), mk(500), mk(700), mk(900)
	cases := []struct {
		set  []*FontFace
		want float64
		got  *FontFace
	}{
		{[]*FontFace{f300, f700}, 400, f300},       // below 400 first for 400 when no 400/500
		{[]*FontFace{f500, f300}, 400, f500},       // 500 is tried right after 400
		{[]*FontFace{f700, f300}, 350, f300},       // lighter first below 400
		{[]*FontFace{f700, f900, f300}, 600, f700}, // heavier first above 500
		{[]*FontFace{f400, f900}, 800, f900},
		{[]*FontFace{f300, f400}, 800, f400}, // nothing heavier: closest lighter
	}
	for i, c := range cases {
		if got := matchFace(c.set, c.want, FontStyleNormal, 100); got.wMin != c.got.wMin {
			t.Errorf("case %d: weight %v picked %v, want %v", i, c.want, got.wMin, c.got.wMin)
		}
	}
}

func TestFontFaceRuleParsing(t *testing.T) {
	src, ok := parseFaceSrc(`url("a b.woff2") format("woff2") tech(variations), local(Foo Bar), url(x.ttf)`)
	if !ok || len(src) != 3 || src[0].url != "a b.woff2" || src[0].formats[0] != "woff2" || src[0].techs[0] != "variations" || !src[1].isLocal || src[1].local != "Foo Bar" {
		t.Fatalf("src = %+v ok=%v", src, ok)
	}
	if _, ok := parseFaceSrc(`url(a.ttf) bogus(1)`); ok {
		t.Error("unknown src function accepted")
	}
	rs, ok := parseUnicodeRange(`U+26, U+0-7F, U+4??`)
	if !ok || len(rs) != 3 || rs[2] != (uniRange{0x400, 0x4FF}) {
		t.Fatalf("ranges = %v", rs)
	}
	if _, ok := parseUnicodeRange(`U+110000`); ok {
		t.Error("code point past U+10FFFF accepted")
	}
	if lo, hi, ok := parseWeightRange("900 200"); !ok || lo != 200 || hi != 900 {
		t.Errorf("reversed weight range: %v %v %v", lo, hi, ok)
	}
	if _, _, ok := parseWeightRange("banana"); ok {
		t.Error("banana is not a weight")
	}
	if st, lo, hi, ok := parseFaceStyle("oblique 10deg 20deg"); !ok || st != FontStyleOblique || lo != 10 || hi != 20 {
		t.Errorf("oblique range: %v %v %v %v", st, lo, hi, ok)
	}
	if v := parseVariationSettings(`"wght" 700, 'opsz' 12.5`); len(v) != 2 || v[0].Tag != "wght" || v[1].Value != 12.5 {
		t.Errorf("variation settings = %v", v)
	}
	if v := parseVariationSettings(`"toolong" 1`); v != nil {
		t.Error("bad tag accepted")
	}
}

func pageWith(tb testing.TB, fonts *Fonts, res func(string) ([]byte, bool), html string) *Page {
	tb.Helper()
	p := NewPage(Options{Fonts: fonts, Resources: res})
	if err := p.LoadDocument(parseHTML(tb, html)); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}

func TestFontFaceRulesInPage(t *testing.T) {
	fonts := &Fonts{}
	if _, err := fonts.Add(readTestFont(t, "LiberationSans-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
	mono := readTestFont(t, "LiberationMono-Regular.ttf")
	html := `<style>@font-face{font-family:M;src:url(m.ttf)}@font-face{font-family:Gone;src:url(none.ttf)}
@media (min-width:5000px){@font-face{font-family:Wide;src:url(m.ttf)}}</style>
<p style="font:20px M"><span id=a>0000</span></p><p style="font:20px Gone, M"><span id=b>0000</span></p><p style="font:20px Wide"><span id=c>0000</span></p>`
	p := pageWith(t, fonts, func(u string) ([]byte, bool) { return mono, u == "m.ttf" }, html)
	if r := rectOf(t, p, "a"); !near(r.W, 48.0078) || r.H != 23 {
		t.Errorf("mono face from an @font-face rule: %v", r)
	}
	if w := rectOf(t, p, "b").W; !near(w, 48.0078) {
		t.Errorf("a failed first source falls to the next family: width %v, want 48", w)
	}
	if w := rectOf(t, p, "c").W; near(w, 48.0078) {
		t.Errorf("a rule inside a media query that does not apply was used")
	}
	// A second page on the same catalog never sees the first page's faces.
	p2 := pageWith(t, fonts, nil, `<p style="font:20px M"><span id=a>0000</span></p>`)
	if w := rectOf(t, p2, "a").W; near(w, 48.0078) {
		t.Errorf("document faces leaked into the shared catalog")
	}
}
