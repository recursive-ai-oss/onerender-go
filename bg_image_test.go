package onerender

import "testing"

// The layer types stay comparable: callers key maps by them and compare them
// with ==.
var (
	_ = map[BgImage]bool{}
	_ = map[BgLayer]bool{}
	_ = map[BorderImageSpec]bool{}
	_ = map[MaskLayerSpec]bool{}
)

// The filter() list of an image is held by pointer, so a restyle has to compare
// what it points to: a new list with other values repaints, and one parsed
// again with the same values does not.
func TestImageFilterRestyle(t *testing.T) {
	p := newTestPage(t, `<style>div{width:40px;height:40px;background:filter(linear-gradient(red,blue),opacity(0.5))}
	.same{background:filter(linear-gradient(red,blue),opacity(50%))}
	.other{background:filter(linear-gradient(red,blue),opacity(0.25))}</style><div id=d></div>`, 200, 200)
	el := p.DOMNode(byID(t, p, "d"))
	doc := p.doc
	amount := func() float64 {
		l := paintList(t, p)
		for i := 0; i < l.Len(); i++ {
			if l.Item(i).Kind == ItemPushFilter {
				return l.FilterOf(i)[0].A
			}
		}
		t.Fatal("no filter scope")
		return 0
	}
	if a := amount(); a != 0.5 {
		t.Fatalf("opacity %v, want 0.5", a)
	}
	for _, step := range []struct {
		class  string
		want   float64
		change bool
	}{{"same", 0.5, false}, {"other", 0.25, true}} {
		ed := doc.Edit()
		if err := ed.SetAttribute(el, "class", step.class); err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		c, err := p.Update(cs.New, cs)
		if err != nil {
			t.Fatal(err)
		}
		if (c != ChangeNone) != step.change {
			t.Errorf("class %s: change %v, want a change: %v", step.class, c, step.change)
		}
		if a := amount(); a != step.want {
			t.Errorf("class %s: opacity %v, want %v", step.class, a, step.want)
		}
		doc, el = cs.New, p.DOMNode(byID(t, p, "d"))
	}
}
