package onerender

import (
	"encoding/binary"
	"testing"

	"recursiveai.org/go/onefont"
)

func TestParseVMTX(t *testing.T) {
	vhea := make([]byte, 36)
	binary.BigEndian.PutUint16(vhea[34:], 2)
	vmtx := []byte{3, 232, 0, 0, 1, 244, 0, 0, 0, 7}
	adv, n := parseVMTX(vhea, vmtx)
	if n != 2 || len(adv) != 8 {
		t.Fatalf("long metrics = %d (%d bytes), want 2 (8)", n, len(adv))
	}
	v := &vertMetrics{advance: adv, long: n}
	for gid, want := range map[uint16]float64{0: 1000, 1: 500, 9: 500} {
		if got, ok := v.verticalAdvance(gid); !ok || got != want {
			t.Errorf("glyph %d: advance %v %v, want %v", gid, got, ok, want)
		}
	}
	if _, n := parseVMTX(vhea[:10], vmtx); n != 0 {
		t.Error("a short vhea gave metrics")
	}
	if _, n := parseVMTX(vhea, vmtx[:6]); n != 0 {
		t.Error("a short vmtx gave metrics")
	}
	if _, ok := (&vertMetrics{}).verticalAdvance(3); ok {
		t.Error("a face without metrics gave an advance")
	}
}

// Upright text of a vertical line asks the font for its vertical forms;
// sideways text and horizontal lines do not.
func TestVerticalFeatures(t *testing.T) {
	has := func(feats []onefont.Feature, tag string) bool {
		for _, f := range feats {
			if f.Tag == onefont.MakeTag(tag) && f.Value == 1 {
				return true
			}
		}
		return false
	}
	for _, tc := range []struct {
		mode   WritingMode
		orient TextOrientation
		want   bool
	}{
		{WritingModeVerticalRl, TextOrientationMixed, true},
		{WritingModeVerticalLr, TextOrientationUpright, true},
		{WritingModeVerticalRl, TextOrientationSideways, false},
		{WritingModeSidewaysLr, TextOrientationMixed, false},
		{WritingModeHorizontalTb, TextOrientationMixed, false},
	} {
		f := fontFeatures(&Style{WritingMode: tc.mode, TextOrientation: tc.orient}, nil)
		if has(f, "vert") != tc.want || has(f, "vrt2") != tc.want {
			t.Errorf("%v %v: features %v, want vert and vrt2 = %v", tc.mode, tc.orient, f, tc.want)
		}
	}
}

// A face with vertical metrics sets its upright glyphs at the vertical
// advance; sideways glyphs keep the horizontal one.
func TestUprightAdvances(t *testing.T) {
	ff := &FontFace{}
	ff.vm = &vertMetrics{advance: []byte{3, 232, 0, 0, 1, 244, 0, 0}, long: 2}
	ps := []byte("a\u3042")
	p := &piece{face: ff, glyphs: []uint16{0, 1}, adv: []float64{10, 20}, cl: []int32{0, 1}}
	uprightAdvances(p, ps, &Style{WritingMode: WritingModeVerticalRl}, 0.01)
	if p.adv[0] != 10 || p.adv[1] != 5 {
		t.Errorf("advances = %v, want [10 5]", p.adv)
	}
}

// Letter-spacing adds room between upright characters along a vertical line,
// none after the last one (CSS Text 4 section 8.2).
func TestUprightLetterSpacing(t *testing.T) {
	page := func(ls string) *Page {
		return newTestPage(t, `<body style="margin:0"><p style="writing-mode:vertical-rl;text-orientation:upright;margin:0;font:20px/20px Liberation Sans;letter-spacing:`+ls+`"><span id=s>abc</span></p></body>`, 400, 300)
	}
	base := rectOf(t, page("0"), "s").H
	got := rectOf(t, page("5px"), "s").H
	if !near(got, base+10) {
		t.Errorf("3 characters with letter-spacing 5px: %v along the line, want %v", got, base+10)
	}
}
