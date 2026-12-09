package onerender

import (
	"strings"
	"testing"
)

// A block-level box that is positioned out of flow keeps the start edge of
// its container for its static position, even when text-align would move a
// line that held only collapsible white space beside it (CSS 2.2 section
// 10.6.4).
func TestAbsoluteBlockBesideWhiteSpaceIgnoresTextAlign(t *testing.T) {
	p := regressPage(t, `<div style="width:200px;text-align:center;position:relative"><div id=a style="position:absolute;width:20px;height:20px"></div> <div id=b style="position:absolute;top:30px;width:20px;height:20px"></div> </div>`, 400, 200)
	wantRect(t, p, "a", 0, 0, 20, 20)
	wantRect(t, p, "b", 0, 30, 20, 20)
}

// paintedSVGMarkup paints a page and returns the markup of every SVG item.
func paintedSVGMarkup(t *testing.T, body string) []string {
	t.Helper()
	p := newTestPage(t, "<!doctype html><body>"+body, 400, 300)
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []string
	for i, it := range l.Items() {
		if it.Kind == ItemSVG {
			out = append(out, l.SVGOf(i).Markup)
		}
	}
	return out
}

// A filter on an empty shape inside an svg draws nothing: the shape's
// rendering is disabled (SVG 2 section 11.4), so the filter region is not
// flooded as it is for an empty HTML box.
func TestFilterOnEmptySVGShapeDrawsNothing(t *testing.T) {
	m := paintedSVGMarkup(t, `<svg><defs><filter id=f filterUnits=userSpaceOnUse x=0 y=0 width=100 height=100><feFlood flood-color=red /></filter></defs><rect x=10 y=10 width=0 height=0 filter="url(#f)"/></svg>`)
	if len(m) != 1 {
		t.Fatalf("%d SVG items, want the drawing alone", len(m))
	}
}

// mix-blend-mode set on an svg child by a style attribute reaches the drawing
// (Compositing 1 section 3.2).
func TestSVGChildKeepsMixBlendMode(t *testing.T) {
	m := paintedSVGMarkup(t, `<svg width=100 height=100><rect width=50 height=50 fill=aqua /><rect width=50 height=50 fill=red style="mix-blend-mode:multiply"/></svg>`)
	if len(m) != 1 || !strings.Contains(m[0], "mix-blend-mode:multiply") {
		t.Fatalf("markup lost the blend mode: %v", m)
	}
}
