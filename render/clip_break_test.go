package render_test

import (
	"fmt"
	"image"
	"math/rand/v2"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

// breakCase is a document with a box that clips what it holds, inside some
// container that a page or column break may cut.
type breakCase struct {
	name                                    string
	box, content, outer, mode, height, lead int
}

var clipBoxes = []string{
	"overflow:hidden",
	"overflow:auto",
	"overflow:scroll",
	"overflow:clip",
	"contain:paint",
	"contain:strict;height:H",
	"overflow:hidden;border:6px solid #00f;padding:9px",
	"overflow:hidden;border-radius:12px",
	"overflow:hidden;box-decoration-break:clone;border:5px solid #00f;padding:7px",
	"overflow:clip;box-decoration-break:clone;border:5px solid #00f",
	"overflow:hidden;position:relative",
	"overflow:auto;position:relative;border:4px solid #00f",
	"contain:paint;border:4px solid #00f",
	"overflow:hidden;contain:paint",
	"overflow:clip;border:4px solid #00f;overflow-clip-margin:content-box",
	"overflow:hidden;border:4px solid #00f;padding:8px;overflow-clip-margin:content-box",
	"overflow:hidden;display:flex;flex-direction:column",
	"overflow:hidden;display:grid",
	"overflow:hidden;display:flow-root;transform:translateZ(0)",
	"clip-path:inset(0)",
	"overflow:hidden;clip-path:inset(0)",
	"overflow-y:clip",
	"overflow:hidden;writing-mode:vertical-rl",
	"overflow:hidden;position:absolute;left:0;width:100%",
	"overflow:hidden;float:left;width:90%",
	"overflow:hidden;break-inside:avoid",
	"overflow:hidden;contain:size layout",
	"overflow:hidden;display:table-cell",
	"display:block;position:relative;overflow:hidden;contain:paint;isolation:isolate",
	"overflow:hidden;display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:9",
}

var clipContents = []string{
	// One block taller than the box.
	`<div style="height:10px"><div style="background:#f00;height:900px"></div></div>`,
	// Several blocks, which the breaks fall between.
	strings.Repeat(`<div style="background:#f00;height:47px"></div>`, 14),
	// Lines of glyphs.
	`<div style="color:#f00;font:20px/23px monospace;width:40px">` + strings.Repeat("MMM ", 40) + `</div>`,
	// Effects that reach far past a small box.
	`<div style="height:30px"></div><div style="outline:900px solid #f00;height:5px"></div>`,
	`<div style="height:30px"></div><div style="box-shadow:0 0 0 900px #f00;height:5px"></div>`,
	`<div style="position:absolute;left:0;top:20px;width:90%;height:800px;background:#f00"></div>`,
	`<div style="position:absolute;left:0;top:220px;width:90%;height:60px;background:#f00"></div>`,
	`<div style="position:fixed;left:30px;top:20px;width:40px;height:800px;background:#f00"></div>`,
	`<div style="position:relative;top:40px;background:#f00;height:700px"></div>`,
	`<div style="float:left;width:50%"><div style="background:#f00;height:600px"></div></div>`,
	`<table style="border-spacing:0;width:100%">` + strings.Repeat(`<tr><td style="background:#f00;height:40px;padding:0"></td></tr>`, 12) + `</table>`,
	`<div style="display:flex"><div style="width:50px"><div style="background:#f00;height:600px"></div></div></div>`,
	`<div style="columns:2"><div style="background:#f00;height:900px"></div></div>`,
	// A second clipping box inside the first.
	`<div style="overflow:hidden;height:280px;margin:3px"><div style="background:#f00;height:700px"></div></div>`,
	`<div style="height:20px"></div><div style="overflow:hidden;height:40px"><div style="background:#f00;height:700px"></div></div>`,
	`<div style="transform:translateY(30px);background:#f00;height:700px"></div>`,
	`<div style="margin-top:-60px;background:#f00;height:700px"></div>`,
	`<div style="break-inside:avoid;background:#f00;height:400px"></div>`,
	`<div style="height:5px;overflow:visible"><div style="height:250px"></div><div style="background:#f00;height:400px"></div></div>`,
	`<div style="height:30px"></div><div style="break-before:page;break-before:column;background:#f00;height:400px"></div>`,
}

// The containers around the box; %s is the box.
var clipOuters = []string{
	`%s`,
	`<div style="columns:2;column-gap:20px">%s</div>`,
	`<div style="columns:3;column-fill:auto;height:170px">%s</div>`,
	`<div style="columns:2;height:300px">%s</div>`,
	`<div style="display:flex;flex-wrap:wrap">%s</div>`,
	`<div style="display:flex;flex-direction:column">%s</div>`,
	`<div style="display:grid">%s</div>`,
	`<table style="border-spacing:0;width:100%%"><tr><td style="padding:0">%s</td></tr></table>`,
	`<div style="float:left;width:100%%">%s</div>`,
	`<div style="position:absolute;left:0;width:100%%">%s</div>`,
	`<div style="position:relative;top:13px">%s</div>`,
	`<div style="overflow:hidden"><div style="border:3px solid #00f">%s</div></div>`,
}

var clipModes = []string{"", "direction:rtl", "writing-mode:vertical-rl", "writing-mode:vertical-lr"}

const clipPageW, clipPageH = 240, 200

func (c breakCase) html(hidden bool) string {
	vertical := c.mode >= 2
	box := strings.ReplaceAll(clipBoxes[c.box], "H", fmt.Sprintf("%dpx", c.height))
	size := "height"
	if vertical {
		size = "width"
	}
	content := clipContents[c.content]
	if vertical {
		content = strings.NewReplacer("height:", "width:", "width:", "height:", "top:", "right:", "left:", "top:", "margin-top", "margin-right", "translateY", "translateX").Replace(content)
		box = strings.ReplaceAll(box, "height:", "width:")
	}
	vis := ""
	if hidden {
		vis = `<style>.c,.c *{visibility:hidden}</style>`
	}
	b := fmt.Sprintf(`<div style="%s:%dpx;background:#0f0;background-clip:padding-box;%s"><div class=c>%s</div></div>`, size, c.height, box, content)
	lead := fmt.Sprintf(`<div style="%s:%dpx"></div>`, size, c.lead)
	return `<!doctype html><style>body{margin:0}</style>` + vis + `<html style="` + clipModes[c.mode] + `"><body>` +
		lead + fmt.Sprintf(clipOuters[c.outer], b) + `<div style="` + size + `:20px"></div>`
}

func (c breakCase) render(paged, hidden bool) ([]*image.NRGBA, error) {
	css := "@page{size:240px 200px;margin:0}"
	if paged {
		return render.Pages(c.html(hidden), css, render.Options{}, onerender.PagedOptions{Width: clipPageW, Height: clipPageH})
	}
	im, err := render.HTML(c.html(hidden), "", render.Options{Width: 700, Height: 900})
	return []*image.NRGBA{im}, err
}

// contains reports whether the box is the containing block of the case's
// absolutely positioned or fixed content; other boxes rightly do not clip it.
func (c breakCase) contains() bool {
	box, content := clipBoxes[c.box], clipContents[c.content]
	fixed := strings.Contains(box, "contain:") || strings.Contains(box, "transform:") || strings.Contains(box, "clip-path:")
	if box == "overflow-y:clip" && (c.mode >= 2 || strings.Contains(content, "outline:") || strings.Contains(content, "box-shadow:")) {
		// Effects reach past the sides too, which this box does not clip,
		// and in a vertical mode it clips the wrong axis for the breaks.
		return false
	}
	switch {
	case strings.Contains(content, "position:fixed"):
		return fixed
	case strings.Contains(content, "position:absolute"):
		return fixed || strings.Contains(box, "position:relative") || strings.Contains(box, "position:absolute")
	}
	return true
}

// outside counts the red pixels that lie where the box paints no padding box:
// the second render hides what the box holds, so its green pixels are the
// padding boxes of the box's pieces, page by page.
func (c breakCase) outside(t testing.TB, paged bool) (n int, at string) {
	with, err := c.render(paged, false)
	if err != nil {
		t.Fatalf("%s: %v\n%s", c.name, err, c.html(false))
	}
	without, err := c.render(paged, true)
	if err != nil {
		t.Fatalf("%s: %v", c.name, err)
	}
	if len(with) > len(without) {
		// Content may not add pages of its own past the box's last one.
		for p := len(without); p < len(with); p++ {
			if red := countRed(with[p]); red > 0 {
				n += red
				at = fmt.Sprintf("extra page %d", p)
			}
		}
	}
	margin := 0
	for p := range min(len(with), len(without)) {
		a, b := with[p], without[p]
		r := a.Bounds()
		for y := r.Min.Y + margin; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				q := a.NRGBAAt(x, y)
				if !(q.R > 200 && q.G < 60 && q.B < 60) {
					continue
				}
				if greenNear(b, x, y, c.slack()) {
					continue
				}
				if n == 0 {
					at = fmt.Sprintf("page %d at %d,%d", p, x, y)
				}
				n++
			}
		}
	}
	return n, at
}

