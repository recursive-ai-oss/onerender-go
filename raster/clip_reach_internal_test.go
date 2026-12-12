package raster

import (
	"bytes"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
)

// The reach of a clip is its shape cut by the clips around it. A turned box
// holds a clip that lies beside it: the bounding boxes of the two shapes
// overlap, the shapes share no pixel, so nothing inside the inner clip can
// show and the rasterizer leaves it out. The picture is the one a rasterizer
// that keeps only the bounding boxes draws.
func TestClipReachIsCutByEnclosingClips(t *testing.T) {
	const doc = `<body style="margin:0"><div style="position:absolute;left:100px;top:100px;width:100px;height:100px;overflow:hidden;transform:rotate(45deg);background:#9cf">
<div style="position:absolute;left:-50px;top:40px;width:45px;height:55px;overflow:hidden"><div style="width:400px;height:400px;background:#e00">hidden hidden hidden hidden</div></div>
<div style="position:absolute;left:20px;top:20px;width:30px;height:30px;background:#0a0"></div></div></body>`
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 300, Fonts: onerender.NewRegisteredFonts()})
	d, err := onehtml.ParseBytes([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(d); err != nil {
		t.Fatal(err)
	}
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	draw := func(loose bool) ([]byte, int) {
		n := 0
		img, err := Render(l, 300, 300, Options{looseClips: loose, onLeaf: func(*onerender.Item) { n++ }})
		if err != nil {
			t.Fatal(err)
		}
		return img.Pix, n
	}
	cut, nCut := draw(false)
	loose, nLoose := draw(true)
	if !bytes.Equal(cut, loose) {
		t.Error("leaving out what a clip cannot reach changed the picture")
	}
	if nCut >= nLoose {
		t.Errorf("drew %d items with the cut reach and %d without: nothing was left out", nCut, nLoose)
	}
	// The turned box and what it holds still show.
	seen := map[[3]byte]bool{}
	for i := 0; i < len(cut); i += 4 {
		seen[[3]byte{cut[i], cut[i+1], cut[i+2]}] = true
	}
	if !seen[[3]byte{0x99, 0xcc, 0xff}] || !seen[[3]byte{0, 0xaa, 0}] {
		t.Error("the rotated box or its green child is missing")
	}
	if seen[[3]byte{0xee, 0, 0}] {
		t.Error("content outside the clips was drawn")
	}
}
