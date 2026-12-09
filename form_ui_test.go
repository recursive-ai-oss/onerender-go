package onerender

import "testing"

func styleOf(t *testing.T, p *Page, id string) *Style {
	t.Helper()
	return p.tree.nodes[byID(t, p, id)].style
}

// CSS 2.2 section 17.3: columns and column groups have no box of their own,
// so an outline on one paints nothing.
func TestOutlineOnTableColumnPaintsNothing(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div style="display:table"><div id=c style="display:table-column-group;outline:solid red 10px"></div><div style="display:table-row"><div style="display:table-cell;width:50px;height:50px"></div></div></div>`)
	if n := len(itemsOf(p, l, "c", ItemBorder)); n != 0 {
		t.Errorf("a table column group painted %d outline items", n)
	}
}

// CSS UI 4 section 3.1: an auto outline ignores outline-width, so a zero
// width still draws it.
func TestAutoOutlineIgnoresZeroWidth(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=a style="width:50px;height:50px;outline-style:auto;outline-width:0"></div>`)
	if n := len(itemsOf(p, l, "a", ItemBorder)); n == 0 {
		t.Error("an auto outline of width 0 painted nothing")
	}
}

// An auto outline rings the box and the in-flow content that overflows it.
func TestAutoOutlineWrapsOverflowingContent(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0"><div id=a style="width:50px;height:50px;outline:auto"><div style="width:120px;height:20px"></div></div>`)
	it := itemsOf(p, l, "a", ItemBorder)
	if len(it) == 0 {
		t.Fatal("no outline item")
	}
	if w := l.Item(it[0]).Rect.W; w < 120 {
		t.Errorf("outline is %vpx wide, want it to reach the 120px child", w)
	}
}

// CSS UI 4 section 3.2: outline-color auto follows accent-color, also when
// the value is inherited, and a colour the author wrote does not.
func TestAutoOutlineFollowsAccentColour(t *testing.T) {
	p := newTestPage(t, `<style>#a{outline:auto;accent-color:rgb(128,0,128)}
#b{outline:green auto;accent-color:rgb(128,0,128)}
#c{outline:auto;accent-color:rgb(0,128,0)}#d{outline:inherit;accent-color:rgb(0,128,0)}</style>
<div id=a>a</div><div id=b>b</div><div id=c><div id=d>d</div></div>`, 300, 200)
	purple, green := Color{128. / 255, 0, 128. / 255, 1}, Color{0, 128. / 255, 0, 1}
	for _, c := range []struct {
		id   string
		want Color
	}{{"a", purple}, {"b", green}, {"c", green}, {"d", green}} {
		if got := styleOf(t, p, c.id).Paint.Outline.Color; got != c.want {
			t.Errorf("#%s outline colour %v, want %v", c.id, got, c.want)
		}
	}
}

// CSS Forms 1 section 2: a control with appearance: base takes the colour and
// font of its parent, a thin border and no native face; `all: revert` takes
// the author's styling back.
func TestBaseAppearanceLook(t *testing.T) {
	p := newTestPage(t, `<body style="color:green;font:20px serif"><input id=i style="appearance:base"><button id=b style="appearance:base">x</button>
<input id=r style="appearance:base;background:red;border-color:red;all:revert"><input id=n></body>`, 400, 200)
	i := styleOf(t, p, "i")
	if !i.nat.base || !i.nat.off {
		t.Fatalf("appearance: base left nat %+v", i.nat)
	}
	if i.BorderWidth[0] != 1 || i.BorderStyle[0] != BorderSolid || i.BorderColor[0] != i.Color || i.Color.G < 0.4 || i.FontSize != 20 {
		t.Errorf("base input: border %v %v colour %v text %v size %v", i.BorderWidth[0], i.BorderStyle[0], i.BorderColor[0], i.Color, i.FontSize)
	}
	if b := styleOf(t, p, "b"); b.Padding[1].Px != 10 || b.BorderRadius[0][0].Px != 10 {
		t.Errorf("base button padding %v radius %v, want 0.5em of 20px", b.Padding[1], b.BorderRadius[0][0])
	}
	if r := styleOf(t, p, "r"); r.nat.css || r.nat.base {
		t.Errorf("all: revert left author styling in force: %+v", r.nat)
	}
	if n := styleOf(t, p, "n"); n.nat.base || n.nat.off {
		t.Errorf("a plain input took the base look: %+v", n.nat)
	}
}

// A progress bar or meter in the basic appearance paints its value inside the
// border from the start side.
func TestBaseAppearanceBarFill(t *testing.T) {
	p, l := paintPage(t, `<body style="margin:0;color:green"><progress id=p value=50 max=100 style="appearance:base;width:102px"></progress>`)
	n := byID(t, p, "p")
	found := false
	for i := 0; i < l.Len(); i++ {
		it := l.Item(i)
		if it.Node == n && near(it.Local.W, 50) && near(it.Local.X, 1) {
			found = true
		}
	}
	if !found {
		t.Error("no half-width fill inside the border")
	}
}

// CSS Backgrounds 3 section 6.1: a border-image-width whose value comes from
// a var() after the shorthand still sets the width.
func TestBorderImageWidthAfterShorthand(t *testing.T) {
	p := newTestPage(t, `<style>body{--w:8px}#a{border-image:url("data:image/svg+xml,%3csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10'%3e%3c/svg%3e") 3;border-image-width:var(--w);width:20px;height:20px}</style><div id=a></div>`, 100, 100)
	b := styleOf(t, p, "a").Paint.BorderImage
	if b == nil || b.Width[0].Px != 8 || b.WidthNum[0] {
		t.Errorf("border image %+v, want a width of 8px", b)
	}
}

// CSS Box Alignment 3: a flex item whose block-size is stretch fills the
// line like an auto one.
func TestFlexItemStretchBlockSize(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:flex;min-height:40px;width:100px"><div id=a style="block-size:stretch;width:20px"></div></div>`, 300, 200)
	if r, _ := p.BoundingClientRect(byID(t, p, "a")); r.H != 40 {
		t.Errorf("stretch item is %v high, want 40", r.H)
	}
}

// CSS Values 4 section 6.1.1: lh inside line-height is the parent's line
// height, not the element's own.
func TestLineHeightLhIsParents(t *testing.T) {
	p := newTestPage(t, `<div style="font:16px/20px serif"><div id=a style="font-size:40px;line-height:3lh">x</div></div>`, 300, 200)
	if got := styleOf(t, p, "a").LineHeight; got != 60 {
		t.Errorf("line-height 3lh is %v, want 60", got)
	}
}

// CSS Viewport zoom: block-step-size scales with the element's zoom.
func TestBlockStepSizeZoomed(t *testing.T) {
	p := newTestPage(t, `<div id=a style="zoom:2;block-step-size:50px">x</div>`, 300, 200)
	if got := styleOf(t, p, "a").BlockStep.Size; got != 100 {
		t.Errorf("block-step-size is %v under zoom 2, want 100", got)
	}
}
