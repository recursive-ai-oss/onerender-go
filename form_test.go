package onerender

import (
	"strings"
	"sync"
	"testing"

	"recursiveai.org/go/onehtml"
)

const formPage = `<!doctype html><body style="margin:0"><form id=f><input id=a value="hello"><textarea id=t rows=3 cols=20></textarea>
<input id=r type=range min=0 max=10 value=5 style="width:100px"><input id=c type=checkbox><select id=s><option>x<option selected>y</select>
<input id=p pattern="[0-9]+" value="12a"><input id=e required></form>`

func TestReloadKeepsFocusAndValues(t *testing.T) {
	p := newTestPage(t, formPage, 600, 400)
	a := byID(t, p, "a")
	if !p.Focus(a, FocusOptions{}) {
		t.Fatal("focus failed")
	}
	p.InsertText(" world")
	if err := p.LoadDocument(p.doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	a = byID(t, p, "a")
	if p.Focused() != a {
		t.Errorf("focus after reload = %v, want %v", p.Focused(), a)
	}
	if st, _ := p.State(a); st.Value != " worldhello" {
		t.Errorf("value after reload = %q", st.Value)
	}
	// A different document starts clean.
	if err := p.LoadDocument(parseHTML(t, formPage)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if p.Focused() != NoNode {
		t.Error("a new document kept the old focus")
	}
}

func TestAutofocusFocusesFirstFocusableOnce(t *testing.T) {
	p := newTestPage(t, `<body><input id=a><input id=b autofocus><input id=c autofocus>`, 400, 200)
	if p.Focused() != byID(t, p, "b") {
		t.Fatalf("focused = %v, want b", p.Focused())
	}
	if !p.FocusVisible(p.Focused()) {
		t.Error("an autofocused element shows the focus ring")
	}
	p.Blur()
	p.Layout()
	if p.Focused() != NoNode {
		t.Error("autofocus ran again after a blur")
	}
}

// Pages must not share state: each keeps its own compiled patterns, so two
// pages validating in parallel is race free.
func TestConcurrentPagesShareNoPatternState(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := newTestPage(t, formPage, 600, 400)
			for j := 0; j < 20; j++ {
				if ok, flags := p.Validity(byID(t, p, "p")); ok || flags != ValidityPatternMismatch {
					t.Errorf("12a against [0-9]+: %v %v", ok, flags)
				}
			}
		}()
	}
	wg.Wait()
}

func TestRangeThumbFollowsValue(t *testing.T) {
	p := newTestPage(t, formPage, 600, 400)
	r := byID(t, p, "r")
	box, _ := p.BoundingClientRect(r)
	th, ok := p.ControlPart(r, ControlPartSliderThumb)
	if !ok || th.W != 16 {
		t.Fatalf("thumb = %v %v", th, ok)
	}
	if want := box.X + (100-16)/2; !near(th.X, want) {
		t.Errorf("thumb at %v, want %v", th.X, want)
	}
	p.SetValue(r, "10")
	th, _ = p.ControlPart(r, ControlPartSliderThumb)
	if want := box.X + 100 - 16; !near(th.X, want) {
		t.Errorf("thumb at the maximum %v, want %v", th.X, want)
	}
	if _, ok := p.ControlPart(byID(t, p, "a"), ControlPartSliderThumb); ok {
		t.Error("a text field has no thumb")
	}
}

func TestTripleClickSelectsLineWithBreak(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><textarea id=t cols=30 rows=4>first line
second line
third</textarea>`, 600, 400)
	ta := byID(t, p, "t")
	box, _ := p.BoundingClientRect(ta)
	for i := 0; i < 3; i++ {
		p.Pointer(PointerInput{Action: PointerDown, X: box.X + 20, Y: box.Y + 22, Button: 0})
		p.Pointer(PointerInput{Action: PointerUp, X: box.X + 20, Y: box.Y + 22, Button: 0})
		p.Advance(1)
	}
	st, _ := p.State(ta)
	if st.SelectionStart != 11 || st.SelectionEnd != 23 {
		t.Errorf("selection = [%d,%d], want [11,23]", st.SelectionStart, st.SelectionEnd)
	}
}

func TestTypingAndUndo(t *testing.T) {
	p := newTestPage(t, formPage, 600, 400)
	ta := byID(t, p, "t")
	p.Focus(ta, FocusOptions{})
	for _, ch := range "ab\ncd" {
		if ch == '\n' {
			p.KeyDown(KeyInput{Key: "Enter"})
			continue
		}
		p.InsertText(string(ch))
	}
	if st, _ := p.State(ta); st.Value != "ab\ncd" {
		t.Fatalf("value = %q", st.Value)
	}
	p.KeyDown(KeyInput{Key: "z", Modifiers: ModControl})
	if st, _ := p.State(ta); st.Value == "ab\ncd" {
		t.Error("undo changed nothing")
	}
}

func TestMeterPartsFollowRegion(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><meter id=m value=2 min=0 max=10 low=3 high=7 optimum=9></meter><meter id=n value=9 min=0 max=10 low=3 high=7 optimum=9></meter>`, 400, 100)
	m, n := byID(t, p, "m"), byID(t, p, "n")
	if _, ok := p.ControlPart(m, ControlPartMeterEvenLess); !ok {
		t.Error("value 2 should be in the even less good region")
	}
	if _, ok := p.ControlPart(m, ControlPartMeterOptimum); ok {
		t.Error("a meter shows one value part")
	}
	bar, _ := p.ControlPart(n, ControlPartMeterBar)
	v, _ := p.ControlPart(n, ControlPartMeterOptimum)
	if !near(v.W, (bar.W-2)*0.9) && v.W < (bar.W-2)*0.9-0.02 {
		t.Errorf("value part %v of bar %v", v, bar)
	}
}

