package onerender

import "testing"

func TestResolvedValueCompat(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px 'Liberation Sans'">
<div id=c1 style="contain-intrinsic-size:auto 120px 60px"></div>
<div id=c2 style="contain-intrinsic-size:10%"></div>
<div id=c3 style="contain-intrinsic-size:50px;contain-intrinsic-height:2em"></div>
<div id=w1 style="writing-mode:tb-rl"></div>
<div id=w2 style="writing-mode:lr-tb"></div>
<div id=o1 style="text-orientation:sideways-right"></div>
<div id=a1 style="overflow-anchor:visible"></div>
<div id=f1 style='font-variation-settings:"wght" 400, "wdth" 75.5, "wght" 300'></div>
<div id=f2 style='font-variation-settings:"wgh" 700'></div>
<div id=s1 style="scroll-margin:-3px 2em 10%"></div>
<div id=t1 style="text-combine-upright:digits 5"></div>`, 400, 300)
	cases := []struct{ id, prop, want string }{
		{"c1", "contain-intrinsic-width", "auto 120px"},
		{"c1", "contain-intrinsic-height", "60px"},
		{"c1", "contain-intrinsic-inline-size", "auto 120px"},
		{"c2", "contain-intrinsic-width", "none"},
		{"c3", "contain-intrinsic-width", "50px"},
		{"c3", "contain-intrinsic-height", "32px"},
		{"w1", "writing-mode", "vertical-rl"},
		{"w2", "writing-mode", "horizontal-tb"},
		{"o1", "text-orientation", "sideways"},
		{"a1", "overflow-anchor", "visible"},
		{"f1", "font-variation-settings", `"wdth" 75.5, "wght" 300`},
		{"f2", "font-variation-settings", "normal"},
		{"s1", "scroll-margin-top", "-3px"},
		{"s1", "scroll-margin-inline-start", "32px"},
		{"s1", "scroll-margin-block-end", "0px"},
		{"t1", "text-combine-upright", "none"},
	}
	for _, c := range cases {
		if got, ok := p.ResolvedValue(byID(t, p, c.id), "", c.prop); !ok || got != c.want {
			t.Errorf("%s %s = %q (%v), want %q", c.id, c.prop, got, ok, c.want)
		}
	}
}

func TestEasingSpec(t *testing.T) {
	for in, want := range map[string]string{
		"cubic-bezier(0.1,0.7,1,0.1)": "cubic-bezier(0.1, 0.7, 1, 0.1)",
		"steps(2, end)":               "steps(2)",
		"steps(3, jump-end)":          "steps(3)",
		"steps(3, start)":             "steps(3, start)",
		"ease-in":                     "ease-in",
	} {
		if got := easingSpec(in); got != want {
			t.Errorf("easingSpec(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDocumentTimeline(t *testing.T) {
	p := newTestPage(t, `<body>x`, 100, 100)
	p.SetTime(1000)
	tl := p.NewDocumentTimeline(250)
	if tl.CurrentTime() != 750 || tl.Behind() != 250 || tl.OriginTime() != 250 {
		t.Fatalf("timeline %v %v", tl.CurrentTime(), tl.Behind())
	}
}
