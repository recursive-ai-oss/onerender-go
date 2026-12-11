package onerender

import (
	"strings"
	"testing"
)

const forcedHTML = `<body style="margin:0"><style>
#a{width:50px;height:20px;color:red;background:#fe0;box-shadow:0 0 4px #000}
#k{forced-color-adjust:none;color:red;background:#fe0;height:10px}
#drag{app-region:drag;position:absolute;left:0;top:0;width:200px;height:30px}
#nodrag{app-region:no-drag;position:absolute;left:10px;top:5px;width:40px;height:20px}
#plain{position:absolute;left:0;top:100px;width:50px;height:50px}
</style><div id=a>x</div><div id=k>y</div><div id=drag></div><div id=nodrag></div><div id=plain></div>
<button id=b style="position:absolute;top:60px">go</button><input id=t value=v style="position:absolute;top:60px;left:100px">
<input id=c type=checkbox checked style="position:absolute;top:90px;left:100px">`

func forcedPage(t *testing.T, m MediaFeatures) *Page {
	p := newTestPage(t, forcedHTML, 300, 200)
	p.SetMedia(m)
	p.Layout()
	return p
}

func resolved(t *testing.T, p *Page, id, prop string) string {
	t.Helper()
	v, ok := p.ResolvedValue(byID(t, p, id), "", prop)
	if !ok {
		t.Fatalf("no %s on %s", prop, id)
	}
	return v
}

// Forced colors mode computes author colours to system colours, except for an
// element that opts out.
func TestForcedColorsComputesSystemColors(t *testing.T) {
	p := forcedPage(t, MediaFeatures{})
	if got := resolved(t, p, "a", "color"); got != "rgb(255, 0, 0)" {
		t.Fatalf("without forced colors: %s", got)
	}
	p.SetMedia(MediaFeatures{ForcedColors: true})
	if got := resolved(t, p, "a", "color"); got != "rgb(0, 0, 0)" {
		t.Fatalf("forced color: %s", got)
	}
	if got := resolved(t, p, "a", "box-shadow"); got != "none" {
		t.Fatalf("forced shadow: %s", got)
	}
	if got := resolved(t, p, "k", "color"); got != "rgb(255, 0, 0)" {
		t.Fatalf("forced-color-adjust none: %s", got)
	}
	p.SetMedia(MediaFeatures{ForcedColors: true, DarkScheme: true})
	if got := resolved(t, p, "a", "color"); got != "rgb(255, 255, 255)" {
		t.Fatalf("dark palette: %s", got)
	}
}

// The host's palette replaces the emulation palette, and a SetMedia to the
// same features is a no-op while one that changes only a colour is not.
func TestSystemColorsFromHost(t *testing.T) {
	p := forcedPage(t, MediaFeatures{ForcedColors: true, SystemColors: map[string]string{"CanvasText": "#102030"}})
	if got := resolved(t, p, "a", "color"); got != "rgb(16, 32, 48)" {
		t.Fatalf("host palette: %s", got)
	}
	p.SetMedia(MediaFeatures{ForcedColors: true, SystemColors: map[string]string{"canvastext": "#102030"}})
	p.SetMedia(MediaFeatures{ForcedColors: true, SystemColors: map[string]string{"CanvasText": "#304050"}})
	if got := resolved(t, p, "a", "color"); got != "rgb(48, 64, 80)" {
		t.Fatalf("changed palette: %s", got)
	}
	// Without forced colors the palette still answers system colour keywords.
	q := forcedPage(t, MediaFeatures{SystemColors: map[string]string{"Canvas": "#010203"}})
	q.Tree()
	if got := resolved(t, q, "a", "color"); got != "rgb(255, 0, 0)" {
		t.Fatalf("author colour changed without forced colors: %s", got)
	}
}

// SetMedia with forced colors equals a page made with them, display list and all.
func TestForcedColorsSetMediaEqualsFreshPage(t *testing.T) {
	m := MediaFeatures{ForcedColors: true, SystemColors: map[string]string{"ButtonFace": "#ddeeff"}}
	p := forcedPage(t, MediaFeatures{})
	base := dumpList(p)
	p.SetMedia(m)
	fresh2 := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t), Media: &m})
	if err := fresh2.LoadDocument(parseHTML(t, forcedHTML)); err != nil {
		t.Fatal(err)
	}
	fresh2.Layout()
	if got, want := dumpList(p), dumpList(fresh2); got != want {
		t.Fatalf("SetMedia differs from a fresh page\n got %.300s\nwant %.300s", got, want)
	}
	if dumpList(p) == base {
		t.Fatal("forced colors changed nothing")
	}
}

// Native controls draw with the host's system colours in forced colors mode.
func TestForcedColorsNativeControls(t *testing.T) {
	m := MediaFeatures{ForcedColors: true, SystemColors: map[string]string{"ButtonFace": "#ddeeff", "Highlight": "#ff00aa"}}
	p := forcedPage(t, m)
	list := dumpList(p)
	// ButtonFace fills the button and Highlight fills the checked box.
	for _, want := range []string{"{0.8666667 0.93333334 1 1}", "{1 0 0.6666667 1}"} {
		if !strings.Contains(list, want) {
			t.Fatalf("display list holds no colour %s:\n%.1500s", want, list)
		}
	}
	off := forcedPage(t, MediaFeatures{})
	if dumpList(off) == list {
		t.Fatal("forced colors do not change the controls")
	}
}

// The app-region at a point is the last region in tree order that holds it.
func TestGetAppRegion(t *testing.T) {
	p := forcedPage(t, MediaFeatures{})
	for _, c := range []struct {
		x, y float64
		want AppRegion
	}{
		{100, 10, AppRegionDrag},
		{20, 10, AppRegionNoDrag},
		{49.5, 24.5, AppRegionNoDrag},
		{60, 10, AppRegionDrag},
		{20, 100, AppRegionNone},
		{-1, 10, AppRegionNone},
		{1000, 10, AppRegionNone},
	} {
		if got := p.GetAppRegion(c.x, c.y); got != c.want {
			t.Errorf("GetAppRegion(%v, %v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	if got := resolved(t, p, "drag", "app-region"); got != "drag" {
		t.Errorf("computed app-region %q", got)
	}
}

// Forced colors keep a system colour the author wrote on a link and replace
// every other colour, even one equal to a palette colour (CSS Color Adjust 1
// section 3.1).
func TestForcedLinksKeepAuthorSystemColours(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, c := range []struct{ rule, want string }{
			{"a{color:CanvasText}", "canvastext"},
			{"a{color:ButtonText}", "buttontext"},
			{"a{color:GrayText !important}", "graytext"},
			{"a{color:inherit}", "linktext"},
			{"a{color:#000000}", "linktext"},
			{"a{color:#00009f}", "linktext"},
			{"a{color:color-mix(in srgb,CanvasText,CanvasText)}", "linktext"},
			{"", "linktext"},
		} {
			p := newTestPage(t, "<style>"+c.rule+"</style>"+`<body style="margin:0;color:#c00"><a href="/x">link</a>`, 300, 100)
			p.SetMedia(MediaFeatures{ForcedColors: true, DarkScheme: dark})
			p.Layout()
			cols := glyphColours(t, p)
			want := p.systemColor(c.want, dark)
			if len(cols) == 0 || cols[0] != want {
				t.Errorf("dark=%v %q: glyph colours %v, want %s %v", dark, c.rule, cols, c.want, want)
			}
		}
	}
}
