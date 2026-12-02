package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// incFlex are declarations that make flex containers and shape their items;
// the property test draws them on top of the usual ones.
var incFlex = []string{
	"display:flex", "display:flex",
	"display:flex;flex-direction:column;height:160px",
	"display:flex;flex-direction:column", "display:flex;flex-direction:row-reverse",
	"display:flex;flex-wrap:wrap", "display:flex;flex-wrap:wrap-reverse;height:120px",
	"display:flex;flex-flow:column wrap;height:100px",
	"justify-content:center", "justify-content:space-between", "justify-content:space-evenly",
	"align-items:center", "align-items:flex-end", "align-items:baseline", "align-content:space-around",
	"gap:5px", "gap:3px 9px", "flex:1", "flex:1 1 0", "flex:none", "flex:2 1 30px",
	"flex-grow:3", "flex-shrink:0", "flex-basis:40px", "flex-basis:50%", "order:2", "order:-1",
	"align-self:stretch", "align-self:center", "margin:0 auto", "margin-left:auto",
	"min-width:0", "overflow:hidden",
}

// TestIncrementalFlex drives random edits over documents full of flex
// containers; each step must equal a full layout of the edited document.
func TestIncrementalFlex(t *testing.T) {
	seeds, sets := incSeeds()
	for s := 0; s < seeds; s++ {
		runIncremental(t, int64(6000+s), sets, s%2 == 0, incMode{extra: incFlex})
	}
}

const flexTestCSS = `body{margin:0;font:16px/1.2 "Liberation Sans"}div{box-sizing:content-box}`

func flexPage(t testing.TB, body string, w float64) *Page {
	t.Helper()
	return newTestPage(t, "<!doctype html><style>"+flexTestCSS+"</style><body>"+body+"</body>", w, 600)
}

func TestFlexGrowShrinkAndOrder(t *testing.T) {
	p := flexPage(t, `<div id=c style="display:flex;width:300px">`+
		`<div id=a style="flex:1;height:10px"></div>`+
		`<div id=b style="flex:2;height:10px"></div>`+
		`<div id=z style="order:-1;width:30px;height:10px"></div></div>`+
		`<div id=d style="display:flex;width:100px"><div id=e style="width:80px;height:10px"></div><div id=f style="width:80px;height:10px"></div></div>`, 800)
	wantRect(t, p, "z", 0, 0, 30, 10)
	wantRect(t, p, "a", 30, 0, 90, 10)
	wantRect(t, p, "b", 120, 0, 180, 10)
	// Equal shrink factors scale by base size: 160 into 100 takes 30 off each.
	wantRect(t, p, "e", 0, 10, 50, 10)
	wantRect(t, p, "f", 50, 10, 50, 10)
}

func TestFlexMinContentAutomaticMinimum(t *testing.T) {
	// An item cannot shrink below its content (the longest word) unless
	// min-width says so (CSS Flexible Box Layout 1 section 4.5).
	p := flexPage(t, `<div style="display:flex;width:40px"><div id=a style="width:200px">unbreakableword</div><div id=b style="min-width:0;width:200px">x</div></div>`, 800)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if ra.W < 100 {
		t.Errorf("item shrank below its content: %v", ra)
	}
	if rb.W > 5 {
		t.Errorf("item with min-width 0 did not shrink: %v", rb)
	}
}

func TestFlexWrapAndAlignContent(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-wrap:wrap;width:100px;height:100px;align-content:space-between">`+
		`<div id=a style="width:60px;height:10px"></div><div id=b style="width:60px;height:20px"></div><div id=c style="width:60px;height:10px"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 60, 10)
	wantRect(t, p, "b", 0, 40, 60, 20)
	wantRect(t, p, "c", 0, 90, 60, 10)
}

func TestFlexReverseAndRTL(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:row-reverse;width:200px"><div id=a style="width:50px;height:10px"></div><div id=b style="width:30px;height:10px"></div></div>`+
		`<div style="display:flex;direction:rtl;width:200px"><div id=c style="width:50px;height:10px"></div><div id=d style="width:30px;height:10px"></div></div>`+
		`<div style="display:flex;flex-direction:column-reverse;height:100px"><div id=e style="height:20px"></div><div id=f style="height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 150, 0, 50, 10)
	wantRect(t, p, "b", 120, 0, 30, 10)
	wantRect(t, p, "c", 150, 10, 50, 10)
	wantRect(t, p, "d", 120, 10, 30, 10)
	wantRect(t, p, "e", 0, 100, 800, 20)
	wantRect(t, p, "f", 0, 70, 800, 30)
}

func TestFlexColumnAndGaps(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;flex-direction:column;height:200px;gap:10px;align-items:center"><div id=a style="width:40px;flex:1"></div><div id=b style="width:20px;height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 380, 0, 40, 160)
	wantRect(t, p, "b", 390, 170, 20, 30)
}

func TestFlexAutoMarginsAndStretch(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;width:200px;height:50px"><div id=a style="width:20px"></div><div id=b style="width:20px;height:10px;margin-left:auto;margin-top:auto"></div></div>`, 800)
	wantRect(t, p, "a", 0, 0, 20, 50)
	wantRect(t, p, "b", 180, 40, 20, 10)
}

