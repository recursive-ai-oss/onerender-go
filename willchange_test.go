package onerender

import "testing"

// will-change naming a property that would make a stacking context if set
// makes one now (CSS Will Change 1 section 3): a negative z-index child
// paints above the box's own background instead of below it.
func TestWillChangeStackingContextProperties(t *testing.T) {
	for _, prop := range []string{"position", "isolation", "transform", "translate", "rotate", "scale", "perspective", "transform-style", "offset-path", "view-transition-name"} {
		p := newTestPage(t, `<!DOCTYPE html><style>div{width:100px;height:100px}#wc{will-change:`+prop+`;background:red}#c{position:absolute;top:0;left:0;z-index:-1;background:green}</style><div id=wc><div id=c></div></div>`, 300, 300)
		var dl DisplayList
		p.Paint(&dl, PaintOptions{})
		wc, c := -1, -1
		wn, cn := byID(t, p, "wc"), byID(t, p, "c")
		for i, it := range dl.Items() {
			if it.Node == wn && wc < 0 {
				wc = i
			}
			if it.Node == cn && c < 0 {
				c = i
			}
		}
		if wc < 0 || c < 0 || c < wc {
			t.Errorf("will-change:%s: child item %d must paint after the box's %d", prop, c, wc)
		}
	}
}

// will-change: offset-path, transform-style and position make the box the
// containing block of fixed and absolute descendants; position alone
// contains only absolute ones, fixed boxes stay with the viewport.
func TestWillChangeContainingBlocks(t *testing.T) {
	for _, prop := range []string{"offset-path", "transform-style", "-webkit-perspective"} {
		p := newTestPage(t, `<!DOCTYPE html><style>body{margin:0}#wc{will-change:`+prop+`;margin:100px 0 0 100px;width:100px;height:100px}#f{position:fixed;top:0;left:0;width:50px;height:50px}</style><div id=wc><div id=f></div></div>`, 400, 400)
		wantRect(t, p, "f", 100, 100, 50, 50)
	}
}

// A non-atomic inline box cannot be transformed, so will-change: transform on
// it leaves fixed descendants relative to the viewport.
func TestWillChangeTransformOnInlineIsNotContainingBlock(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><body style="margin:0"><div style="height:200px"></div><span style="will-change:transform">x<div id=f style="position:fixed;top:0;left:0;width:20px;height:20px"></div></span>`, 400, 400)
	wantRect(t, p, "f", 0, 0, 20, 20)
}

func TestWillChangePositionContainsAbsoluteOnly(t *testing.T) {
	p := newTestPage(t, `<!DOCTYPE html><style>body{margin:0}#wc{will-change:position;margin:100px 0 0 100px;width:100px;height:100px}#f,#a{width:50px;height:50px;top:10px;left:10px}#f{position:fixed}#a{position:absolute}</style><div id=wc><div id=f></div><div id=a></div></div>`, 400, 400)
	wantRect(t, p, "f", 10, 10, 50, 50)
	wantRect(t, p, "a", 110, 110, 50, 50)
}

// will-change: z-index makes a stacking context only where a z-index other
// than auto would: on a positioned box or a flex item, not a plain block.
func TestWillChangeZIndexNeedsAnApplicableBox(t *testing.T) {
	const css = `<!DOCTYPE html><style>.t{will-change:z-index;width:100px;background:red}.t::before{content:"";display:block;position:relative;z-index:-1;height:100px;background:green}</style>`
	for _, tc := range []struct {
		name, body string
		over       bool // the child paints above the box's own background
	}{
		{"block", `<div class=t></div>`, false},
		{"flex item", `<div style="display:flex"><div class=t></div></div>`, true},
		{"positioned", `<div class=t style="position:relative"></div>`, true},
	} {
		p := newTestPage(t, css+tc.body, 300, 300)
		var dl DisplayList
		p.Paint(&dl, PaintOptions{})
		red, green := -1, -1
		for i, it := range dl.Items() {
			if it.Kind != ItemFillRect {
				continue
			}
			if c := it.Paint.Color; c.R > 0.5 && red < 0 {
				red = i
			} else if c.G > 0.2 && c.R < 0.1 && green < 0 {
				green = i
			}
		}
		if red < 0 || green < 0 {
			t.Fatalf("%s: red %d green %d", tc.name, red, green)
		}
		if (green > red) != tc.over {
			t.Errorf("%s: green after red = %v, want %v", tc.name, green > red, tc.over)
		}
	}
}
