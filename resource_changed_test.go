package onerender

import (
	"maps"
	"strings"
	"testing"
)

// A page told that an address answers with something else looks like a page
// that had the new answer from the start: a picture replaced, one that was
// missing and is there now, and a style sheet.
func TestResourceChangedEqualsFresh(t *testing.T) {
	old := map[string][]byte{}
	for n, d := range lateFiles(t) {
		old["host://app/"+n] = d
	}
	next := map[string][]byte{}
	maps.Copy(next, old)
	for i, n := range []string{"a", "b", "p", "p1", "o", "i", "g", "li", "bg", "sh", "body", "gone"} {
		next["host://app/"+n+".png"] = testPicture(t, 31+3*i, 17+i)
	}
	next["host://app/t.css"] = []byte(`ul{padding-left:20px} body{margin:9px;background:url(body.png)}`)
	delete(next, "host://app/c.png")

	load := func(files map[string][]byte) *Page {
		p := NewPage((&lateHost{files: files}).options(t))
		if err := p.LoadDocument(parseHTML(t, lateDocument)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	want := stateAfterChange(load(next))
	for _, name := range append(lateNames(t), "host://app/nothing.png") {
		t.Run(name[len("host://app/"):], func(t *testing.T) {
			files := maps.Clone(old)
			p := load(files)
			lateState(p)
			one := maps.Clone(old)
			if d, ok := next[name]; ok {
				one[name], files[name] = d, d
			} else {
				delete(one, name)
				delete(files, name)
			}
			p.ResourceChanged(name)
			fresh := load(one)
			if got, w := stateAfterChange(p), stateAfterChange(fresh); got != w {
				t.Errorf("differs from a fresh page: %s", firstDifference(got, w))
			}
		})
	}
	files := maps.Clone(old)
	p := load(files)
	lateState(p)
	clear(files)
	maps.Copy(files, next)
	for _, name := range append(lateNames(t), "host://app/gone.png") {
		p.ResourceChanged(name)
	}
	if got := stateAfterChange(p); got != want {
		t.Errorf("all changed: differs from a fresh page: %s", firstDifference(got, want))
	}
}

// A picture the host draws itself is asked for again too.
func TestResourceChangedAsksImageSourceAgain(t *testing.T) {
	width := 30
	p := NewPage(Options{Width: 200, Height: 100, ImageSource: func(u string) (ImageInfo, bool) {
		return ImageInfo{Width: float64(width), Height: 10, Handle: uint64(width)}, u == "a.png"
	}})
	if err := p.LoadDocument(parseHTML(t, `<!DOCTYPE html><img id=i src=a.png>`)); err != nil {
		t.Fatal(err)
	}
	img := byID(t, p, "i")
	p.Layout()
	if r, _ := p.BoundingClientRect(img); r.W != 30 {
		t.Fatalf("width %v", r.W)
	}
	width = 50
	p.ResourceChanged("a.png")
	p.Layout()
	if r, _ := p.BoundingClientRect(img); r.W != 50 {
		t.Errorf("width %v after the change, want 50", r.W)
	}
}

// stateAfterChange is lateState without the report of the picture that was
// missing before it changed: the diagnostic list is a record of what happened.
func stateAfterChange(p *Page) string {
	s := lateState(p)
	for _, was := range []string{"\nresource not supplied: gone.png", "resource not supplied: gone.png\n"} {
		s = strings.Replace(s, was, "", 1)
	}
	return s
}
