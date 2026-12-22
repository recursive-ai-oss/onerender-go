package onerender

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneimage"
)

func testPicture(tb testing.TB, w, h int) []byte {
	tb.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 7), uint8(y * 5), 200, 255})
		}
	}
	var b bytes.Buffer
	if err := oneimage.EncodePNG(&b, img, nil); err != nil {
		tb.Fatal(err)
	}
	return b.Bytes()
}

// lateHost serves its files, saying "not yet" for the addresses in late.
type lateHost struct {
	files map[string][]byte
	late  map[string]bool
}

func (h *lateHost) options(tb testing.TB) Options {
	return Options{
		Width: 600, Height: 800, Fonts: loadTestFonts(tb), BaseURL: "host://app/",
		Resources: func(u string) ([]byte, bool) {
			if h.late[u] {
				return nil, false
			}
			d, ok := h.files[u]
			return d, ok
		},
		Pending: func(u string) bool { return h.late[u] },
	}
}

const lateDocument = `<!DOCTYPE html><link rel=stylesheet href="s.css">
<style>@font-face{font-family:late;src:url(f.ttf)} .f{font-family:late, sans-serif}
#gen::before{content:url(g.png)} ul{list-style-image:url(li.png)} #bg{background:url(bg.png) no-repeat;width:90px;height:40px}
#shape{float:left;width:60px;height:60px;shape-outside:url(sh.png)}</style>
<p class=f>text in a late face <img id=a src=a.png> and <img src=a.png width=50> more</p>
<div>[<img src=b.png alt="second picture">][<img src=gone.png alt="never there">][<img src=junk.png width=20 height=10>]</div>
<div style="display:flex"><img src=c.png><img src=c.png style="width:50%;height:auto" width=80 height=40>x</div>
<p><picture><source srcset="p.png 2x, p1.png 1x"><img src=a.png></picture> <object data=o.png>fallback words</object> <input type=image src=i.png alt=go></p>
<div id=gen class=sheet>generated</div><ul><li>one</li></ul><div id=bg></div>
<div><div id=shape></div>words that wrap around the shape and go on for long enough to need a second line or a third one here</div>`

func lateFiles(tb testing.TB) map[string][]byte {
	font, err := os.ReadFile("defaultfonts/LiberationMono-Regular.ttf")
	if err != nil {
		tb.Fatal(err)
	}
	f := map[string][]byte{
		"s.css": []byte(`@import "t.css"; .sheet{color:red;margin-left:11px} .sheet::after{content:" after"} p{transition:all 1s}`),
		"t.css": []byte(`ul{padding-left:60px} body{margin:4px;background:url(body.png)}`),
		"f.ttf": font, "junk.png": []byte("not a picture"),
	}
	for i, n := range []string{"a", "b", "c", "p", "p1", "o", "i", "g", "li", "bg", "sh", "body"} {
		f[n+".png"] = testPicture(tb, 20+4*i, 12+2*i)
	}
	return f
}

func lateNames(tb testing.TB) []string {
	var names []string
	for n := range lateFiles(tb) {
		names = append(names, "host://app/"+n)
	}
	names = append(names, "host://app/gone.png")
	slices.Sort(names)
	return names
}

func lateState(p *Page) string {
	p.Layout()
	var diags []string
	for _, d := range p.DiagnosticReport().Entries {
		diags = append(diags, d.Message)
	}
	slices.Sort(diags)
	return dumpGeometry(p) + dumpList(p) + strings.Join(diags, "\n")
}

// checkLate loads the document with the chosen addresses pending, delivers
// them in the order given by next, and compares with a page that had every
// answer at once.
func checkLate(t *testing.T, names []string, next func(int) int) {
	t.Helper()
	files := map[string][]byte{}
	for n, d := range lateFiles(t) {
		files["host://app/"+n] = d
	}
	fresh := NewPage((&lateHost{files: files}).options(t))
	if err := fresh.LoadDocument(parseHTML(t, lateDocument)); err != nil {
		t.Fatal(err)
	}
	want := lateState(fresh)

	h := &lateHost{files: files, late: map[string]bool{}}
	var waiting []string
	for _, n := range names {
		if next(3) > 0 {
			h.late[n] = true
			waiting = append(waiting, n)
		}
	}
	p := NewPage(h.options(t))
	if err := p.LoadDocument(parseHTML(t, lateDocument)); err != nil {
		t.Fatal(err)
	}
	l := NewDisplayList()
	for len(h.late) > 0 {
		if next(2) == 0 {
			p.Layout()
			if err := p.Paint(l, PaintOptions{}); err != nil {
				t.Fatal(err)
			}
			p.Frame()
		}
		n := waiting[next(len(waiting))]
		if !h.late[n] {
			continue
		}
		delete(h.late, n)
		p.ResourceArrived(n)
		if next(4) == 0 {
			p.ResourceArrived(n) // a second answer is ignored
			p.ResourceArrived("never-asked.png")
		}
	}
	if got := lateState(p); got != want {
		t.Fatalf("late page differs from the one with everything at once (waited %v)\n%s", waiting, firstDifference(want, got))
	}
}

func firstDifference(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return "want " + x[i] + "\n got " + y[i]
		}
	}
	return "lengths differ"
}

func TestLateResourcesEqualFresh(t *testing.T) {
	names := lateNames(t)
	for _, n := range names {
		t.Run(n[strings.LastIndexByte(n, '/')+1:], func(t *testing.T) {
			// only this one is late
			i := 0
			checkLate(t, names, func(k int) int {
				if k == 3 {
					i++
					if names[i-1] == n {
						return 1
					}
					return 0
				}
				return 0
			})
		})
	}
	seeds := 200
	if testing.Short() {
		seeds = 20
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(int64(seed)))
		checkLate(t, names, r.Intn)
		if t.Failed() {
			t.Fatalf("seed %d", seed)
		}
	}
}

func FuzzLateResources(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 1, 3, 0, 2})
	f.Add([]byte{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2})
	names := lateNames(f)
	f.Fuzz(func(t *testing.T, script []byte) {
		at := 0
		r := rand.New(rand.NewSource(int64(len(script))))
		checkLate(t, names, func(k int) int {
			if at < len(script) {
				at++
				return int(script[at-1]) % k
			}
			return r.Intn(k)
		})
	})
}

func TestPendingLimit(t *testing.T) {
	o := Options{Width: 100, Height: 100, Fonts: loadTestFonts(t), Pending: func(string) bool { return true }}
	o.Limits.MaxPendingResources = 3
	p := NewPage(o)
	if err := p.LoadDocument(parseHTML(t, `<img src=1><img src=2><img src=3><img src=4><img src=5>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if len(p.pending) != 3 {
		t.Fatalf("%d addresses wait", len(p.pending))
	}
	if got := p.ResourceArrived(""); got == ChangeNone {
		t.Fatal("no change")
	}
	if len(p.pending) > 3 {
		t.Fatalf("%d addresses wait", len(p.pending))
	}
}
