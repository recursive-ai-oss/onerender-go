package onerender

import (
	"strings"
	"testing"
)

// contain-intrinsic-size sets both axes from one or two values, and a longhand
// declared after it wins on its own axis (CSS Sizing 4 section 5.2).
func TestContainIntrinsicSizeShorthand(t *testing.T) {
	p := newTestPage(t, `<style>
#o { border: 1px solid blue; width: max-content; }
#t { contain: size; contain-intrinsic-size: 55px 66px; border: 2px solid }
#u { contain: size; contain-intrinsic-size: auto 30px; border: 0; width: max-content }
#v { contain: size; contain-intrinsic-size: 20px 40px; contain-intrinsic-height: 10px; border: 0; width: max-content }
</style><div id=o><div id=t></div></div><div id=u></div><div id=v></div>`, 800, 600)
	wantRect(t, p, "t", 9, 9, 59, 70)
	wantRect(t, p, "u", 8, 80, 30, 30)
	wantRect(t, p, "v", 8, 110, 20, 10)
}

// A drop-down select with appearance menulist-button keeps its arrow but is
// drawn from CSS rather than the native face, unlike appearance auto; a list
// box treats the value as auto (CSS Basic User Interface 4 section 6.2).
func TestMenulistButtonSelect(t *testing.T) {
	face := func(html string) (faces, arrows int) {
		p, l := paintPage(t, `<body style="margin:0;font:14px 'Liberation Sans'">`+html)
		for _, i := range itemsOf(p, l, "s", ItemFillRoundedRect) {
			_ = i
			faces++
		}
		for _, i := range itemsOf(p, l, "s", ItemFillPath) {
			_ = i
			arrows++
		}
		return
	}
	autoF, autoA := face(`<select id=s><option>one</option></select>`)
	// The user-agent sheet gives a select a rounded corner, which CSS draws
	// as a rounded rectangle too; a square corner tells that box from the face.
	btnF, btnA := face(`<select id=s style="-webkit-appearance:menulist-button;border-radius:0"><option>one</option></select>`)
	listF, _ := face(`<select id=s multiple style="-webkit-appearance:menulist-button"><option>one</option></select>`)
	if autoF == 0 || autoA == 0 {
		t.Fatalf("auto select: %d faces, %d arrows", autoF, autoA)
	}
	if btnF != 0 || btnA != autoA {
		t.Errorf("menulist-button select: %d faces, %d arrows; auto has %d, %d", btnF, btnA, autoF, autoA)
	}
	if listF == 0 {
		t.Error("list box lost its native face")
	}
}

// attr() with a fallback gives the attribute when it is present, even empty,
// and the fallback string when it is missing (CSS Values 5 section 7.1). A
// fallback that is not a string makes the whole value invalid when the
// attribute is missing, so the pseudo-element gets no content (#c).
func TestContentAttrFallback(t *testing.T) {
	p := newTestPage(t, `<style>
#a::after { content: attr(missing, "fallback") }
#b::after { content: attr(here, "fallback") }
#c::after { content: "[" attr(missing, invalid) "]" }
#d::after { content: "<" attr(empty, "fallback") ">" }
</style><div id=a></div><div id=b here="value"></div><div id=c></div><div id=d empty></div>`, 400, 300)
	if got, want := pageText(p), "fallbackvalue<>"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

// A clip rectangle may write a zero offset without a unit; the cascade drops
// such a declaration, so it is read again from the sheet text and from style
// attributes (CSS Masking 1 section 5.1).
func TestClipUnitlessZero(t *testing.T) {
	p := newTestPage(t, `<style>
#a { position: absolute; width: 100px; height: 100px; clip: rect(0, 50px, auto, 0) }
#b { position: absolute; top: 200px; width: 100px; height: 100px; clip: rect(0, 50px, auto, 0); clip: rect(0px, 70px, auto, 0px) }
</style><div id=a></div><div id=b></div><div id=c style="position:absolute;top:400px;width:100px;height:100px;clip:rect(0 30px auto 0)"></div>`, 400, 600)
	want := map[string]float64{"a": 50, "b": 70, "c": 30}
	for id, w := range want {
		c := p.tree.nodes[byID(t, p, id)].style.Paint.Clip
		if c == nil {
			t.Errorf("#%s has no clip", id)
			continue
		}
		if got := c.Pts[2].Px; got != w {
			t.Errorf("#%s clip right = %v, want %v", id, got, w)
		}
	}
}

// At a device scale factor of two a descent that rounds down to whole device
// pixels takes one back from the ascent, and the half-leading of a line
// rounds down to a whole device pixel (observed in browsers): 12px text in a
// 40px line has its baseline 47 device pixels below the line top.
func TestBaselineAtDeviceScaleTwo(t *testing.T) {
	p := NewPage(Options{Width: 120, Height: 100, DevicePixelRatio: 2, Fonts: loadTestFonts(t)})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0;font:12px 'Liberation Sans'"><p style="margin:0;line-height:40px">small</p>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemGlyphRun {
			if y := l.RunOf(i).Origin[1]; y != 23.5 {
				t.Errorf("baseline = %v CSS px, want 23.5", y)
			}
			return
		}
	}
	t.Fatal("no glyph run")
}

