package onerender

import "testing"

func TestCheckVisibility(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><style>#cv{content-visibility:auto;height:100px}</style>
<div id=plain>x</div><div id=none style="display:none">x</div><div id=contents style="display:contents"><span id=ci>x</span></div>
<div id=hidden style="visibility:hidden">x</div><div id=op0 style="opacity:0"><span id=inner>x</span></div>
<div id=skipped style="content-visibility:hidden"><p id=skippedKid>x</p></div>
<div style="height:3000px"></div><div id=cv><p id=cvKid>x</p></div>`, 400, 300)
	all := VisibilityOptions{CheckOpacity: true, CheckVisibilityCSS: true, ContentVisibilityAuto: true}
	cases := []struct {
		id         string
		zero, full bool
	}{
		{"plain", true, true},
		{"none", false, false},
		{"contents", false, false},
		{"ci", true, true},
		{"hidden", true, false},
		{"op0", true, false},
		{"inner", true, false}, // an ancestor's opacity counts
		{"skipped", true, true},
		{"skippedKid", false, false}, // no box
		{"cv", true, true},
		{"cvKid", true, false}, // far outside the viewport: skipped contents
	}
	for _, c := range cases {
		id := byID(t, p, c.id)
		if got := p.CheckVisibility(id, VisibilityOptions{}); got != c.zero {
			t.Errorf("%s: default options %v, want %v", c.id, got, c.zero)
		}
		if got := p.CheckVisibility(id, all); got != c.full {
			t.Errorf("%s: all options %v, want %v", c.id, got, c.full)
		}
	}
	// The auto-skipped contents are relevant once they are near the viewport.
	p.ScrollTo(p.tree.root, 0, 2900)
	if !p.CheckVisibility(byID(t, p, "cvKid"), all) {
		t.Error("cvKid is not visible after scrolling to it")
	}
	if p.CheckVisibility(NoNode, VisibilityOptions{}) {
		t.Error("NoNode is visible")
	}
}
