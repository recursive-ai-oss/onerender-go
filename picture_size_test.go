package onerender

import (
	"strings"
	"testing"
)

// The chosen source's width and height size the img, as in Chrome 156.
func TestPictureSourceDimensions(t *testing.T) {
	h := &imageHost{png: testPicture(t, 40, 20), late: map[string]bool{"hold.png": true}}
	pic := func(id, source, img string) string {
		return `<div><picture><source srcset=ok.png ` + source + `><img id=` + id + ` src=ok2.png ` + img + `></picture></div>`
	}
	p, _ := h.page(t, `<style>body{margin:0}</style>`+
		pic("both", "width=100 height=60", "")+pic("sw", "width=100", "height=70")+pic("sh", "height=70", "width=100")+
		pic("swonly", "width=100", "")+pic("shonly", "height=60", "")+pic("none", "", "width=50 height=50")+
		pic("pct", `width="50%"`, "height=30")+pic("override", "width=100 height=60", "width=30 height=30")+
		pic("css", "width=100 height=60", `style="width:200px;height:auto"`)+
		pic("cssh", "width=100 height=60", `style="height:30px;width:auto"`)+
		pic("ratio", "width=300 height=100", `style="max-width:150px;height:auto"`)+
		pic("other", `width=100 height=60 media="(max-width:1px)"`, "")+
		`<div><picture><source srcset=hold.png width=100 height=60><img id=pend src=ok.png></picture></div>`+
		`<div><picture><source id=s srcset=ok.png width=80 media="(min-width:500px)"><img id=live src=ok2.png width=7></picture></div>`)
	check := func(step, id string, w, h float64) {
		t.Helper()
		if r, _ := p.BoundingClientRect(byID(t, p, id)); r.W != w || r.H != h {
			t.Errorf("%s %s: %gx%g, want %gx%g", step, id, r.W, r.H, w, h)
		}
	}
	for _, c := range []struct {
		id   string
		w, h float64
	}{
		{"both", 100, 60}, {"sw", 100, 50}, {"sh", 140, 70}, {"swonly", 100, 50}, {"shonly", 120, 60}, {"none", 50, 50},
		{"pct", 300, 150}, {"override", 100, 60}, {"css", 200, 100}, {"cssh", 60, 30}, {"ratio", 150, 75},
		{"other", 40, 20}, {"pend", 100, 60}, {"live", 80, 40},
	} {
		check("load", c.id, c.w, c.h)
	}

	s := byID(t, p, "s")
	p.Tree().SetAttr(s, "width", "60")
	check("edited", "live", 60, 30)
	p.Tree().SetAttr(s, "height", "90")
	check("height added", "live", 60, 90)
	p.Resize(400, 400, 1)
	check("not chosen", "live", 7, 3.5)
	p.Resize(600, 400, 1)
	check("chosen again", "live", 60, 90)
	p.Tree().RemoveAttr(s, "width")
	p.Tree().RemoveAttr(s, "height")
	check("attributes gone", "live", 7, 3.5)
}

// Edits of a document end as loading the edited document does.
func TestPictureSourceDimensionsUpdate(t *testing.T) {
	h := &imageHost{png: testPicture(t, 40, 20)}
	page := func(sw, class string) string {
		return `<style>body{margin:0}.w{width:25px}.c{color:red}</style><picture><source srcset=ok.png ` + sw +
			` height=60><img id=a class="` + class + `" src=ok2.png></picture>`
	}
	p, _ := h.page(t, page("width=100", ""))
	p.Frame()
	for _, c := range []struct {
		sw, class string
		w         float64
	}{{"width=100", "c", 100}, {"width=70", "c", 70}, {"width=70", "w", 25}, {"width=70", "", 70}} {
		e := p.doc.Edit()
		source, _ := p.doc.SelectFirst("source")
		img, _ := p.doc.SelectFirst("img")
		if err := e.SetAttribute(source, "width", strings.TrimPrefix(c.sw, "width=")); err != nil {
			t.Fatal(err)
		}
		if err := e.SetAttribute(img, "class", c.class); err != nil {
			t.Fatal(err)
		}
		cs := e.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
		fresh, _ := h.page(t, page(c.sw, c.class))
		fresh.Frame()
		got, _ := p.BoundingClientRect(byID(t, p, "a"))
		want, _ := fresh.BoundingClientRect(byID(t, fresh, "a"))
		if got != want || got.W != c.w {
			t.Errorf("%s %q: updated %v, loaded %v, want width %g", c.sw, c.class, got, want, c.w)
		}
	}
}
