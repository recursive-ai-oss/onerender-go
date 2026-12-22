package raster_test

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

func moveDoc(style string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<body style="margin:0;background:#fff"><div id=box style="height:200px;width:300px;overflow:auto;%s"><ul style="margin:0;padding:0 0 0 20px">`, style)
	for i := range 1500 {
		bg := ""
		if i%3 == 0 {
			bg = "background:#eef;"
		}
		fmt.Fprintf(&sb, `<li style="padding:2px;%s">Row %d <b>bold</b> <span style="border:1px solid red;padding:0 2px">tag %d</span></li>`, bg, i, i)
	}
	sb.WriteString(`</ul></div><p>after the box</p>`)
	return sb.String()
}

// A scroll of one container leaves a move; drawing it by copying the old
// pixels and drawing only the rest of the damage gives the pixels of a full
// render, at every scale and for a plain, a bordered and a rounded scroller.
func TestScrollDamageMoveEqualsFullRender(t *testing.T) {
	const w, h = 400, 300
	styles := map[string]string{
		"plain":    "",
		"border":   "border:3px solid #369;",
		"padded":   "padding:5px;background:#fed;",
		"rounded":  "border-radius:12px;border:2px solid #333;",
		"nobar":    "scrollbar-width:none;",
		"overlay":  "overflow:hidden;",
		"bgbottom": "background:linear-gradient(#fff,#ccf);",
	}
	for name, st := range styles {
		for _, dpr := range []float64{1, 2, 1.5} {
			t.Run(fmt.Sprintf("%s/%v", name, dpr), func(t *testing.T) {
				p := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: onerender.NewRegisteredFonts(), DevicePixelRatio: dpr})
				doc := moveDoc(st)
				loadForMove(t, p, doc)
				box := nodeByID(t, p, "box")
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
				moves, y := 0, 0.0
				for i := range 30 {
					y += float64(rng.Intn(150) - 40)
					if i%7 == 6 {
						y = float64(rng.Intn(30000))
					}
					y = math.Max(y, 0)
					p.ScrollTo(box, 0, y)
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
					if mv, found := d.Move(); found {
						if src, dx, dy, ok := mv.ToDevicePixels(dpr); ok {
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
						for yy := by0 - 1; yy <= by0+1; yy++ {
							o := got.PixOffset(bx0, yy)
							t.Logf("y=%d got %v want %v old(+42) %v", yy, got.Pix[o:o+4], want.Pix[o:o+4], old.Pix[old.PixOffset(bx0, yy+42):old.PixOffset(bx0, yy+42)+4])
						}
						for i := 0; i < cur.Len(); i++ {
							if it := cur.Item(i); it.Root.Y <= float64(by0)+3 && it.Root.Y+it.Root.H >= float64(by0)-3 && it.Root.X <= float64(bx1) && it.Root.X+it.Root.W >= float64(bx0) {
								t.Logf("item %v root %v local %v", it.Kind, it.Root, it.Local)
							}
						}
						t.Logf("differs in %d,%d-%d,%d; moves %v residual %v damage %v", bx0, by0, bx1, by1, moveText(&d), d.Residual(), d.Rects())
						t.Fatalf("step %d (scrollTop %v): moved frame differs from a full render", i, y)
					}
					prev, cur = cur, prev
					old = want
				}
				if name == "plain" && dpr == 1 && moves == 0 {
					t.Fatal("no scroll left a move")
				}
				t.Logf("%s: %d of 30 scrolls left a move", t.Name(), moves)
			})
		}
	}
}

func loadForMove(t testing.TB, p *onerender.Page, src string) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
}

func applyMove(dst, old *image.NRGBA, src image.Rectangle, dx, dy int) {
	for y := src.Min.Y; y < src.Max.Y; y++ {
		for x := src.Min.X; x < src.Max.X; x++ {
			copy(dst.Pix[dst.PixOffset(x+dx, y+dy):dst.PixOffset(x+dx, y+dy)+4], old.Pix[old.PixOffset(x, y):old.PixOffset(x, y)+4])
		}
	}
}

func redraw(t testing.TB, dst *image.NRGBA, l *onerender.DisplayList, r onerender.Rect, dpr float64, ro raster.Options) {
	t.Helper()
	var d onerender.DamageRegion
	d.Add(r)
	rect := d.Rectangle(dpr).Intersect(dst.Rect)
	if rect.Empty() {
		return
	}
	if err := raster.DrawRegion(dst, rect, l, ro); err != nil {
		t.Fatal(err)
	}
}

func redrawAll(t testing.TB, dst *image.NRGBA, l *onerender.DisplayList, d *onerender.DamageRegion, dpr float64, ro raster.Options) {
	t.Helper()
	for _, r := range d.Rects() {
		redraw(t, dst, l, r, dpr, ro)
	}
}

// moveText describes the move of d for a failure message.
func moveText(d *onerender.DamageRegion) string {
	m, ok := d.Move()
	if !ok {
		return "none"
	}
	return fmt.Sprint(m)
}
