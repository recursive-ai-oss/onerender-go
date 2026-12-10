package onerender

import (
	"errors"
	"testing"
)

const vtPage = `<style>body{margin:0}
#a{position:absolute;left:10px;top:20px;width:100px;height:50px;view-transition-name:box}
#a.moved{left:210px;top:120px;width:200px;height:80px}
#gone{position:absolute;left:0;top:300px;width:30px;height:30px;view-transition-name:old-only}
#gone.off{display:none}</style><div id=a></div><div id=gone></div>`

func vtVal(tb testing.TB, p *Page, pseudo, prop string) string {
	tb.Helper()
	v, _ := p.ResolvedValue(p.tree.root, pseudo, prop)
	return v
}

func TestViewTransitionMovesGroup(t *testing.T) {
	p := animTestPage(t, vtPage)
	p.SetTime(1000)
	vt := p.StartViewTransition(func() error {
		motionSetAttr(t, p, "a", "class", "moved")
		motionSetAttr(t, p, "gone", "class", "off")
		return nil
	}, ViewTransitionOptions{})
	if vt.State() != ViewTransitionRunning {
		t.Fatalf("state %v err %v", vt.State(), vt.Err())
	}
	if got := vt.Names(); len(got) != 3 || got[0] != "root" || got[1] != "box" || got[2] != "old-only" {
		t.Fatalf("names %v", got)
	}
	if !p.Animating() {
		t.Error("not animating")
	}
	g := "view-transition-group(box)"
	check := func(ms float64, tf, w string) {
		p.SetTime(ms)
		if got := vtVal(t, p, g, "transform"); got != tf {
			t.Errorf("t=%v transform %q, want %q", ms, got, tf)
		}
		if got := vtVal(t, p, g, "width"); got != w {
			t.Errorf("t=%v width %q, want %q", ms, got, w)
		}
	}
	check(1000, "matrix(1, 0, 0, 1, 10, 20)", "100px")
	p.SetTime(1125)
	if got := vtVal(t, p, "view-transition-old(box)", "opacity"); got == "1" || got == "0" {
		t.Errorf("old opacity mid-transition = %q", got)
	}
	check(1249.999999, "matrix(1, 0, 0, 1, 210, 120)", "200px")
	if got := vtVal(t, p, "::view-transition-new(old-only)", "opacity"); got != "" {
		t.Errorf("a name with no new state has a new image: %q", got)
	}
	p.SetTime(1250)
	if vt.State() != ViewTransitionFinished || p.Animating() || p.ViewTransition() != nil {
		t.Errorf("state after the animations: %v", vt.State())
	}
}

func TestViewTransitionSkips(t *testing.T) {
	p := animTestPage(t, vtPage)
	want := errors.New("boom")
	vt := p.StartViewTransition(func() error { return want }, ViewTransitionOptions{})
	if vt.State() != ViewTransitionSkipped || !errors.Is(vt.Err(), want) {
		t.Errorf("update error: %v %v", vt.State(), vt.Err())
	}
	p2 := animTestPage(t, `<style>.n{view-transition-name:x}</style><div class=n></div><div class=n></div>`)
	if vt := p2.StartViewTransition(nil, ViewTransitionOptions{}); !errors.Is(vt.Err(), ErrViewTransitionDuplicateName) {
		t.Errorf("duplicate names: %v", vt.Err())
	}
	vt1 := p.StartViewTransition(nil, ViewTransitionOptions{})
	vt2 := p.StartViewTransition(nil, ViewTransitionOptions{})
	if vt1.State() != ViewTransitionSkipped || vt2.State() != ViewTransitionRunning {
		t.Errorf("replaced: %v %v", vt1.State(), vt2.State())
	}
	vt2.Skip()
	if p.ViewTransition() != nil {
		t.Error("skipped transition still active")
	}
}

// A rule on the pseudo-elements replaces the user agent's animation, and the
// types of the transition select rules.
func TestViewTransitionAuthoredStyle(t *testing.T) {
	p := animTestPage(t, `<style>@keyframes out{to{opacity:0.5}}
:root::view-transition-old(root){animation:out 1s linear both}
:root:active-view-transition-type(slow)::view-transition-new(root){animation-duration:2s;animation-timing-function:linear}
#a{view-transition-name:n}</style><div id=a></div>`)
	p.SetTime(0)
	vt := p.StartViewTransition(nil, ViewTransitionOptions{Types: []string{"slow"}})
	p.SetTime(500)
	if got := vtVal(t, p, "view-transition-old(root)", "opacity"); got != "0.75" {
		t.Errorf("authored keyframes: old opacity %q", got)
	}
	if got := vtVal(t, p, "view-transition-new(root)", "opacity"); got != "0.25" {
		t.Errorf("typed rule: new opacity %q", got)
	}
	_ = vt
}