// slack is how far a red pixel may lie from the green: a pixel on a curved
// edge, where the two anti-aliased coverages differ.
func (c breakCase) slack() int {
	if strings.Contains(clipBoxes[c.box], "border-radius") {
		return 1
	}
	return 0
}

func greenNear(im *image.NRGBA, x, y, d int) bool {
	for j := y - d; j <= y+d; j++ {
		for i := x - d; i <= x+d; i++ {
			if g := im.NRGBAAt(i, j); int(g.G) > int(g.R)+10 {
				return true
			}
		}
	}
	return false
}

func countRed(im *image.NRGBA) int {
	n := 0
	for i := 0; i+3 < len(im.Pix); i += 4 {
		if im.Pix[i] > 200 && im.Pix[i+1] < 60 && im.Pix[i+2] < 60 {
			n++
		}
	}
	return n
}

// clipSeed is the property test's seed, ONERENDER_CLIP_SEED when set.
func clipSeed() uint64 {
	if n, err := strconv.ParseUint(os.Getenv("ONERENDER_CLIP_SEED"), 10, 64); err == nil {
		return n
	}
	return 2
}

// clipCases is how many random documents the property test renders: a sample
// by default, more with ONERENDER_CLIP_CASES set.
func clipCases() int {
	if n, err := strconv.Atoi(os.Getenv("ONERENDER_CLIP_CASES")); err == nil && n > 0 {
		return n
	}
	return 150
}

