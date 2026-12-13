package raster_test

import (
	"bytes"
	"fmt"
	"image"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// moveScene is a page and the changes a frame makes to it.
type moveScene struct {
	name string
	html string
	// step makes frame i's changes: a scroll, and whatever else changes in
	// the same frame.
	step func(t *testing.T, p *onerender.Page, rng *rand.Rand, i int)
	// minMoves is how many of the frames must leave a move.
	minMoves int
}

func rowsBody(n int, rowStyle, extra string) string {
	return `<style>.r:hover{background:#fda}</style><body style="margin:0;background:#fff">` + extra + rowsHTML(n, rowStyle)
}

func rowsHTML(n int, rowStyle string) string { return rowsWith(n, rowStyle, true) }

// rowsWith makes rows of text; ring adds a bordered span to each, whose thin
// ring the rasteriser does not draw to the same pixels at every height.
func rowsWith(n int, rowStyle string, ring bool) string {
	var sb strings.Builder
	for i := range n {
		bg := ""
		if i%3 == 0 {
			bg = "background:#eef;"
		}
		span := "tag"
		if ring {
			span = `<span style="border:1px solid red;padding:0 2px">tag</span>`
		}
		fmt.Fprintf(&sb, `<div class=r style="padding:2px 6px;%s%s">Row %d <b>bold</b> %s %d</div>`, rowStyle, bg, i, span, i)
	}
	return sb.String()
}

func scrollDoc(t *testing.T, p *onerender.Page, rng *rand.Rand, i int) {
	_, y := p.ScrollOffset(p.Tree().Root())
	y += float64(rng.Intn(150) - 40)
	if i%7 == 6 {
		y = float64(rng.Intn(30000))
	}
	p.SetScroll(0, max(y, 0))
}

func hoverRow(p *onerender.Page, rng *rand.Rand) {
	p.Pointer(onerender.PointerInput{Action: onerender.PointerMove, X: float64(10 + rng.Intn(300)), Y: float64(rng.Intn(280))})
}

var moveScenes = []moveScene{
	{name: "document", html: rowsBody(1500, "", ""), step: scrollDoc, minMoves: 10},
	{name: "document with fixed header", html: rowsBody(1500, "", `<div style="position:fixed;top:0;left:0;width:100%;height:24px;background:#333;color:#fff">header</div>`), step: scrollDoc, minMoves: 10},
	{name: "document and hover", html: rowsBody(1500, "", ""), step: func(t *testing.T, p *onerender.Page, rng *rand.Rand, i int) {
		scrollDoc(t, p, rng, i)
		hoverRow(p, rng)
	}, minMoves: 10},
	{name: "layered rows", html: `<style>.r:hover{background:#fda}</style><body style="margin:0"><div id=box style="height:200px;width:300px;overflow:auto">` + rowsWith(1500, "will-change:transform;", false) + `</div>`, step: func(t *testing.T, p *onerender.Page, rng *rand.Rand, i int) {
		box := nodeByID(t, p, "box")
		_, y := p.ScrollOffset(box)
		p.ScrollTo(box, 0, max(y+float64(rng.Intn(150)-40), 0))
	}, minMoves: 10},
}

// A frame that scrolls the document, or a scroller of layers, and changes
// other things in the same frame leaves a move, and copying the old pixels
// and drawing the residual damage gives the pixels of a full render.
func TestScrollMoveFramesEqualFullRender(t *testing.T) {
	const w, h = 400, 300
	for _, sc := range moveScenes {
		for _, dpr := range []float64{1, 2, 1.5} {
			t.Run(fmt.Sprintf("%s/%v", sc.name, dpr), func(t *testing.T) {
				p := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: onerender.NewRegisteredFonts(), DevicePixelRatio: dpr})
				loadForMove(t, p, sc.html)
				rng := rand.New(rand.NewSource(5))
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
				for i := range 30 {
					sc.step(t, p, rng, i)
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
						bx0, by0, bx1, by1 := 1<<30, 1<<30, -1, -1
						for yy := 0; yy < H; yy++ {
							for xx := 0; xx < W; xx++ {
								o := got.PixOffset(xx, yy)
								if !bytes.Equal(got.Pix[o:o+4], want.Pix[o:o+4]) {
									bx0, by0, bx1, by1 = min(bx0, xx), min(by0, yy), max(bx1, xx), max(by1, yy)
								}
							}
						}
						o := got.PixOffset(bx0, by0)
						t.Logf("differs in %d,%d-%d,%d got %v want %v old %v", bx0, by0, bx1, by1, got.Pix[o:o+4], want.Pix[o:o+4], old.Pix[old.PixOffset(bx0, by0+86):old.PixOffset(bx0, by0+86)+4])
						t.Fatalf("frame %d: moved frame differs from a full render (moves %v, residual %v, damage %v)", i, d.Moves(), d.Residual(), d.Rects())
					}
					prev, cur = cur, prev
					old = want
				}
				t.Logf("%d of 30 frames left a move", moves)
				if moves < sc.minMoves {
					t.Errorf("%d of 30 frames left a move, want at least %d", moves, sc.minMoves)
				}
			})
		}
	}
}

// Damage added after a scroll's comparison (a caret, a hover) keeps the move
// when the region asks for it, and the residual draws the added area whole.
func TestMoveSurvivesLaterDamage(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 400, Height: 300, Fonts: onerender.NewRegisteredFonts()})
	loadForMove(t, p, rowsBody(1500, "", ""))
	prev, cur := onerender.NewDisplayList(), onerender.NewDisplayList()
	if err := p.Paint(prev, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	p.SetScroll(0, 50)
	if err := p.Paint(cur, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	add := onerender.Rect{X: 100, Y: 100, W: 20, H: 20}
	for _, keep := range []bool{false, true} {
		var d onerender.DamageRegion
		d.KeepsMoveOverLaterDamage = keep
		onerender.ComputeDamage(prev, cur, &d)
		if len(d.Moves()) != 1 {
			t.Fatalf("no move to start with")
		}
		d.Add(add)
		if got := len(d.Moves()) == 1; got != keep {
			t.Errorf("keep=%v: move kept after Add = %v", keep, got)
		}
		if keep {
			found := false
			for _, r := range d.Residual() {
				if r.X <= add.X && r.Y <= add.Y && r.X+r.W >= add.X+add.W && r.Y+r.H >= add.Y+add.H {
					found = true
				}
			}
			if !found || len(d.AfterMove()) == 0 {
				t.Errorf("the added area is not drawn by the residual: %v (after move %v)", d.Residual(), d.AfterMove())
			}
		}
	}
}