func TestFlexBaselineAlignment(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;align-items:baseline"><div id=a style="font-size:10px">a</div><div id=b style="font-size:40px">b</div></div>`, 800)
	ra, rb := rectOf(t, p, "a"), rectOf(t, p, "b")
	if ra.Y <= rb.Y || ra.Y+ra.H > rb.Y+rb.H+0.01 {
		t.Errorf("small item is not set on the large item's baseline: a=%v b=%v", ra, rb)
	}
}

func TestFlexIntrinsicSize(t *testing.T) {
	p := flexPage(t, `<div style="float:left"><div id=c style="display:flex"><div style="width:30px;height:5px"></div><div style="width:50px;height:5px;margin:0 10px"></div></div></div><div style="height:1px"></div>`, 800)
	wantRect(t, p, "c", 0, 0, 100, 5)
}

func TestFlexInlineFlexBaseline(t *testing.T) {
	p := flexPage(t, `<p>text <span id=f style="display:inline-flex"><span>boxed</span></span> text</p>`, 800)
	if r := rectOf(t, p, "f"); r.W <= 0 || r.H <= 0 {
		t.Errorf("inline-flex has no box: %v", r)
	}
}

func TestFlexAbsoluteStaticPosition(t *testing.T) {
	p := flexPage(t, `<div style="display:flex;position:relative;width:200px;height:100px;justify-content:center;align-items:flex-end"><div id=a style="position:absolute;width:50px;height:30px"></div></div>`, 800)
	wantRect(t, p, "a", 75, 70, 50, 30)
}

// A text change in one item must give what a fresh layout gives, and the
// item grows with its text.
func TestFlexIncrementalTextChange(t *testing.T) {
	const src = `<!doctype html><style>` + flexTestCSS + `</style><body><div style="display:flex;width:300px">` +
		`<div id=a>short</div><div id=b style="flex:1">middle text</div><div id=c style="flex-basis:50px">c</div></div></body>`
	if diff := editDiff(t, src, replaceText(1, "a considerably longer label")); diff != "" {
		t.Fatal(diff)
	}
	p := newTestPage(t, src, 480, 360)
	before := rectOf(t, p, "a")
	long := strings.Replace(src, ">short<", ">a considerably longer label<", 1)
	after := rectOf(t, newTestPage(t, long, 480, 360), "a")
	if after.W <= before.W {
		t.Errorf("the item did not grow with its text: %v then %v", before, after)
	}
}

// Hostile numbers neither hang nor produce non-finite geometry.
func TestFlexHostileValues(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<div style="display:flex;width:1e30px;flex-wrap:wrap">`)
	for i := 0; i < 50; i++ {
		fmt.Fprintf(&sb, `<div style="flex:1e300 1e300 1e300px;margin:0 -1e300px;min-width:1e300px;gap:1e300px">x</div>`)
	}
	sb.WriteString(`</div>`)
	p := flexPage(t, sb.String(), 800)
	checkGeometry(t, p)
}

func TestFlexIncrementalInlineFlex(t *testing.T) {
	src := `<!doctype html><style>` + flexTestCSS + `</style><body><p>before <span style="display:inline-flex;gap:4px"><span>one</span><span>two</span></span> after</p></body>`
	if diff := editDiff(t, src, replaceText(1, "a much longer first label")); diff != "" {
		t.Fatal(diff)
	}
}
