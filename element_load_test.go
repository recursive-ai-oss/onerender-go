package onerender

import (
	"slices"
	"testing"
)

// elementLog records the load and error events of the elements named by id and
// the window's load.
func elementLog(t *testing.T, p *Page, ids ...string) *[]string {
	t.Helper()
	log := &[]string{}
	for _, id := range ids {
		for _, typ := range []string{EventLoad, EventError} {
			p.AddEventListener(byID(t, p, id), typ, func(e *Event) { *log = append(*log, e.Type+" "+id) }, ListenerOptions{})
		}
	}
	windowLog(t, p, log)
	return log
}

func TestLinkLoad(t *testing.T) {
	h := &imageHost{late: map[string]bool{"ok-late.css": true}}
	p, _ := h.page(t, `<link id=late rel=stylesheet href=ok-late.css><link id=print rel="STYLESHEET" media=print href=ok-print.css>`+
		`<link id=alt rel="alternate stylesheet" title=t href=ok-alt.css><link id=gone rel=stylesheet href=gone.css>`+
		`<link id=off rel=stylesheet href=ok-off.css disabled><link id=icon rel=icon href=ok.ico>`+
		`<link id=less rel=stylesheet type=text/less href=ok.less>`)
	log := elementLog(t, p, "late", "print", "alt", "gone", "off", "icon", "less")
	p.Frame()
	if want := []string{"load print", "load alt", "error gone"}; !slices.Equal(*log, want) {
		t.Fatalf("before the sheet: %q, want %q", *log, want)
	}
	*log = nil
	h.release(p, "ok-late.css")
	p.Frame()
	if want := []string{"load late", "window"}; !slices.Equal(*log, want) {
		t.Fatalf("after it: %q, want %q", *log, want)
	}
	// Another address is another load; a link taken out loads nothing.
	*log = nil
	p.Tree().SetAttr(byID(t, p, "print"), "href", "ok-other.css")
	off := byID(t, p, "off")
	p.Tree().Remove(byID(t, p, "alt"))
	p.Tree().SetAttr(off, "href", "ok-off2.css")
	p.Frame()
	if want := []string{"load print"}; !slices.Equal(*log, want) {
		t.Errorf("after edits: %q, want %q", *log, want)
	}
}

// A sheet only the link itself asks for still holds the window's load back.
func TestLinkLoadDelaysWindow(t *testing.T) {
	h := &imageHost{late: map[string]bool{"ok-print.css": true}}
	p, _ := h.page(t, `<link id=print rel=stylesheet media=print href=ok-print.css>`)
	log := elementLog(t, p, "print")
	p.Frame()
	if len(*log) != 0 {
		t.Fatalf("before the sheet: %q", *log)
	}
	h.release(p, "ok-print.css")
	p.Frame()
	if want := []string{"load print", "window"}; !slices.Equal(*log, want) {
		t.Errorf("after it: %q, want %q", *log, want)
	}
}

func TestObjectAndEmbedLoad(t *testing.T) {
	h := &imageHost{late: map[string]bool{"ok-late.png": true}}
	p, _ := h.page(t, `<object id=o data=ok-late.png></object><embed id=e src=ok.png><object id=junk data=junk.png></object>`+
		`<object id=outer data=ok.png><object id=inner data=ok2.png></object></object><video id=v poster=ok.png></video>`)
	log := elementLog(t, p, "o", "e", "junk", "outer", "inner", "v")
	p.Frame()
	if want := []string{"load e", "load outer"}; !slices.Equal(*log, want) {
		t.Fatalf("before the picture: %q, want %q", *log, want)
	}
	*log = nil
	h.release(p, "ok-late.png")
	p.Frame()
	if want := []string{"load o", "window"}; !slices.Equal(*log, want) {
		t.Errorf("after it: %q, want %q", *log, want)
	}
}

