package onerender

import (
	"encoding/binary"
	"sort"
	"testing"
)

// withWeightAxis returns a copy of a TrueType font with an fvar table giving
// it a weight axis from 100 to 900 with the default at 400: a variable font
// as far as the axes go, which is all the matching and instancing look at.
func withWeightAxis(t testing.TB, ttf []byte) []byte {
	t.Helper()
	be := binary.BigEndian
	n := int(be.Uint16(ttf[4:]))
	type rec struct {
		tag      string
		sum      uint32
		off, len uint32
	}
	var recs []rec
	for i := 0; i < n; i++ {
		d := ttf[12+16*i:]
		recs = append(recs, rec{string(d[:4]), be.Uint32(d[4:]), be.Uint32(d[8:]), be.Uint32(d[12:])})
	}
	fixed := func(v float64) uint32 { return uint32(int32(v * 65536)) }
	fvar := make([]byte, 36)
	be.PutUint16(fvar[0:], 1)  // major
	be.PutUint16(fvar[4:], 16) // axes array offset
	be.PutUint16(fvar[6:], 2)
	be.PutUint16(fvar[8:], 1)   // axis count
	be.PutUint16(fvar[10:], 20) // axis size
	be.PutUint16(fvar[14:], 8)
	copy(fvar[16:], "wght")
	be.PutUint32(fvar[20:], fixed(100))
	be.PutUint32(fvar[24:], fixed(400))
	be.PutUint32(fvar[28:], fixed(900))
	be.PutUint16(fvar[34:], 256)
	var sum uint32
	for i := 0; i < len(fvar); i += 4 {
		sum += be.Uint32(fvar[i:])
	}
	dirEnd := 12 + 16*(n+1)
	out := make([]byte, dirEnd, len(ttf)+64)
	copy(out, ttf[:12])
	be.PutUint16(out[4:], uint16(n+1))
	// the search fields: a parser may ignore them, but keep them right
	pow, log := 1, 0
	for pow*2 <= n+1 {
		pow *= 2
		log++
	}
	be.PutUint16(out[6:], uint16(pow*16))
	be.PutUint16(out[8:], uint16(log))
	be.PutUint16(out[10:], uint16((n+1)*16-pow*16))
	recs = append(recs, rec{"fvar", sum, uint32(len(ttf) + dirEnd - 12 - 16*n), 36})
	sort.Slice(recs, func(i, j int) bool { return recs[i].tag < recs[j].tag })
	body := append([]byte(nil), ttf[12+16*n:]...)
	for i, r := range recs {
		d := out[12+16*i:]
		copy(d, r.tag)
		be.PutUint32(d[4:], r.sum)
		if r.tag == "fvar" {
			be.PutUint32(d[8:], uint32(dirEnd+len(body)))
		} else {
			be.PutUint32(d[8:], r.off+16)
		}
		be.PutUint32(d[12:], r.len)
	}
	out = append(out, body...)
	return append(out, fvar...)
}

// An installed variable font is listed at its default weight; it follows the
// requested weight on its first shaping through its weight axis, and no bold
// is faked on top.
func TestInstalledVariableFontFollowsWeight(t *testing.T) {
	sys := &fakeSystem{families: map[string][]byte{"varsans": withWeightAxis(t, readFile(t, "testdata", "fonts", "LiberationSans-Regular.ttf"))}}
	p := systemPage(t, sys, `<body style="font:20px VarSans"><p id=r>regular</p><p id=b style="font-weight:700">bolder</p><p id=l style="font-weight:200">lighter</p>`)
	p.Layout()
	face := func(text string) *FontFace {
		n := textNodeWith(t, p, text)
		for _, fr := range p.fragIndex()[n] {
			for _, r := range fr.f.Runs {
				if r.Face != nil {
					return p.runFace(r.Face, p.tree.nodes[p.tree.nodes[n].parent].style)
				}
			}
		}
		t.Fatalf("no run for %q", text)
		return nil
	}
	reg, bold, light := face("regular"), face("bolder"), face("lighter")
	if bold.inst == nil || light.inst == nil {
		t.Fatalf("variable instances not used: bold %v light %v", bold.inst != nil, light.inst != nil)
	}
	if FaceKey(bold) == FaceKey(reg) || FaceKey(bold) == FaceKey(light) {
		t.Fatal("weights share one design")
	}
	if b, _ := bold.synthesis(&Style{FontWeight: 700}); b {
		t.Fatal("bold faked on top of the weight axis")
	}
}
