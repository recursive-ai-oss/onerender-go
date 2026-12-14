package onerender

import "testing"

func TestScrollingElement(t *testing.T) {
	cases := []struct {
		name, html, want string
	}{
		{"standards mode is the root", `<!doctype html><html><head></head><body><p>text</p></body></html>`, "html"},
		{"quirks mode is the body", `<html><head></head><body><p>text</p></body></html>`, "body"},
		{"quirks mode, body scrolls inside a hidden root", `<html><head><style>html{overflow:hidden}body{height:100px;overflow:scroll}</style></head><body><p>text</p></body></html>`, ""},
		{"quirks mode, body overflow without a scrolling root is the viewport's", `<html><head><style>body{overflow:scroll}</style></head><body><p>text</p></body></html>`, "body"},
		{"quirks mode, clip on the root counts as hidden", `<html><head><style>html{overflow:clip}body{overflow:auto}</style></head><body><p>text</p></body></html>`, ""},
		{"quirks mode, clip on the body does not scroll", `<html><head><style>html{overflow:hidden}body{overflow:clip}</style></head><body><p>text</p></body></html>`, "body"},
	}
	for _, c := range cases {
		p := newTestPage(t, c.html, 300, 200)
		got := ""
		if id := p.ScrollingElement(); id != NoNode {
			got = p.Tree().Tag(id)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
