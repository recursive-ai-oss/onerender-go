package onerender

import (
	"math"
	"strings"
	"testing"
)

// No transition starts on a property a CSS animation is applying, and a
// running one is cancelled (CSS Transitions 1 section 3).
func TestAnimationSuppressesTransition(t *testing.T) {
	src := `<style>@keyframes s{from{left:0}to{left:200px}}
#a{position:absolute;left:0;transition:left 1s linear}
#a.go{left:100px} #a.anim{animation:s 2s linear}
#b{position:absolute;left:0;animation:s 2s linear;transition:left 1s linear} #b.go{left:100px}</style><div id=a></div><div id=b></div>`
	p := animTestPage(t, src)
	var log []string
	p.SetEventObserver(func(ev *Event) {
		if strings.HasPrefix(ev.Type, "transition") {
			log = append(log, ev.Type)
		}
	})
	setClass := func(el int, c string) {
		doc := p.doc
		n := doc.DocumentElement().LastChild().FirstChild()
		for i := 0; i < el; i++ {
			n = n.NextSibling()
		}
		ed := doc.Edit()
		if err := ed.SetAttribute(n, "class", c); err != nil {
			t.Fatal(err)
		}
		cs := ed.Commit()
		if _, err := p.Update(cs.New, cs); err != nil {
			t.Fatal(err)
		}
	}
	left := func(id string) float64 { p.Layout(); r, _ := p.BoundingClientRect(byID(t, p, id)); return r.X }
	p.SetTime(0)
	setClass(0, "go") // a transition starts on a
	p.SetTime(250)
	if got := left("a"); math.Abs(got-25) > 1e-6 {
		t.Fatalf("a quarter in, left = %v", got)
	}
	setClass(0, "go anim") // an animation now applies to left: the transition is cancelled
	p.SetTime(750)
	if got := left("a"); math.Abs(got-50) > 1e-6 {
		t.Fatalf("the animation 500 ms in, left = %v, want 50", got)
	}
	// b animates left from the start: changing its left starts no transition.
	setClass(1, "go")
	p.SetTime(1000)
	if want := "transitionrun|transitionstart|transitioncancel"; strings.Join(log, "|") != want {
		t.Fatalf("events %s, want %s", strings.Join(log, "|"), want)
	}
}
