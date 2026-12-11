package onerender

import (
	"fmt"
	"math/rand"
	"testing"
)

const envPartsHTML = `<style>
body{margin:4px}
input{display:block;margin:2px}
@media (max-width:500px){input[type=date]{font-size:20px}}
@media (prefers-color-scheme:dark){body{background:#222;color:#eee}input[type=time]{width:200px}}
@media (forced-colors:active){input[type=color]{border:3px solid}}
</style>
<input id=c type=color value="#336699"><input id=d type=date value="2026-06-15"><input id=t type=time value="09:05">
<input id=l type=datetime-local><input id=m type=month><input id=w type=week><input id=r type=range><input id=f type=file>`

// A page whose viewport and media features change in place keeps working
// controls and equals a page made in the final environment, with the parts the
// controls generate (the colour swatch, the date and time fields) intact.
func TestControlPartsAcrossEnvironmentChanges(t *testing.T) {
	seeds := 40
	if testing.Short() {
		seeds = 8
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		doc := parseHTML(t, envPartsHTML)
		p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(t)})
		if err := p.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		p.Layout()
		w, h := 800.0, 600.0
		var m MediaFeatures
		for i := 0; i < 12; i++ {
			switch r.Intn(5) {
			case 0:
				w, h = float64(300+r.Intn(500)), float64(300+r.Intn(400))
				p.SetViewport(w, h)
			case 1:
				m.DarkScheme = !m.DarkScheme
				p.SetMedia(m)
			case 2:
				m.ForcedColors = !m.ForcedColors
				p.SetMedia(m)
			case 3:
				// the user works in a field between changes
				p.Focus(byID(t, p, []string{"d", "t", "l", "c"}[r.Intn(4)]), FocusOptions{})
			case 4:
				// the page is edited in place
				id := []string{"d", "t", "l", "c", "m"}[r.Intn(5)]
				style := fmt.Sprintf("width:%dpx;font-size:%dpx", 120+r.Intn(200), 12+r.Intn(12))
				ed := doc.Edit()
				if err := ed.SetAttribute(p.DOMNode(byID(t, p, id)), "style", style); err != nil {
					t.Fatal(err)
				}
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				doc = cs.New
			}
			if r.Intn(2) == 0 {
				p.Layout()
			}
		}
		p.Layout()

		fresh := NewPage(Options{Width: w, Height: h, Fonts: loadTestFonts(t), Media: &m})
		if err := fresh.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		fresh.Layout()
		focused := p.Focused()
		if focused != NoNode {
			fresh.Focus(byID(t, fresh, attrID(p, focused)), FocusOptions{})
		}
		fresh.Layout()
		for _, c := range []struct {
			what string
			dump func(*Page) string
		}{{"geometry", dumpGeometry}, {"display list", dumpList}} {
			if a, b := c.dump(p), c.dump(fresh); a != b {
				t.Fatalf("seed %d (%vx%v, %+v): %s differs from a fresh page\n%s", seed, w, h, m, c.what, firstDiff(a, b))
			}
		}
	}
}
