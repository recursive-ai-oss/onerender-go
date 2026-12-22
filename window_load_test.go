package onerender

import (
	"slices"
	"testing"
)

func windowLog(t *testing.T, p *Page, log *[]string) {
	p.AddEventListener(NodeWindow, EventLoad, func(e *Event) {
		if e.Target != NodeDocument {
			return
		}
		if e.Bubbles || e.Cancelable || !e.Trusted || !slices.Equal(e.Path, []NodeID{NodeWindow}) {
			t.Errorf("window load: bubbles %v, cancelable %v, trusted %v, path %v", e.Bubbles, e.Cancelable, e.Trusted, e.Path)
		}
		*log = append(*log, "window")
	}, ListenerOptions{})
}

func TestWindowLoad(t *testing.T) {
	h := &imageHost{late: map[string]bool{}}
	p, log := h.page(t, `<p>text</p><img id=a src="ok.png">`)
	windowLog(t, p, log)
	wantLog(t, "nothing waited for", p, log, "load a true 40x30", "window")
	wantLog(t, "once", p, log)

	for _, c := range []struct{ name, html, late string }{
		{"picture", `<img id=a src="hold.png">`, "hold.png"},
		{"hidden picture", `<img id=a style="display:none" src="hold.png">`, "hold.png"},
		{"image input", `<input type=image src="hold.png">`, "hold.png"},
		{"background", `<div style="height:9px;background-image:url(hold.png)"></div>`, "hold.png"},
		{"border image", `<div style="height:9px;border:3px solid;border-image:url(hold.png) 3"></div>`, "hold.png"},
		{"style sheet", `<link rel=stylesheet href="hold.css">x`, "hold.css"},
		{"web font", `<style>@font-face{font-family:f;src:url(hold.ttf)}</style><p style="font-family:f">x`, "hold.ttf"},
	} {
		h.late[c.late] = true
		p, log := h.page(t, c.html)
		windowLog(t, p, log)
		p.Frame()
		p.Frame()
		if slices.Contains(*log, "window") {
			t.Errorf("%s: loaded before %s answered", c.name, c.late)
		}
		h.release(p, c.late)
		p.Frame()
		if n := len(*log); n == 0 || (*log)[n-1] != "window" {
			t.Errorf("%s: got %q, want the window's load last", c.name, *log)
		}
	}

	// What is not waited for.
	for _, html := range []string{
		`<img loading=lazy src="hold.png">`,
		`<div style="display:none;background-image:url(hold.png)"></div>`,
	} {
		h.late["hold.png"] = true
		opts := h.options(t)
		// Only a page whose host runs scripts loads anything lazily.
		opts.Scripting = true
		p := NewPage(opts)
		if err := p.LoadDocument(parseHTML(t, html)); err != nil {
			t.Fatal(err)
		}
		log := &[]string{}
		windowLog(t, p, log)
		wantLog(t, html, p, log, "window")
	}

	// A source given up is no longer waited for; a removed picture still is.
	h.late["hold.png"], h.late["hold2.png"] = true, true
	p, log = h.page(t, `<img id=a src="hold.png"><img id=b src="hold.png">`)
	windowLog(t, p, log)
	wantLog(t, "two waiting", p, log)
	a, b := byID(t, p, "a"), byID(t, p, "b")
	p.Tree().SetAttr(a, "src", "hold2.png")
	p.Tree().Remove(b)
	h.release(p, "hold2.png")
	wantLog(t, "removed one still waits", p, log, "load a true 40x30")
	h.release(p, "hold.png")
	wantLog(t, "released", p, log, "load b true 40x30", "window")

	// A nested document's pictures hold the outer load back.
	h.late["hold.png"] = true
	p, log = h.page(t, `<iframe srcdoc="<img src=hold.png>"></iframe>`)
	windowLog(t, p, log)
	wantLog(t, "frame waits", p, log)
	h.release(p, "hold.png")
	wantLog(t, "frame done", p, log, "window")
}

func TestNoWindowLoad(t *testing.T) {
	o := (&imageHost{png: testPicture(t, 4, 4)}).options(t)
	o.NoWindowLoad = true
	p := NewPage(o)
	if err := p.LoadDocument(parseHTML(t, `<p>x`)); err != nil {
		t.Fatal(err)
	}
	log := &[]string{}
	windowLog(t, p, log)
	wantLog(t, "off", p, log)
}
