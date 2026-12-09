package onerender

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestEasingFormulas(t *testing.T) {
	cases := []struct {
		src  string
		x    float64
		want float64
	}{
		{"linear", 0.3, 0.3},
		{"ease", 0.5, 0.80240},
		{"ease-in", 0.5, 0.31536},
		{"ease-out", 0.5, 0.68464},
		{"ease-in-out", 0.25, 0.12916},
		{"cubic-bezier(0, 0, 1, 1)", 0.37, 0.37},
		{"steps(4)", 0.5, 0.5},
		{"steps(4)", 0.49, 0.25},
		{"steps(4, jump-start)", 0.01, 0.25},
		{"steps(4, jump-both)", 0, 0.2},
		{"steps(3, jump-none)", 0.5, 0.5},
		{"step-start", 0.2, 1},
		{"step-end", 0.99, 0},
		{"linear(0, 0.5 25%, 1)", 0.25, 0.5},
		{"linear(0, 1)", 0.75, 0.75},
	}
	for _, c := range cases {
		e, ok := ParseEasing(c.src)
		if !ok {
			t.Fatalf("%q does not parse", c.src)
		}
		if got := e.At(c.x, false); math.Abs(got-c.want) > 1e-4 {
			t.Errorf("%s at %v = %v, want %v", c.src, c.x, got, c.want)
		}
	}
	for _, bad := range []string{"", "cubic-bezier(2, 0, 1, 1)", "steps(0)", "steps(1, jump-none)", "linear()", "ease-ish", "steps(2, jump-end", "cubic-bezier(0,0,1)"} {
		if _, ok := ParseEasing(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestMixValues(t *testing.T) {
	c := animCtx{u: unitCtx{fs: 16, rootFs: 16, vw: 1000, vh: 800}, cur: "rgb(0, 0, 0)"}
	cases := []struct {
		prop, a, b, want string
		x                float64
	}{
		{"width", "10px", "30px", "20px", 0.5},
		{"width", "10px", "50%", "calc(25% + 5px)", 0.5},
		{"opacity", "0", "1", "0.25", 0.25},
		{"background-color", "rgb(255, 0, 0)", "rgb(0, 0, 255)", "rgb(128, 0, 128)", 0.5},
		{"background-color", "rgba(255, 0, 0, 0)", "rgb(0, 0, 255)", "rgba(0, 0, 255, 0.5)", 0.5},
		{"transform", "translate(0px, 0px)", "translate(100px, 0px)", "translate(25px, 0px)", 0.25},
		{"transform", "none", "rotate(90deg)", "rotate(45deg)", 0.5},
		{"clip-path", "inset(0px)", "inset(10px)", "inset(5px)", 0.5},
		// path() mixes number by number when the commands agree (CSS Shapes 2).
		{"clip-path", "path(nonzero, 'M20,20h60 v60 h-60z')", "path(nonzero, 'M50,50h50 v50 h-50z')", "path(nonzero, 'M35 35 h55 v55 h-55 z')", 0.5},
		{"z-index", "0", "10", "5", 0.5},
		// A min() or max() with a percentage mixes as a weighted sum (CSS
		// Values 4 section 10.9).
		{"left", "min(10px, 5%)", "max(20px, 10%)", "calc(0.75 * min(10px, 5%) + 0.25 * max(20px, 10%))", 0.25},
		{"left", "10px", "clamp(1px, 10%, 20px)", "calc(0.5 * 10px + 0.5 * clamp(1px, 10%, 20px))", 0.5},
	}
	for _, k := range cases {
		got, ok := mixValues(k.prop, k.a, k.b, k.x, c)
		if !ok || got != k.want {
			t.Errorf("%s %s -> %s at %v = %q (%v), want %q", k.prop, k.a, k.b, k.x, got, ok, k.want)
		}
	}
	// Paths with different commands, or a different fill rule, do not mix.
	for _, pair := range [][2]string{{"path('M0,0h10z')", "path('M0,0v10z')"}, {"path(evenodd, 'M0,0h10z')", "path('M0,0h10z')"}} {
		if _, ok := mixValues("clip-path", pair[0], pair[1], 0.5, c); ok {
			t.Errorf("%s mixed with %s", pair[0], pair[1])
		}
	}
	// A colour written in OKLCH mixes in OKLab and is written as oklab().
	got, ok := mixValues("background-color", "oklch(70% 0.2 30)", "oklch(70% 0.2 250)", 0, c)
	if !ok || !strings.HasPrefix(got, "oklab(0.7 0.173205") {
		t.Errorf("oklch mix at 0 = %q", got)
	}
	// A min() with no percentage is not interpolated as math.
	if _, ok := mixValues("left", "min(10px, 20px)", "max(20px, 30px)", 0.5, c); ok {
		t.Error("math without a percentage mixed")
	}
	// Values of different types do not mix.
	if _, ok := mixValues("width", "10px", "auto", 0.5, c); ok {
		t.Error("a length mixed with auto")
	}
}

// eventLog plays a page and records the transition and animation events.
func animEventLog(t *testing.T, src string, times []float64, edit func(p *Page, ms float64)) []string {
	t.Helper()
	p := animTestPage(t, src)
	var log []string
	var now float64
	p.SetEventObserver(func(ev *Event) {
		switch ev.Type {
		case "transitionrun", "transitionstart", "transitionend", "transitioncancel":
			log = append(log, fmt.Sprintf("%v %s %s %.2g", now, ev.Type, ev.PropertyName, ev.ElapsedTime))
		case "animationstart", "animationiteration", "animationend", "animationcancel":
			log = append(log, fmt.Sprintf("%v %s %s %.2g", now, ev.Type, ev.AnimationName, ev.ElapsedTime))
		}
	})
	for _, ms := range times {
		now = ms
		p.SetTime(ms)
		if edit != nil {
			edit(p, ms)
		}
	}
	return log
}

func TestAnimationEventOrder(t *testing.T) {
	src := `<style>@keyframes k{from{left:0}to{left:10px}} #a{position:absolute;animation:k 1s linear 500ms 2}</style><div id=a></div>`
	got := animEventLog(t, src, []float64{0, 400, 600, 1600, 2600, 4000}, nil)
	want := []string{
		"600 animationstart k 0",
		"1600 animationiteration k 1",
		"2600 animationend k 2",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events\n got %q\nwant %q", got, want)
	}
}

func TestTransitionEventsAndReversal(t *testing.T) {
	src := `<style>#a{position:absolute;left:0;transition:left 1s linear} #a.go{left:100px}</style><div id=a></div>`
	p := animTestPage(t, src)
	var log []string
	var now float64
	p.SetEventObserver(func(ev *Event) {
		if strings.HasPrefix(ev.Type, "transition") {
			log = append(log, fmt.Sprintf("%v %s %.2g", now, ev.Type, ev.ElapsedTime))
		}
	})
	a := byID(t, p, "a")
	setClass := func(c string) {
		doc := p.doc
		el := doc.DocumentElement().LastChild().FirstChild()
		ed := doc.Edit()
		if err := ed.SetAttribute(el, "class", c); err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
	}
	left := func() float64 { p.Layout(); r, _ := p.BoundingClientRect(a); return r.X }
	now = 0
	p.SetTime(0)
	setClass("go")
	now = 250
	p.SetTime(250)
	if got := left(); math.Abs(got-25) > 1e-6 {
		t.Fatalf("a quarter in, left = %v", got)
	}
	// Reversing at 250 ms shortens the way back to the time already spent
	// (CSS Transitions 1 section 3: reversing-adjusted start).
	setClass("")
	now = 375
	p.SetTime(375)
	if got := left(); math.Abs(got-12.5) > 1e-6 {
		t.Fatalf("half way back, left = %v, want 12.5", got)
	}
	now = 600
	p.SetTime(600)
	if got := left(); got != 0 {
		t.Fatalf("after the reversed transition left = %v", got)
	}
	// The reversed transition runs 250 ms, so it ends at 500; the clock
	// reached it at 600.
	want := "0 transitionrun 0|0 transitionstart 0|250 transitioncancel 0.25|250 transitionrun 0|250 transitionstart 0|600 transitionend 0.25"
	if got := strings.Join(log, "|"); got != want {
		t.Fatalf("events\n got %s\nwant %s", got, want)
	}
}

// Playing the same history twice gives the same values and events.
func TestAnimationDeterministic(t *testing.T) {
	run := func() string {
		return strings.Join(animEventLog(t, animPage, []float64{0, 100, 700, 1300, 2500}, nil), "|") + fmt.Sprint(func() []float64 {
			p := animTestPage(t, animPage)
			p.SetTime(777)
			r, _ := p.BoundingClientRect(byID(t, p, "d"))
			return []float64{r.W, r.X}
		}())
	}
	if a, b := run(), run(); a != b {
		t.Fatalf("two runs differ:\n%s\n%s", a, b)
	}
}

func FuzzParseEasing(f *testing.F) {
	for _, s := range []string{"ease", "cubic-bezier(.1,.7,1,.1)", "steps(4, jump-both)", "linear(0, 0.25 75%, 1 25%)", "steps(", "linear(1e999)", "cubic-bezier(0,1e308,1,-1e308)"} {
		f.Add(s, 0.5)
	}
	f.Fuzz(func(t *testing.T, s string, x float64) {
		e, ok := ParseEasing(s)
		if !ok {
			return
		}
		a := e.At(x, false)
		b := e.At(x, false)
		if a != b && !(math.IsNaN(a) && math.IsNaN(b)) {
			t.Fatal("At is not deterministic")
		}
		if !math.IsNaN(x) && !math.IsInf(x, 0) && x >= 0 && x <= 1 && !math.IsInf(e.At(x, true), 0) {
			_ = e.String()
		}
	})
}

// FuzzKeyframes feeds keyframes, timing and a clock to the engine: no panic,
// and the patched list agrees with a full paint of the same time.
func FuzzKeyframes(f *testing.F) {
	f.Add("transform:translateX(0)", "transform:translateX(50px) rotate(10deg)", "1s linear", 300.0)
	f.Add("opacity:0", "opacity:1", "2s ease-in-out 1s infinite alternate", 2500.0)
	f.Add("width:10px;color:red", "width:50%;color:oklch(1 1 1)", "500ms steps(3) both", 100.0)
	f.Add("translate:1px 2px;scale:2", "rotate:1e9deg;scale:-3", "1e9s cubic-bezier(0,2,1,-1) -5s 1e9", 1e12)
	f.Fuzz(func(t *testing.T, from, to, timing string, ms float64) {
		if math.IsNaN(ms) || math.IsInf(ms, 0) || len(from)+len(to)+len(timing) > 400 {
			return
		}
		src := "<style>@keyframes k{from{" + from + "}to{" + to + "}} #a{position:absolute;width:40px;height:20px;animation:k " + timing + "}</style><div id=a></div>"
		p, q := fuzzPage(t, src, 300, 200), fuzzPage(t, src, 300, 200)
		if p == nil || q == nil {
			return
		}
		p.Layout()
		q.Layout()
		l := NewDisplayList()
		if p.Paint(l, PaintOptions{}) != nil {
			return
		}
		for _, at := range []float64{ms / 3, ms / 2, ms} {
			p.SetTime(at)
			if p.PatchAnimations(l, nil) {
				if err := p.Paint(l, PaintOptions{}); err != nil {
					return
				}
			}
			q.SetTime(at)
			full := NewDisplayList()
			if q.Paint(full, PaintOptions{}) != nil {
				return
			}
			if !listsClose(t, l, full) {
				t.Fatalf("patched list differs from a full paint at %v", at)
			}
		}
	})
}

// A change of a pseudo-element's style starts a transition on it, and the
// events name the owner as target with the pseudo-element (CSS Transitions 1
// section 2 and the TransitionEvent pseudoElement member).
func TestTransitionOnPseudoElement(t *testing.T) {
	src := `<style>#a::before{content:"";display:block;width:100px;height:10px;transition:width 1s linear} #a.go::before{width:200px}</style><div id=a></div>`
	p := animTestPage(t, src)
	var log []string
	p.SetEventObserver(func(ev *Event) {
		if strings.HasPrefix(ev.Type, "transition") {
			log = append(log, fmt.Sprintf("%s %s %q", ev.Type, ev.PropertyName, ev.PseudoElement))
		}
	})
	a := byID(t, p, "a")
	p.SetTime(0)
	doc := p.doc
	el := doc.DocumentElement().LastChild().FirstChild()
	ed := doc.Edit()
	if err := ed.SetAttribute(el, "class", "go"); err != nil {
		t.Fatal(err)
	}
	cs := ed.Commit()
	if _, err := p.Update(cs.New, cs); err != nil {
		t.Fatal(err)
	}
	p.SetTime(500)
	p.Layout()
	if v, ok := p.ResolvedValue(a, "::before", "width"); !ok || v != "150px" {
		t.Fatalf("half way, width = %q (%v)", v, ok)
	}
	p.SetTime(1000)
	if v, _ := p.ResolvedValue(a, "::before", "width"); v != "200px" {
		t.Fatalf("at the end, width = %q", v)
	}
	want := `transitionrun width "::before"|transitionstart width "::before"|transitionend width "::before"`
	if got := strings.Join(log, "|"); got != want {
		t.Fatalf("events\n got %s\nwant %s", got, want)
	}
}

// A registered custom property animates by its syntax, and the properties
// that read it with var() follow it (CSS Properties and Values API 1).
func TestRegisteredCustomPropertyAnimation(t *testing.T) {
	src := `<style>
@property --x{syntax:"<length>";inherits:false;initial-value:0px}
@property --n{syntax:"<number>";inherits:false;initial-value:0}
@property --c{syntax:"<color>";inherits:false;initial-value:red}
@keyframes kx{from{--x:0px}to{--x:100px}}
@keyframes kn{from{--n:0}to{--n:10}}
@keyframes kc{from{--c:red}to{--c:blue}}
#a{animation:kx 1s linear both;width:var(--x);height:5px}
#b{animation:kn 1s linear both;opacity:calc(var(--n) / 10)}
#c{animation:kc 1s linear both;background-color:var(--c)}
</style><div id=a></div><div id=b></div><div id=c></div>`
	p := animTestPage(t, src)
	p.SetTime(250)
	p.Layout()
	get := func(id, prop string) string {
		v, ok := p.ResolvedValue(byID(t, p, id), "", prop)
		if !ok {
			t.Fatalf("%s %s: no value", id, prop)
		}
		return v
	}
	for _, k := range [][3]string{
		{"a", "--x", "25px"}, {"a", "width", "25px"},
		{"b", "--n", "2.5"}, {"b", "opacity", "0.25"},
		{"c", "background-color", "rgb(191, 0, 64)"},
	} {
		if got := get(k[0], k[1]); got != k[2] {
			t.Errorf("%s %s = %q, want %q", k[0], k[1], got, k[2])
		}
	}
	// The box follows the animated width.
	r, _ := p.BoundingClientRect(byID(t, p, "a"))
	if r.W != 25 {
		t.Errorf("box width = %v, want 25", r.W)
	}
}

// An unregistered custom property does not interpolate: it flips halfway
// between two keyframes, and the properties that read it follow (CSS
// Properties and Values API 1 section 2.1, CSS Animations 1 section 3).
func TestUnregisteredCustomPropertyIsDiscrete(t *testing.T) {
	p := animTestPage(t, `<style>
@keyframes k{from{--y:0px}to{--y:100px}}
#a{animation:k 1s linear both;width:var(--y);height:5px}
</style><div id=a></div>`)
	for _, c := range []struct {
		at         float64
		prop, want string
	}{{250, "--y", "0px"}, {250, "width", "0px"}, {500, "--y", "100px"}, {750, "width", "100px"}} {
		p.SetTime(c.at)
		p.Layout()
		if v, _ := p.ResolvedValue(byID(t, p, "a"), "", c.prop); v != c.want {
			t.Errorf("t=%v %s = %q, want %q", c.at, c.prop, v, c.want)
		}
	}
}

// Keyframe animations run on generated boxes. The delay list is shorter than
// the name list, so it repeats: both animations start 50s in, and the one
// that has keyframes is halfway through its 100s.
func TestKeyframeAnimationRunsOnPseudoElement(t *testing.T) {
	src := `<style>#a::after{content:"";display:block;width:10px;height:10px;background:red;animation:nothing 50s linear infinite,bg 100s step-end infinite;animation-play-state:paused;animation-delay:inherit}@keyframes bg{50%{background:green}}</style><div id=a style="animation-delay:-50s"></div>`
	p := newTestPage(t, src, 100, 100)
	p.SetTime(0)
	if v, ok := p.ResolvedValue(byID(t, p, "a"), "::after", "background-color"); !ok || v != "rgb(0, 128, 0)" {
		t.Fatalf("background of ::after = %q, want rgb(0, 128, 0)", v)
	}
}
