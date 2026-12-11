package onerender

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const resizeStateDoc = `<style>
body{margin:0;font:14px Liberation Sans}
#box{width:120px;height:60px;overflow:auto}#box div{height:400px}
#t:focus-visible{outline:2px solid red}
#h:hover{background:#cfc}
@media (resolution:2dppx){#h{border:1px solid blue}}
</style>
<input id=t value="hello world"><input id=cb type=checkbox>
<textarea id=ta rows=2>one
two
three</textarea>
<select id=s><option>a<option>b<option>c</select>
<div id=h style="width:50px;height:20px">hover</div>
<div id=box><div>tall</div></div>`

// A change of device pixel ratio keeps what the page holds: listeners, focus
// and :focus-visible, hover, form state, an input method's composition,
// scroll positions and an open drop-down.
func TestResizeKeepsPageState(t *testing.T) {
	p := newTestPage(t, resizeStateDoc, 400, 300)
	tx, cb, ta, sel, h, box := byID(t, p, "t"), byID(t, p, "cb"), byID(t, p, "ta"), byID(t, p, "s"), byID(t, p, "h"), byID(t, p, "box")
	got := 0
	p.AddEventListener(h, "click", func(*Event) { got++ }, ListenerOptions{})

	p.SetValue(ta, "typed text\nsecond")
	p.SetSelectionRange(ta, 2, 5, false)
	p.SetChecked(cb, true)
	p.ScrollTo(box, 0, 90)
	p.Focus(tx, FocusOptions{FromKeyboard: true})
	p.SetSelectionRange(tx, 1, 4, true)
	p.CompositionUpdate("ime", 2)
	r := rectOf(t, p, "h")
	p.Pointer(PointerInput{Action: PointerMove, X: r.X + 5, Y: r.Y + 5})
	p.Layout()
	if !p.Hovered(h) || !p.FocusVisible(tx) || !p.Composing() {
		t.Fatalf("setup: hovered %v focus-visible %v composing %v", p.Hovered(h), p.FocusVisible(tx), p.Composing())
	}
	beforeT, _ := p.State(tx)
	beforeTa, _ := p.State(ta)
	comp, _ := p.Composition()

	p.Resize(400, 300, 2)
	p.Layout()

	if p.Focused() != tx || !p.FocusVisible(tx) {
		t.Errorf("focus %v focus-visible %v after a ratio change", p.Focused() == tx, p.FocusVisible(tx))
	}
	if !p.Hovered(h) {
		t.Errorf("hover lost")
	}
	if !p.Composing() {
		t.Errorf("composition lost")
	} else if c, _ := p.Composition(); c != comp {
		t.Errorf("composition %+v, was %+v", c, comp)
	}
	if s, _ := p.State(tx); !sameState(s, beforeT) {
		t.Errorf("input state %+v, was %+v", s, beforeT)
	}
	if s, _ := p.State(ta); !sameState(s, beforeTa) {
		t.Errorf("textarea state %+v, was %+v", s, beforeTa)
	}
	if s, _ := p.State(cb); !s.Checked {
		t.Errorf("checkbox lost its checkedness")
	}
	if _, y := p.ScrollOffset(box); y != 90 {
		t.Errorf("scroll offset %v, want 90", y)
	}
	// The media query that reads the ratio restyled the element.
	if b := rectOf(t, p, "h"); b.W != 52 {
		t.Errorf("width after the ratio change %v, want 52 (border added by the query)", b.W)
	}
	p.Pointer(PointerInput{Action: PointerDown, X: 10, Y: rectOf(t, p, "h").Y + 5})
	p.Pointer(PointerInput{Action: PointerUp, X: 10, Y: rectOf(t, p, "h").Y + 5})
	if got != 1 {
		t.Errorf("listener ran %d times after the ratio change, want 1", got)
	}

	// An open drop-down stays open across the change.
	p.Focus(sel, FocusOptions{})
	p.KeyDown(KeyInput{Key: "ArrowDown", Code: "ArrowDown", Modifiers: ModAlt})
	if s, _ := p.State(sel); !s.Open {
		t.Skip("could not open the drop-down by keyboard")
	}
	p.Resize(400, 300, 1)
	p.Layout()
	if s, _ := p.State(sel); !s.Open {
		t.Errorf("drop-down closed by a ratio change")
	}
}

func sameState(a, b ElementState) bool {
	return a.Value == b.Value && a.Checked == b.Checked && a.SelectionStart == b.SelectionStart && a.SelectionEnd == b.SelectionEnd &&
		a.SelectedIndex == b.SelectedIndex && a.Open == b.Open && a.ScrollLeft == b.ScrollLeft && a.ScrollTop == b.ScrollTop
}

// After any sequence of ratio and size changes between edits, the page looks
// and measures like one made at the final size and ratio and given the same
// edits.
func TestResizeEqualsFreshPage(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 4
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(900 + seed)))
		fonts := loadTestFonts(t)
		mk := func(w, h, dpr float64) *Page {
			p := NewPage(Options{Width: w, Height: h, DevicePixelRatio: dpr, Fonts: fonts})
			if err := p.LoadDocument(parseHTML(t, resizeStateDoc)); err != nil {
				t.Fatal(err)
			}
			p.Layout()
			return p
		}
		w, h, dpr := 400.0, 300.0, 1.0
		inc := mk(w, h, dpr)
		type edit func(p *Page)
		var edits []edit
		var log []string
		for i := 0; i < 8; i++ {
			var e edit
			switch r.Intn(5) {
			case 0:
				v := fmt.Sprintf("v%d", r.Intn(100))
				e = func(p *Page) { p.SetValue(byID(t, p, "t"), v) }
				log = append(log, "value "+v)
			case 1:
				c := r.Intn(2) == 0
				e = func(p *Page) { p.SetChecked(byID(t, p, "cb"), c) }
				log = append(log, fmt.Sprintf("checked %v", c))
			case 2:
				y := float64(r.Intn(300))
				e = func(p *Page) { p.ScrollTo(byID(t, p, "box"), 0, y) }
				log = append(log, fmt.Sprintf("scroll %v", y))
			case 3:
				e = func(p *Page) { p.Focus(byID(t, p, "t"), FocusOptions{FromKeyboard: true}) }
				log = append(log, "focus")
			default:
				a := r.Intn(4)
				e = func(p *Page) { p.SetSelectionRange(byID(t, p, "ta"), a, a+2, false) }
				log = append(log, fmt.Sprintf("select %d", a))
			}
			edits = append(edits, e)
			e(inc)
			if r.Intn(2) == 0 {
				w, h = float64(250+r.Intn(300)), float64(200+r.Intn(200))
				dpr = []float64{1, 1.5, 2, 3}[r.Intn(4)]
				inc.Resize(w, h, dpr)
				log = append(log, fmt.Sprintf("resize %v %v %v", w, h, dpr))
			}
			inc.Layout()
		}
		full := mk(w, h, dpr)
		for _, e := range edits {
			e(full)
		}
		full.Layout()
		what := strings.Join(log, "; ")
		if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
			t.Fatalf("seed %d (%s): geometry differs from a fresh page\n%s", seed, what, firstDiff(a, b))
		}
		if a, b := dumpList(inc), dumpList(full); a != b {
			t.Fatalf("seed %d (%s): paint differs from a fresh page\n%s", seed, what, firstDiff(a, b))
		}
	}
}
