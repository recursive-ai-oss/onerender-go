package raster_test

import (
	"bytes"
	"fmt"
	"image"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Rows added to or dropped from a long list move the rows after them. When
// the frame leaves a move, copying the old pixels and drawing the residual
// damage gives the pixels of a full render.
func TestRowEditMoveEqualsFullRender(t *testing.T) {
	const w, h = 400, 300
	for _, dpr := range []float64{1, 2, 1.5} {
		t.Run(fmt.Sprint(dpr), func(t *testing.T) {
			var sb strings.Builder
			sb.WriteString(`<body style="margin:0"><div id=o>`)
			for i := range 400 {
				fmt.Fprintf(&sb, `<div style="padding:2px 6px;height:20px">Row %d</div>`, i)
			}
			sb.WriteString(`</div>`)
			doc, err := onehtml.ParseBytes([]byte(sb.String()))
			if err != nil {
				t.Fatal(err)
			}
			p := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: onerender.NewRegisteredFonts(), DevicePixelRatio: dpr})
			if err := p.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewSource(3))
			prev, cur := onerender.NewDisplayList(), onerender.NewDisplayList()
			ro := raster.Options{DevicePixelRatio: dpr}
			W, H := int(w*dpr), int(h*dpr)
			if err := p.Paint(prev, onerender.PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			old, err := raster.Render(prev, W, H, ro)
			if err != nil {
				t.Fatal(err)
			}
			moves := 0
			for i := range 20 {
				var kids []onehtml.Node
				for c := doc.ElementByID("o").FirstChild(); c.Valid(); c = c.NextSibling() {
					kids = append(kids, c)
				}
				ed := doc.Edit()
				k := kids[rng.Intn(4)]
				if i%2 == 0 {
					_ = ed.InsertHTMLBefore(k, fmt.Sprintf(`<div style="padding:2px 6px;height:20px">New %d</div>`, i))
				} else {
					_ = ed.Remove(k)
				}
				cs := ed.Commit()
				doc = cs.New
				if _, err := p.Update(doc, cs); err != nil {
					t.Fatal(err)
				}
				p.Layout()
				if err := p.Paint(cur, onerender.PaintOptions{}); err != nil {
					t.Fatal(err)
				}
				var d onerender.DamageRegion
				onerender.ComputeDamage(prev, cur, &d)
				want, err := raster.Render(cur, W, H, ro)
				if err != nil {
					t.Fatal(err)
				}
				got := image.NewNRGBA(old.Rect)
				copy(got.Pix, old.Pix)
				if mv := d.Moves(); len(mv) == 1 {
					if src, dx, dy, ok := mv[0].ToDevicePixels(dpr); ok {
						moves++
						applyMove(got, old, src, dx, dy)
						for _, r := range d.Residual() {
							redraw(t, got, cur, r, dpr, ro)
						}
					} else {
						redrawAll(t, got, cur, &d, dpr, ro)
					}
				} else {
					redrawAll(t, got, cur, &d, dpr, ro)
				}
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Fatalf("frame %d: moved frame differs from a full render (moves %v, damage %v)", i, d.Moves(), d.Rects())
				}
				prev, cur = cur, prev
				old = want
			}
			t.Logf("%d of 20 edit frames left a move", moves)
			if moves < 15 {
				t.Errorf("%d of 20 edit frames left a move, want at least 15", moves)
			}
		})
	}
}
