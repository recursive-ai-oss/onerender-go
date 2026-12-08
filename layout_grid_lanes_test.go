package onerender

import (
	"strings"
	"testing"
)

func lanesItems(heights ...int) string {
	var sb strings.Builder
	for i, h := range heights {
		sb.WriteString(`<div id=i` + string(rune('a'+i)) + ` style="height:` + itoa(h) + `px"></div>`)
	}
	return sb.String()
}

const lanesBox = `<div id=c style="display:grid-lanes;width:320px;grid-template-columns:repeat(3,100px);gap:10px;%s">`

func lanesPage(t testing.TB, extra, items string) *Page {
	t.Helper()
	return gridPage(t, strings.Replace(lanesBox, "%s", extra, 1)+items+`</div>`, 800)
}

// Each item goes to the lane whose running end is smallest (Grid 3 section 3).
func TestLanesPlaceInShortestLane(t *testing.T) {
	p := lanesPage(t, "", lanesItems(50, 20, 30, 10, 10))
	wantRect(t, p, "ia", 0, 0, 100, 50)
	wantRect(t, p, "ib", 110, 0, 100, 20)
	wantRect(t, p, "ic", 220, 0, 100, 30)
	wantRect(t, p, "id", 110, 30, 100, 10)
	wantRect(t, p, "ie", 220, 40, 100, 10)
	// The container is as tall as its tallest lane.
	wantRect(t, p, "c", 0, 0, 320, 50)
}

// A lane within flow-tolerance of the shortest counts as tied, and the earliest
// tied lane wins.
func TestLanesFlowTolerance(t *testing.T) {
	items := lanesItems(25, 20, 50, 5)
	p := lanesPage(t, "gap:0 10px;flow-tolerance:0", items)
	wantRect(t, p, "id", 110, 20, 100, 5)
	p = lanesPage(t, "gap:0 10px;flow-tolerance:10px", items)
	wantRect(t, p, "id", 0, 25, 100, 5)
}

func TestLanesTrackReverse(t *testing.T) {
	p := lanesPage(t, "grid-lanes-direction:column track-reverse", lanesItems(10, 10, 10, 10))
	wantRect(t, p, "ia", 220, 0, 100, 10)
	wantRect(t, p, "ib", 110, 0, 100, 10)
	wantRect(t, p, "ic", 0, 0, 100, 10)
}

// A spanning item starts below the lowest of the lanes it covers.
func TestLanesSpanningItem(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;width:320px;grid-template-columns:repeat(3,100px);gap:10px">`+
		`<div id=a style="height:40px"></div><div id=b style="height:10px"></div>`+
		`<div id=s style="grid-column:span 2;height:5px"></div></div>`, 800)
	// Lanes end at 40, 10 and 0, so the span fits columns 2-3 at y=20.
	wantRect(t, p, "s", 110, 20, 210, 5)
}

func TestLanesRowDirection(t *testing.T) {
	p := gridPage(t, `<div style="display:grid-lanes;grid-lanes-direction:row;height:200px;width:300px;grid-template-rows:repeat(2,50px);gap:10px">`+
		`<div id=a style="width:80px"></div><div id=b style="width:30px"></div><div id=c style="width:20px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 80, 50)
	wantRect(t, p, "b", 0, 60, 30, 50)
	wantRect(t, p, "c", 40, 60, 20, 50)
}

func TestLanesHostile(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 300; i++ {
		sb.WriteString(`<div style="grid-column:span 99999"></div><div></div>`)
	}
	gridPage(t, `<div style="display:grid-lanes;grid-template-columns:repeat(99999,1px)">`+sb.String()+`</div>`, 800)
	gridPage(t, `<div style="display:grid-lanes;grid-template-columns:repeat(auto-fill,minmax(0,0))">`+sb.String()+`</div>`, 800)
}

func FuzzLanes(f *testing.F) {
	f.Add("repeat(3,100px)", "flow-tolerance:10px", "span 2", "1 / 3")
	f.Add("auto-fill minmax(5px,1fr)", "grid-lanes-direction:row track-reverse", "-1", "span 99999")
	f.Fuzz(func(t *testing.T, tracks, extra, c1, c2 string) {
		if len(tracks)+len(extra)+len(c1)+len(c2) > 200 || strings.ContainsAny(tracks+extra+c1+c2, "<>\"") {
			return
		}
		doc := `<div style="display:grid-lanes;grid-template-columns:` + tracks + `;` + extra + `">` +
			`<div style="grid-column:` + c1 + `">a b</div><div style="grid-column:` + c2 + `;height:5px"></div><div></div></div>`
		gridPage(t, doc, 300)
	})
}

// flow-start and flow-end follow the stacking direction, which fill-reverse
// flips, and in the grid axis the track direction, which track-reverse flips.
func TestLanesFlowKeywords(t *testing.T) {
	item := `<div id=a style="width:40px;height:20px"></div>`
	box := func(extra string) *Page {
		return gridPage(t, `<div style="display:grid-lanes;width:100px;height:100px;grid-template-columns:100px;`+extra+`">`+item+`</div>`, 800)
	}
	wantRect(t, box("align-items:flow-start"), "a", 0, 0, 40, 20)
	wantRect(t, box("align-items:flow-end"), "a", 0, 80, 40, 20)
	wantRect(t, box("grid-lanes-direction:column fill-reverse;align-items:flow-end"), "a", 0, 0, 40, 20)
	wantRect(t, box("grid-lanes-direction:column fill-reverse;align-items:flow-start"), "a", 0, 80, 40, 20)
	wantRect(t, box("justify-items:flow-start"), "a", 0, 0, 40, 20)
	wantRect(t, box("grid-lanes-direction:column track-reverse;justify-items:flow-start"), "a", 60, 0, 40, 20)
	wantRect(t, box("grid-lanes-direction:column track-reverse;justify-items:flow-end"), "a", 0, 0, 40, 20)
}
