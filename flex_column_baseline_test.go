package onerender

import "testing"

// A wrapping column flex container in a horizontal writing mode takes the
// baseline of its first item, so an inline-flex of that kind sits on the text
// baseline through the first item's text.
func TestWrappedColumnFlexBaselineIsFirstItems(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/16px Liberation Sans}
.f{display:inline-flex;flex-direction:column;flex-wrap:wrap;width:40px;height:40px}
.f>*{height:20px;font-size:12px;line-height:12px}</style>
a<div class="f" id=f><div id=b>b</div><div>c</div><div>d</div><div>e</div></div>`, 200, 100)
	f, b := rectOf(t, p, "f"), rectOf(t, p, "b")
	if !near(f.Y, b.Y) {
		t.Fatalf("first item at %v, container at %v", b, f)
	}
	// The line's baseline is about 15px below its top (the text's ascent); the
	// first item's own baseline is about 10px below the container's top, so
	// the container sits about 5px down. A baseline made from the item's
	// bottom edge, 20px down, would leave the container at the top.
	if f.Y < 3 {
		t.Errorf("container top %v: its baseline is not the first item's", f.Y)
	}
}

// A br breaks the line whatever inline display it is given, and its width and
// height do not apply.
func TestBrInlineBlockStillBreaks(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0;font:16px/16px Liberation Sans}br{display:inline-block;height:50px}</style>
<span id=a>one</span><br id=br><span id=b>two</span>`, 200, 200)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	if b.Y < a.Y+15 || b.Y > a.Y+17 {
		t.Errorf("second line at %v after first at %v: want one 16px line apart", b.Y, a.Y)
	}
	if h := rectOf(t, p, "br").H; h > 17 {
		t.Errorf("br is %v tall: its height must not apply", h)
	}
}
