package onerender

import (
	"math"
	"testing"
)

// sameItemsNearly compares two lists item by item; a transform computed by the
// patch and by a full paint may differ in the last bits of a float.
func sameItemsNearly(tb testing.TB, a, b *DisplayList) bool {
	tb.Helper()
	if a.Len() != b.Len() {
		tb.Logf("lengths %d and %d", a.Len(), b.Len())
		return false
	}
	for i := 0; i < a.Len(); i++ {
		x, y := *a.Item(i), *b.Item(i)
		for k := range x.Matrix {
			if math.Abs(x.Matrix[k]-y.Matrix[k]) > 1e-9 {
				tb.Logf("item %d: matrices %v and %v", i, x.Matrix, y.Matrix)
				return false
			}
		}
		x.Matrix, y.Matrix = Matrix{}, Matrix{}
		x.aux, y.aux, x.Content, y.Content, x.Context, y.Context = 0, 0, 0, 0, 0, 0
		if x != y {
			tb.Logf("item %d differs:\n  %+v\n  %+v", i, x, y)
			return false
		}
	}
	return true
}

const hostBesideSpinner = `<body style="margin:0"><style>@keyframes fade{to{opacity:0.25}}#sp{width:20px;height:20px;background:red;animation:fade 1s linear infinite}</style><div id=f contenteditable>field</div><div id=sp></div><p>rows below</p>`

const fieldBesideSpinner = `<body style="margin:0"><style>@keyframes fade{to{opacity:0.25}}#sp{width:20px;height:20px;background:red;animation:fade 1s linear infinite}</style><input id=f value="field"><div id=sp></div><p>rows below</p>`

// A caret blinking in a field beside a running spinner patches the caret and
// the spinner in place: the list equals the one a fresh page paints at the
// same time, and no full paint is made.
func TestBlinkBesideAnimationPatches(t *testing.T) {
	p := newTestPage(t, fieldBesideSpinner, 400, 300)
	p.Focus(byID(t, p, "f"), FocusOptions{FromKeyboard: true})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	full := p.fullPaints
	for i, now := range []float64{100, 400, 500, 900, 1100, 1600} {
		p.SetTime(now)
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		f := newTestPage(t, fieldBesideSpinner, 400, 300)
		f.Focus(byID(t, f, "f"), FocusOptions{FromKeyboard: true})
		f.SetTime(now)
		fl := NewDisplayList()
		if err := f.Paint(fl, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if !sameItemsNearly(t, l, fl) {
			t.Fatalf("step %d at %v: the patched list differs from a full paint", i, now)
		}
	}
	// The first frame adds the opacity group the animation needs once it
	// leaves 1; every other frame is patched.
	if p.fullPaints-full > 1 {
		t.Errorf("%d full paints beside the animation, want at most one", p.fullPaints-full)
	}
}

// A character typed into an editing host beside a running animation repaints
// the host's text in place and keeps the animation in step: the list equals a
// fresh page's.
func TestTypeInHostBesideAnimationPatches(t *testing.T) {
	p := newTestPage(t, hostBesideSpinner, 400, 300)
	p.Focus(byID(t, p, "f"), FocusOptions{FromKeyboard: true})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	p.SetTime(300)
	_ = p.Paint(l, PaintOptions{})
	full := p.fullPaints
	typed := ""
	var times []float64
	for i, now := range []float64{400, 600, 800, 1000} {
		key := "x"
		if i == 3 {
			key = "Backspace"
			typed += "<"
		} else {
			typed += key
		}
		times = append(times, now)
		p.SetTime(now)
		p.KeyDown(KeyInput{Key: key})
		if err := p.Paint(l, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		f := newTestPage(t, hostBesideSpinner, 400, 300)
		f.Focus(byID(t, f, "f"), FocusOptions{FromKeyboard: true})
		for ki, k := range typed {
			f.SetTime(times[ki])
			kk := string(k)
			if k == '<' {
				kk = "Backspace"
			}
			f.KeyDown(KeyInput{Key: kk})
		}
		f.SetTime(now)
		fl := NewDisplayList()
		if err := f.Paint(fl, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if !sameItemsNearly(t, l, fl) {
			t.Fatalf("step %d: the patched list differs from a full paint", i)
		}
	}
	// The first frame adds the opacity group; later keys are patched.
	if n := p.fullPaints - full; n > 1 {
		t.Errorf("%d full paints while typing beside the animation, want at most one", n)
	}
}
