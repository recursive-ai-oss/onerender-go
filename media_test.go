package onerender

import "testing"

const mediaHTML = `<style>
:root{color-scheme:light dark}
#a{width:50px;height:20px;background:light-dark(#fff,#123)}
@media (prefers-color-scheme:dark){#a{color:red}}
@media (prefers-reduced-motion:reduce){#a{margin-left:9px}}
@media (prefers-contrast:more){#a{border:3px solid}}
@media (forced-colors:active){#a{padding:4px}}
@media (hover:none){#a{margin-top:11px}}
</style><body style="margin:0"><div id=a>x</div><input id=t value=v><input type=checkbox checked>`

func mediaPage(t *testing.T, m *MediaFeatures) *Page {
	p := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), Media: m})
	if err := p.LoadDocument(parseHTML(t, mediaHTML)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	return p
}

// SetMedia gives what a page made with the same features gives.
func TestSetMediaEqualsFreshPage(t *testing.T) {
	envs := []MediaFeatures{
		{DarkScheme: true},
		{ReducedMotion: true, Contrast: ContrastMore, NoHover: true},
		{ForcedColors: true, DarkScheme: true, ReducedData: true},
	}
	p := mediaPage(t, nil)
	base := dumpList(p)
	for i, m := range envs {
		p.SetMedia(m)
		want := dumpList(mediaPage(t, &m))
		if got := dumpList(p); got != want {
			t.Fatalf("environment %d: SetMedia differs from a fresh page\n got %.300s\nwant %.300s", i, got, want)
		}
		if want == base {
			t.Fatalf("environment %d changed nothing", i)
		}
	}
	p.SetMedia(MediaFeatures{})
	if dumpList(p) != base {
		t.Fatal("returning to the defaults does not restore the page")
	}
}

func TestMatchMediaFollowsEnvironment(t *testing.T) {
	p := mediaPage(t, nil)
	w := matchMedia(t, p, "(prefers-color-scheme: dark)")
	narrow := matchMedia(t, p, "(max-width: 250px)")
	bad := matchMedia(t, p, "(((")
	if w.Matches() || narrow.Matches() || bad.Matches() {
		t.Fatal("initial answers")
	}
	var flips []bool
	w.OnChange(func(m bool) { flips = append(flips, m) })
	p.SetMedia(MediaFeatures{DarkScheme: true})
	p.SetMedia(MediaFeatures{DarkScheme: true, ReducedData: true}) // no flip
	if !w.Matches() || len(flips) != 1 || !flips[0] {
		t.Fatalf("flips %v", flips)
	}
	p.SetViewport(200, 200)
	if !narrow.Matches() {
		t.Fatal("viewport change not seen")
	}
	w.Close()
	p.SetMedia(MediaFeatures{})
	if len(flips) != 1 {
		t.Fatal("closed watch fired")
	}
}

func TestSetMediaKeepsPageState(t *testing.T) {
	p := mediaPage(t, nil)
	id := byID(t, p, "t")
	p.Focus(id, FocusOptions{})
	p.SetValue(id, "typed")
	p.SetMedia(MediaFeatures{DarkScheme: true})
	if p.Focused() != id {
		t.Fatal("focus lost")
	}
	if st, _ := p.State(id); st.Value != "typed" {
		t.Fatalf("value %q", st.Value)
	}
}
