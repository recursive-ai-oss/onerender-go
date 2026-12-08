package onerender

import "testing"

const trimCSS = `body{margin:0;font:16px/1.2 "Liberation Sans"}div{box-sizing:content-box}`

func trimPage(t testing.TB, body string) *Page {
	t.Helper()
	return newTestPage(t, "<!doctype html><style>"+trimCSS+"</style><body>"+body+"</body>", 800, 600)
}

func TestMarginTrimGridInlineEnd(t *testing.T) {
	p := trimPage(t, `<div id=g style="display:inline-grid;grid-template-columns:auto auto;margin-trim:inline-end">`+
		`<div id=a style="grid-column:span 2;height:50px;margin-right:10px"></div>`+
		`<div id=b style="width:50px;height:50px;margin-right:10px"></div>`+
		`<div id=c style="width:50px;height:50px;margin-right:10px"></div></div>`)
	// b sits in the first column, so its margin stays; a and c reach the
	// end edge and lose theirs.
	wantRect(t, p, "b", 0, 50, 50, 50)
	wantRect(t, p, "c", 60, 50, 50, 50)
	wantRect(t, p, "a", 0, 0, 110, 50)
	// With the trailing margin gone the grid is as wide as its tracks.
	wantRect(t, p, "g", 0, 0, 110, 100)
}

func TestMarginTrimBlockEdges(t *testing.T) {
	p := trimPage(t, `<div id=c style="margin-trim:block;width:100px"><div id=a style="margin:30px 0 10px;height:20px"></div>`+
		`<div id=b style="margin:10px 0 30px;height:20px"></div></div><div id=after style="height:5px"></div>`)
	// Only the margins at the container's edges go: the one between the
	// children stays.
	wantRect(t, p, "a", 0, 0, 100, 20)
	wantRect(t, p, "b", 0, 30, 100, 20)
	wantRect(t, p, "after", 0, 50, 800, 5)
}

func TestMarginTrimEndTakesSelfCollapsingTail(t *testing.T) {
	p := trimPage(t, `<div id=c style="margin-trim:block-end;margin-bottom:7px"><div id=a style="margin-bottom:40px;height:20px"></div>`+
		`<div id=e style="margin-top:50px"></div></div><div id=after style="height:5px"></div>`)
	// The empty last child collapses through itself and with the margin
	// before it; all of that goes, the container's own margin stays.
	wantRect(t, p, "a", 0, 0, 800, 20)
	wantRect(t, p, "e", 0, 20, 800, 0)
	wantRect(t, p, "after", 0, 27, 800, 5)
}

func TestMarginTrimStartReachesThroughFirstChild(t *testing.T) {
	p := trimPage(t, `<div style="margin-trim:block-start"><div style="margin-top:30px"><div id=a style="margin-top:40px;height:10px"></div></div></div>`)
	wantRect(t, p, "a", 0, 0, 800, 10)
}

func TestMarginTrimStartKeepsMarginsBehindBorder(t *testing.T) {
	p := trimPage(t, `<div style="margin-trim:block-start"><div style="margin-top:30px;border-top:1px solid"><div id=a style="margin-top:40px;height:10px"></div></div></div>`)
	// The child's own margin goes, but the grandchild's cannot collapse
	// through the border and stays.
	wantRect(t, p, "a", 0, 41, 800, 10)
}

func TestMarginTrimFlexRow(t *testing.T) {
	p := trimPage(t, `<div style="display:flex;width:300px;margin-trim:inline"><div id=a style="width:50px;height:10px;margin:5px 20px"></div>`+
		`<div id=b style="width:50px;height:10px;margin:5px 20px"></div></div>`)
	wantRect(t, p, "a", 0, 5, 50, 10)
	wantRect(t, p, "b", 90, 5, 50, 10)
}

func TestMarginTrimFlexWrapTrimsLinesBeforeBreaking(t *testing.T) {
	p := trimPage(t, `<div style="display:flex;flex-direction:column;flex-wrap:wrap;height:100px;width:200px;margin-trim:block">`+
		`<div id=a style="width:50px;height:50px;margin-top:25px"></div><div id=b style="width:50px;height:50px;margin-bottom:25px"></div>`+
		`<div id=c style="width:50px;height:50px;margin-top:25px"></div></div>`)
	// a and b fill the first column once their outer margins are trimmed.
	wantRect(t, p, "a", 0, 0, 50, 50)
	wantRect(t, p, "b", 0, 50, 50, 50)
	wantRect(t, p, "c", 100, 0, 50, 50)
}

func TestMarginTrimMulticolSpanners(t *testing.T) {
	p := trimPage(t, `<div style="columns:2;width:100px;margin-trim:block"><div id=a style="column-span:all;margin:20px 0;height:20px"></div>`+
		`<div id=b style="column-span:all;margin:20px 0;height:20px"></div></div>`)
	wantRect(t, p, "a", 0, 0, 100, 20)
	wantRect(t, p, "b", 0, 40, 100, 20)
}

func TestMarginTrimParse(t *testing.T) {
	for _, c := range []struct {
		in   string
		want MarginTrim
	}{
		{"none", 0}, {"block", MarginTrimBlockStart | MarginTrimBlockEnd},
		{"inline-end block-start", MarginTrimInlineEnd | MarginTrimBlockStart}, {"bogus", 0},
		{"inline", MarginTrimInlineStart | MarginTrimInlineEnd},
	} {
		if got := parseMarginTrim(c.in); got != c.want {
			t.Errorf("parseMarginTrim(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestTextBoxTrimMovesFloatsWithLines(t *testing.T) {
	p := trimPage(t, `<div id=c style="position:absolute;width:100px;text-box-trim:trim-both;font:20px/80px 'Liberation Sans'"><div id=l style="float:left;width:20px;height:20px;margin-top:30px"></div>
  xxxx<br>
  xxxx<br>
  <div id=r style="float:right;width:20px;height:20px;margin-top:-20px"></div></div>`)
	// The float before the first line rises with it, and the one after the
	// last line sits at the trimmed end of the block.
	l, r, c := rectOf(t, p, "l"), rectOf(t, p, "r"), rectOf(t, p, "c")
	if l.Y > 2 || r.Y+r.H > c.H+0.5 || c.H > 103 {
		t.Errorf("float l = %v, r = %v in %v", l, r, c)
	}
}

func TestTextBoxTrimInlineBoxContentArea(t *testing.T) {
	p := trimPage(t, `<div style="font:100px/1 'Liberation Sans'"><span id=a style="text-box:trim-both cap alphabetic">Hxg</span><br><span id=b>Hxg</span></div>`)
	a, b := rectOf(t, p, "a"), rectOf(t, p, "b")
	// Trimmed to cap height above and the baseline below, the content area is
	// smaller than the untrimmed one.
	if a.H >= b.H-20 {
		t.Errorf("trimmed inline box height %v, untrimmed %v", a.H, b.H)
	}
}