func TestPatternMatches(t *testing.T) {
	f := &formsState{}
	for _, c := range []struct {
		pat, v string
		want   bool
	}{{"[0-9]+", "123", true}, {"[0-9]+", "12a", false}, {"(", "x", true}, {"a|b", "ab", false}} {
		if got := f.patternMatches(c.pat, c.v); got != c.want {
			t.Errorf("pattern %q on %q = %v", c.pat, c.v, got)
		}
	}
	for i := 0; i < 600; i++ {
		f.patternMatches(strings.Repeat("a", i%300+1), "a")
	}
	if len(f.patterns) > 257 {
		t.Errorf("pattern cache grew to %d", len(f.patterns))
	}
}

// A control whose type changes makes another kind of box; the update must
// lay it out as a fresh load does.
func TestControlTypeChangeRelayouts(t *testing.T) {
	d := editDiff(t, `<p><input style="display:block"><b>q</b></p>`, func(ed *onehtml.Editor, doc *onehtml.Document) {
		for c := range doc.DocumentElement().Descendants() {
			if c.Is("input") {
				ed.SetAttribute(c, "type", "checkbox")
			}
		}
	})
	if d != "" {
		t.Fatal(d)
	}
}

func TestValidityFlagsNamesAndString(t *testing.T) {
	var none ValidityFlags
	if none.String() != "valid" || none.Names() != nil {
		t.Errorf("zero flags: %q %v", none.String(), none.Names())
	}
	f := ValidityValueMissing | ValidityBadInput | ValidityTypeMismatch
	if got, want := f.String(), "badInput,typeMismatch,valueMissing"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if !f.Has(ValidityBadInput|ValidityValueMissing) || f.Has(ValidityTooLong) {
		t.Error("Has")
	}
}

// A button whose content has no baseline sits on the bottom of its content
// box, so the line under it needs no room for descenders below the border.
func TestButtonWithBlockContentBaseline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px Liberation Sans"><div id=r><button id=b><div style="width:50px;height:20px"></div></button></div></body>`, 400, 300)
	b := rectOf(t, p, "b")
	r := rectOf(t, p, "r")
	if r.H > b.H+1 {
		t.Errorf("line is %v tall under a %v tall button", r.H, b.H)
	}
}

// A legend's block-start margin does not move it, and align places it along
// the inline axis (HTML Standard section 15.3.13).
func TestFieldsetLegendMarginAndAlign(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><fieldset id=f style="margin:0;width:300px"><legend id=l style="margin:10px 6px;align:right" align=right>L</legend>X</fieldset></body>`, 400, 300)
	f, l := rectOf(t, p, "f"), rectOf(t, p, "l")
	if !near(l.Y, f.Y) {
		t.Errorf("legend y = %v, fieldset y = %v", l.Y, f.Y)
	}
	// content box right edge: 14 (border 2, padding 12) + 300
	if want := 14 + 300 - 6 - l.W; !near(l.X, want) {
		t.Errorf("legend x = %v, want %v", l.X, want)
	}
}

// A listbox with no options still reserves its rows, without the padding that
// options carry.
func TestEmptyListboxHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><select id=s size=4 style="font:13.3333px Liberation Sans"></select><select id=t size=4 style="font:13.3333px Liberation Sans"><option>a</option></select></body>`, 400, 300)
	if a, b := rectOf(t, p, "s"), rectOf(t, p, "t"); !near(b.H-a.H, 4) {
		t.Errorf("empty %v, with an option %v", a.H, b.H)
	}
}
