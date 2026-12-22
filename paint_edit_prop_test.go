package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// patchShape is a page the random edits run on. value says the text typed
// into the field can be replayed into a fresh page as the field's value.
type patchShape struct {
	name  string
	html  func(rows int, value string) string
	value bool
}

var patchShapes = []patchShape{
	{"outline only", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<section style="outline:3px solid #c33;margin:6px"><div style="outline:2px dashed #36c;outline-offset:3px"><textarea id=t style="width:260px;height:40px">` + v + `</textarea></div><p style="outline:1px solid green">after</p></section>` + editRows(rows)
	}, true},
	{"outline host", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<section style="outline:3px solid #c33;margin:6px"><div id=t contenteditable style="width:260px;outline:2px solid #36c"></div></section><p style="outline:2px solid #3a3">after</p>` + editRows(rows)
	}, false},
	{"textarea", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0"><style>.r:hover{background:#cde}</style>` + editRows(rows) + `<textarea id=t style="width:260px;height:90px">` + v + `</textarea><input id=f style="width:120px">` + editRows(rows)
	}, true},
	{"auto input", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<p>label <input id=t value="` + v + `"> after</p>` + editRows(rows)
	}, true},
	{"host", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<div id=t contenteditable style="width:260px;margin:5px 0;background:#eef"></div>` + editRows(rows)
	}, false},
	{"host in a scroller", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<div style="height:110px;width:300px;overflow:auto;border:2px solid #888"><div id=t contenteditable style="width:200px"></div>` + editRows(rows+4) + `</div>` + editRows(rows)
	}, false},
	{"host at the end of a scroller", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<div style="height:90px;width:300px;overflow:scroll;background:#fed"><p>top</p><div id=t contenteditable style="width:200px">x</div></div><p>after</p>` + editRows(rows)
	}, false},
	{"textarea in a scroller", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0"><div style="height:130px;width:300px;overflow:auto">` + editRows(rows) + `<textarea id=t style="width:200px;height:60px">` + v + `</textarea>` + editRows(rows) + `</div>` + editRows(rows)
	}, true},
	{"host in a scroller with classic bars", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<div style="height:110px;width:300px;overflow:auto;border:2px solid #888"><div id=t contenteditable style="width:200px"></div>` + editRows(rows+4) + `</div>` + editRows(rows)
	}, false},
	{"nested host", func(rows int, v string) string {
		return `<!doctype html><body style="margin:0">` + editRows(rows) + `<section style="padding:3px;border:1px solid"><div id=t contenteditable style="width:260px"><p>one</p></div><p>after</p></section>` + editRows(rows)
	}, false},
}

// Over random edits, pointer moves, and paints that come after one edit or
// several, the list a page keeps patching equals the list of a fresh paint,
// and for a field whose value can be replayed the geometry and the hit
// results equal those of a fresh page.
func TestPatchEqualsFreshRandom(t *testing.T) {
	shapes := patchShapes
	for _, sh := range patchShapes {
		sh := sh
		sh.name += " quirks"
		gen := sh.html
		sh.html = func(rows int, v string) string { return strings.TrimPrefix(gen(rows, v), "<!doctype html>") }
		shapes = append(shapes, sh)
	}
	seeds := 12
	if testing.Short() {
		seeds = 2
	}
	keys := []string{"a", "b", "c", " ", "Enter", "Backspace", "Backspace", "w"}
	// Seeds that once failed run in short mode too: a clip's pop kept the node
	// of an op that a later patch had replaced.
	pinned := map[string][]int64{"host at the end of a scroller": {3, 4, 5, 6, 11, 12}}
	for _, sh := range shapes {
		run := []int64{}
		for seed := int64(1); seed <= int64(seeds); seed++ {
			run = append(run, seed)
		}
		if testing.Short() {
			run = append(run, pinned[sh.name]...)
		}
		for _, seed := range run {
			t.Run(fmt.Sprintf("%s/%d", sh.name, seed), func(t *testing.T) {
				rnd := rand.New(rand.NewSource(seed))
				rows := 2 + rnd.Intn(4)
				dpr := [...]float64{1, 2, 1.5}[seed%3]
				p := dprPageBars(t, sh.html(rows, ""), dpr, strings.Contains(sh.name, "classic"))
				h := byID(t, p, "t")
				p.Focus(h, FocusOptions{FromKeyboard: true})
				p.Layout()
				kept := NewDisplayList()
				if err := p.Paint(kept, PaintOptions{}); err != nil {
					t.Fatal(err)
				}
				patched := 0
				field := rand.New(rand.NewSource(seed + 100))
				for step := 0; step < 40; step++ {
					switch r := rnd.Intn(10); {
					case r < 7:
						key := keys[rnd.Intn(len(keys))]
						p.KeyDown(KeyInput{Key: key})
					default:
						p.Pointer(PointerInput{Action: PointerMove, X: float64(rnd.Intn(500)), Y: float64(rnd.Intn(360))})
					}
					if sh.value {
						// A field's caret moves, its selection changes and it
						// blinks, from a source of its own.
						caretStep(p, h, field)
					}
					if rnd.Intn(4) == 0 {
						continue // paint after the next edit too
					}
					p.Layout()
					if patchedPaint(t, p, kept) {
						patched++
					}
					what := fmt.Sprintf("step %d", step)
					samePaint(t, p, kept, what)
					if sh.value {
						fresh := dprPage(t, sh.html(rows, ""), dpr)
						fh := byID(t, fresh, "t")
						fresh.Focus(fh, FocusOptions{FromKeyboard: true})
						val := p.control(h).value
						fresh.SetValue(fh, val)
						c := p.control(h)
						fresh.SetSelectionRange(fh, min(c.selA, c.selF), max(c.selA, c.selF), c.selF < c.selA)
						fresh.ScrollTo(fh, ox(p, h), oy(p, h))
						fresh.Layout()
						if a, b := dumpGeometry(p), dumpGeometry(fresh); a != b {
							t.Fatalf("%s: geometry differs from a fresh page\n%s", what, firstDiff(a, b))
						}
						if a, b := hitSignature(p, 500, 360), hitSignature(fresh, 500, 360); a != b {
							t.Fatalf("%s: hit results differ from a fresh page\n%s", what, firstDiff(a, b))
						}
					}
				}
				t.Logf("%d patched", patched)
			})
		}
	}
}

func ox(p *Page, n NodeID) float64 { x, _ := p.ScrollOffset(n); return x }
func oy(p *Page, n NodeID) float64 { _, y := p.ScrollOffset(n); return y }

// caretStep sometimes moves the caret of the field h, selects a range of it,
// or lets the caret blink.
func caretStep(p *Page, h NodeID, rnd *rand.Rand) {
	n := utf16Len(p.control(h).value)
	switch rnd.Intn(8) {
	case 0:
		at := rnd.Intn(n + 1)
		p.SetSelectionRange(h, at, at, false)
	case 1:
		p.SetSelectionRange(h, rnd.Intn(n+1), n, false)
	case 2:
		p.KeyDown(KeyInput{Key: []string{"ArrowLeft", "ArrowRight", "ArrowUp", "Home"}[rnd.Intn(4)]})
	case 3:
		p.Advance(float64(200 + rnd.Intn(600)))
	}
}

// dprPage is a page of 500 by 360 px at a device pixel ratio.
func dprPage(tb testing.TB, src string, dpr float64) *Page {
	return dprPageBars(tb, src, dpr, false)
}

// dprPageBars is dprPage with classic scroll bars when asked.
func dprPageBars(tb testing.TB, src string, dpr float64, classic bool) *Page {
	tb.Helper()
	o := Options{Width: 500, Height: 360, DevicePixelRatio: dpr, Fonts: loadTestFonts(tb)}
	if classic {
		o.Scrollbars = ScrollbarsClassic
	}
	p := NewPage(o)
	if err := p.LoadDocument(parseHTML(tb, src)); err != nil {
		tb.Fatal(err)
	}
	p.Layout()
	return p
}