// Where nothing is lazy, a lazy picture holds the window's load back.
func TestWindowLoadWaitsForLazyWithoutScripting(t *testing.T) {
	h := &imageHost{late: map[string]bool{"ok-late.png": true}}
	p, _ := h.page(t, `<img id=a loading=lazy src=ok-late.png>`)
	log := elementLog(t, p, "a")
	p.Frame()
	if len(*log) != 0 {
		t.Fatalf("before the picture: %q", *log)
	}
	h.release(p, "ok-late.png")
	p.Frame()
	if want := []string{"load a", "window"}; !slices.Equal(*log, want) {
		t.Errorf("after it: %q, want %q", *log, want)
	}
}

// A broken image button with both dimensions and no alternative text sits on
// its line by its bottom edge; otherwise by the baseline of its label.
func TestSizedImageButtonBaseline(t *testing.T) {
	h := &imageHost{}
	p, _ := h.page(t, `<body style="margin:0;font:16px/20px sans-serif">`+
		`<div>x<input id=a type=image width=30 height=12></div>`+
		`<div id=db>x<input id=b type=image width=100 height=50 src=gone.png alt=""></div>`+
		`<div id=dc>x<input id=c type=image width=100 height=50 alt=Go></div>`+
		`<div id=dd>x<input id=d type=image width=30></div>`)
	p.Frame()
	rect := func(id string) Rect {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		return r
	}
	if a := rect("a"); a.Y != 3 || a.H != 12 {
		t.Errorf("a: %+v", a)
	}
	if d, b := rect("db"), rect("b"); b.Y != d.Y || d.H != 55 {
		t.Errorf("b: %+v in %+v", b, d)
	}
	if d, c := rect("dc"), rect("c"); c.Y != d.Y+3 || d.H != 53 {
		t.Errorf("c: %+v in %+v", c, d)
	}
	if d, x := rect("dd"), rect("d"); x.Y != d.Y || d.H >= x.H+5 {
		t.Errorf("d: %+v in %+v", x, d)
	}
}

// A broken img with no alt attribute shows an icon; with an empty one, or
// with nothing to load, it takes no room.
func TestBrokenImageWithoutAlt(t *testing.T) {
	h := &imageHost{}
	p, _ := h.page(t, `<body style="margin:0;font:16px/20px sans-serif">`+
		`<img id=a src=gone.png><br><img id=b src=gone.png width=40><br><img id=c src=gone.png alt=""><br><img id=d src=""><br>`+
		`<img id=e srcset=gone.png><br><img id=f src=gone.png title=Name><br><img id=g src=gone.png style=display:block><br><img id=h width=40>`)
	p.Frame()
	size := func(id string) (float64, float64) {
		r, _ := p.BoundingClientRect(byID(t, p, id))
		return r.W, r.H
	}
	for _, c := range []struct {
		id   string
		w, h float64
	}{{"a", 16, 16}, {"b", 16, 16}, {"c", 0, 0}, {"d", 0, 0}, {"e", 0, 0}, {"g", 600, 16}, {"h", 40, 0}} {
		if w, h := size(c.id); w != c.w || h != c.h {
			t.Errorf("%s: %v by %v, want %v by %v", c.id, w, h, c.w, c.h)
		}
	}
	if w, h := size("f"); w <= 40 || h != 20 {
		t.Errorf("f: %v by %v, want the icon and the title on one line", w, h)
	}
	// An alt attribute that arrives takes the place of the title, and leaves
	// again.
	f := byID(t, p, "f")
	p.Tree().SetAttr(f, "alt", "")
	p.Frame()
	if w, h := size("f"); w != 0 || h != 0 {
		t.Errorf("f with an empty alt: %v by %v", w, h)
	}
	p.Tree().SetAttr(byID(t, p, "a"), "title", "Name")
	p.Frame()
	if w, _ := size("a"); w <= 40 {
		t.Errorf("a with a title: %v wide", w)
	}
}