func svgMarkups(l *DisplayList) []string {
	var out []string
	for i := 0; i < l.Len(); i++ {
		if l.Item(i).Kind == ItemSVG {
			out = append(out, l.SVGOf(i).Markup)
		}
	}
	return out
}

// A basic shape in the clip-path of an SVG element, written as a property or
// as an attribute, reaches the SVG renderer as a clipPath in the element's
// user space, against the element's stroke box (CSS Masking 1 section 5.1).
func TestSVGBasicShapeClipPath(t *testing.T) {
	_, l := paintPage(t, `<svg width="200" height="200">
<rect x="30" y="30" width="100" height="100" style="clip-path: inset(0 50px 0 0)"/>
<circle id="c" cx="50" cy="50" r="20" clip-path="circle(50% at 50% 50%)"/></svg>`)
	ms := svgMarkups(l)
	if len(ms) != 1 {
		t.Fatalf("%d SVG items", len(ms))
	}
	for _, want := range []string{`<clipPath id="_orclip`, `M 30 30 L 80 30 L 80 130 L 30 130 Z`, `clip-path="url(#_orclip`} {
		if !strings.Contains(ms[0], want) {
			t.Errorf("markup lacks %q:\n%s", want, ms[0])
		}
	}
	if strings.Contains(ms[0], "circle(") || strings.Contains(ms[0], "inset(") {
		t.Errorf("a basic shape is left in the markup:\n%s", ms[0])
	}
}

// An element that paints nothing still shows what a user-space filter makes
// of it (Filter Effects 1 section 4.3), and its filter makes it a stacking
// context.
func TestEmptyElementFilterURL(t *testing.T) {
	_, l := paintPage(t, `<style>.f{width:0;height:0;filter:url(#f)}</style><body style="margin:8px"><div class=f></div>
<svg width="0" height="0"><filter id="f" filterUnits="userSpaceOnUse" x="0" y="0" width="100" height="100"><feFlood flood-color="green"/></filter></svg>`)
	n := 0
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemSVG && it.Rect == (Rect{8, 8, 100, 100}) {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d filter items at 8,8 100x100, want 1", n)
	}
}

// A signed unitless zero is still a unitless zero, and clip: inherit takes the
// parent's declared rectangle even when the cascade dropped it.
func TestClipSignedZeroAndInherit(t *testing.T) {
	p := newTestPage(t, `<style>
#a { position: absolute; width: 100px; height: 100px; clip: rect(-0, -0, -0, -0) }
#b { position: absolute; top: 200px; width: 100px; height: 100px; clip: rect(+0, +0, +0, +0) }
#d { clip: rect(0, 0, 0, 0) }
#e { position: absolute; top: 400px; width: 100px; height: 100px; clip: inherit }
</style><div id=a></div><div id=b></div><div id=d><div id=e></div></div>`, 400, 600)
	for _, id := range []string{"a", "b", "e"} {
		c := p.tree.nodes[byID(t, p, id)].style.Paint.Clip
		if c == nil {
			t.Errorf("#%s has no clip", id)
			continue
		}
		for i, v := range c.Pts {
			if v.Px != 0 {
				t.Errorf("#%s clip point %d = %v, want an empty clip", id, i, v.Px)
			}
		}
	}
}