func TestClippedBoxAcrossBreaksProperty(t *testing.T) {
	if testing.Short() {
		t.Skip("long")
	}
	rng := rand.New(rand.NewPCG(1, clipSeed()))
	fails := map[string][]string{}
	total := 0
	for i := range clipCases() {
		c := breakCase{box: rng.IntN(len(clipBoxes)), content: rng.IntN(len(clipContents)), outer: rng.IntN(len(clipOuters)),
			height: []int{60, 100, 150, 250, 300, 420, 700}[rng.IntN(7)], lead: []int{0, 20, 150, 199, 200, 330}[rng.IntN(6)]}
		if i%4 == 0 {
			c.mode = rng.IntN(len(clipModes))
		}
		paged := rng.IntN(5) != 0
		c.name = fmt.Sprintf("case %d %+v paged=%v", i, c, paged)
		if !c.contains() {
			continue
		}
		if n, at := c.outside(t, paged); n > 0 {
			total++
			fails[fmt.Sprintf("box %02d content %02d", c.box, c.content)] = append(fails[fmt.Sprintf("box %02d content %02d", c.box, c.content)],
				fmt.Sprintf("outer=%d mode=%d h=%d lead=%d paged=%v n=%d %s", c.outer, c.mode, c.height, c.lead, paged, n, at))
		}
	}
	keys := make([]string, 0, len(fails))
	for k := range fails {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Errorf("%s: %d, e.g. %s", k, len(fails[k]), fails[k][0])
	}
	t.Logf("failing cases: %d", total)
}
