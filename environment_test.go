package onerender

import (
	"math/rand"
	"testing"
)

const envPage = `<style>
body{margin:0}
#bar{padding:env(safe-area-inset-top, 3px) env(safe-area-inset-right, 4px) env(safe-area-inset-bottom) env(safe-area-inset-left);height:20px}
#fb{margin-left:env(unknown-name, 7px);height:10px}
#cl{width:calc(100px + env(safe-area-inset-left));height:10px}
#cp{--pad: env(keyboard-inset-bottom);padding-bottom:var(--pad);height:5px}
#kid{height:5px}
.g::before{content:"";display:block;width:env(safe-area-inset-left);height:6px}
#plain{width:50px;height:10px}
</style>
<div id=bar>x</div><div id=fb></div><div id=cl></div><div id=cp><div id=kid></div></div><div id=t class=g></div><div id=t2 class=g></div><div id=plain></div><input id=in value=abc>`

func envPageWith(t *testing.T, env map[string]string) *Page {
	t.Helper()
	p := NewPage(Options{Width: 300, Height: 400, Fonts: loadTestFonts(t), Environment: env})
	if err := p.LoadDocument(parseHTML(t, envPage)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

// CSS Environment Variables 1 section 2: env() takes the host's value, the
// user agent's initial value for its own variables and the fallback for a name
// nothing defines.
func TestEnvironmentOptionReachesLayout(t *testing.T) {
	p := envPageWith(t, map[string]string{"safe-area-inset-top": "24px", "safe-area-inset-left": "11px", "keyboard-inset-bottom": "280px"})
	if r := rectOf(t, p, "bar"); r.H != 24+20 {
		t.Errorf("bar height %v, want 44 (24px top padding, 0px bottom, 20px content)", r.H)
	}
	if r := rectOf(t, p, "fb"); r.X != 7 {
		t.Errorf("unknown name: fallback margin gave x %v, want 7", r.X)
	}
	if r := rectOf(t, p, "cl"); r.W != 111 {
		t.Errorf("calc with env width %v, want 111", r.W)
	}
	if r := rectOf(t, p, "cp"); r.H != 285 {
		t.Errorf("custom property holding env(): height %v, want 285", r.H)
	}
	for _, id := range []string{"t", "t2"} {
		if r := rectOf(t, p, id); r.H != 6 {
			t.Errorf("%s: generated content height %v, want 6", id, r.H)
		}
	}
	def := envPageWith(t, nil)
	if r := rectOf(t, def, "bar"); r.H != 20 {
		t.Errorf("default: bar height %v, want 20 (a defined 0px beats the fallback)", r.H)
	}
}

// Setting the values later gives the page a fresh page's geometry and display
// list, whatever the order of the changes, and keeps the document's state.
func TestSetEnvironmentEqualsFreshPage(t *testing.T) {
	names := []string{"safe-area-inset-top", "safe-area-inset-right", "safe-area-inset-bottom", "safe-area-inset-left", "keyboard-inset-bottom", "unrelated"}
	vals := []string{"0px", "5px", "13px", "24px", "2em", "280px"}
	seeds := 20
	if testing.Short() {
		seeds = 6
	}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		inc := envPageWith(t, nil)
		inc.Focus(byID(t, inc, "in"), FocusOptions{})
		focused := inc.Focused()
		for step := 0; step < 6; step++ {
			env := map[string]string{}
			for i := r.Intn(5); i > 0; i-- {
				env[names[r.Intn(len(names))]] = vals[r.Intn(len(vals))]
			}
			inc.SetEnvironment(env)
			inc.Layout()
			fresh := envPageWith(t, env)
			fresh.Focus(byID(t, fresh, "in"), FocusOptions{})
			fresh.Layout()
			if a, b := dumpList(inc), dumpList(fresh); a != b {
				t.Fatalf("seed %d step %d, env %v: incremental differs from a fresh page:\n%s", seed, step, env, firstDiff(b, a))
			}
			for _, id := range []string{"bar", "fb", "cl", "cp", "kid", "t", "t2", "plain", "in"} {
				if a, b := rectOf(t, inc, id), rectOf(t, fresh, id); a != b {
					t.Fatalf("seed %d step %d: %s is %v, fresh %v", seed, step, id, a, b)
				}
			}
			if inc.Focused() != focused {
				t.Fatalf("focus lost")
			}
		}
	}
}

// Only what reads env() is styled again: a page without it does no layout.
func TestSetEnvironmentWithoutEnvDoesNothing(t *testing.T) {
	p := newTestPage(t, `<div id=a style="width:50px;height:10px">x</div>`, 300, 200)
	p.Layout()
	n := p.layouts
	before := dumpList(p)
	if p.SetEnvironment(map[string]string{"safe-area-inset-top": "24px"}) {
		t.Error("a page that writes no env() reported a change")
	}
	if p.tree.dirty {
		t.Error("the page is dirty")
	}
	p.Layout()
	if p.layouts != n || dumpList(p) != before {
		t.Errorf("layouts %d -> %d, or the display list changed", n, p.layouts)
	}
	if got := p.Environment()["safe-area-inset-top"]; got != "24px" {
		t.Errorf("Environment() = %v", p.Environment())
	}
}

// A variable the page does not read leaves the elements that read others alone.
func TestSetEnvironmentOtherNameDoesNothing(t *testing.T) {
	p := envPageWith(t, nil)
	n := p.layouts
	if p.SetEnvironment(map[string]string{"viewport-segment-width 0 0": "10px"}) {
		t.Error("an unread variable reported a change")
	}
	p.Layout()
	if p.layouts != n {
		t.Errorf("layouts %d -> %d", n, p.layouts)
	}
}

func TestEnvironmentFrame(t *testing.T) {
	frame := `<style>#e{height:env(safe-area-inset-top)}</style><div id=e></div>`
	src := `<iframe id=f srcdoc="` + frame + `" style="width:100px;height:100px;border:0"></iframe>`
	p := newTestPage(t, src, 300, 200)
	p.SetEnvironment(map[string]string{"safe-area-inset-top": "30px"})
	fp := p.FrameDocument(byID(t, p, "f"))
	if fp == nil {
		t.Fatal("no frame page")
	}
	if r := rectOf(t, fp, "e"); r.H != 30 {
		t.Errorf("frame height %v, want 30", r.H)
	}
}
