package onerender

import (
	"slices"
	"strings"
	"testing"
)

// foreignOrderItems paints the page and returns, in order, the glyph runs and
// the svg items with the ids of the shapes each of them draws.
func foreignOrderItems(t *testing.T, p *Page) []string {
	t.Helper()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []string
	for i, it := range l.Items() {
		switch it.Kind {
		case ItemSVG:
			m := l.SVGOf(i).Markup
			s := "svg"
			for _, id := range []string{"r1", "r2", "r3"} {
				if strings.Contains(m, `id="`+id+`"`) {
					s += " " + id
				}
			}
			out = append(out, s)
		case ItemGlyphRun:
			out = append(out, "text")
		}
	}
	return out
}

// The objects paint in the document order of the svg's shapes: a shape
// before an object is below it, a shape after it above it.
func TestForeignObjectPaintsInDocumentOrder(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><svg width=200 height=100 style="display:block"><rect id=r1 width=50 height=50 fill=red /><foreignObject x=10 y=10 width=40 height=20><div>hi</div></foreignObject><rect id=r2 x=20 width=50 height=50 fill=green /></svg>`, 400, 300)
	got := foreignOrderItems(t, p)
	want := []string{"svg r1", "text", "svg r2"}
	if !slices.Equal(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}
}

// The cut is made at the svg's own children: the shapes of a group that holds
// an object stay below it, and later children come after it. Definitions go
// with every piece.
func TestForeignObjectCutsAtTopLevelChildren(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><svg width=200 height=100 style="display:block"><defs><linearGradient id=g><stop offset=0 stop-color=red /></linearGradient></defs><rect id=r1 width=50 height=50 /><g><foreignObject x=10 y=10 width=40 height=20><div>one</div></foreignObject><rect id=r2 x=60 width=20 height=20 fill=url(#g) /></g><foreignObject x=10 y=40 width=40 height=20><div>two</div></foreignObject><rect id=r3 x=20 width=50 height=50 fill=url(#g) /></svg>`, 400, 300)
	got := foreignOrderItems(t, p)
	want := []string{"svg r1 r2", "text", "text", "svg r3"}
	if !slices.Equal(got, want) {
		t.Errorf("items = %q, want %q", got, want)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i, it := range l.Items() {
		if it.Kind == ItemSVG && !strings.Contains(l.SVGOf(i).Markup, `id="g"`) {
			t.Errorf("item %d lost the gradient definition", i)
		}
	}
}

// A shape after an object takes the pointer over it.
func TestForeignObjectShapeAfterTakesPointer(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><svg width=200 height=100 style="display:block"><rect id=r1 width=50 height=50 /><foreignObject x=10 y=10 width=40 height=20><div id=d>hi</div></foreignObject><rect id=r2 x=20 width=50 height=50 /></svg>`, 400, 300)
	for _, c := range []struct {
		x, y float64
		id   string
	}{{5, 5, "r1"}, {15, 15, "d"}, {60, 5, "r2"}, {25, 15, "r2"}} {
		res, ok := p.HitTest(c.x, c.y)
		if !ok || res.Element != byID(t, p, c.id) {
			t.Errorf("hit at %v,%v = %v, want #%s", c.x, c.y, res.Element, c.id)
		}
	}
}
