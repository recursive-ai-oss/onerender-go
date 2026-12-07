package onerender

import "testing"

func TestContainmentStopsBodyBackgroundReachingTheCanvas(t *testing.T) {
	// CSS Containment 2: containment on the root or the body stops the body's
	// background from moving to the canvas, so it paints in its own box only.
	for _, c := range []string{"body{contain:layout}", "body{contain:paint}", "body{contain:size}", "html{contain:layout}", "body{contain:strict}"} {
		_, l := paintPage(t, `<style>html,body,p{margin:0;width:300px;height:200px}p{background:white}body{background:red}`+c+`</style><p>x`)
		for i := 0; i < l.Len(); i++ {
			if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.W > 300 {
				t.Errorf("%s: a %v wide fill covers the canvas", c, it.Rect.W)
			}
		}
	}
}

func TestBodyBackgroundStillReachesTheCanvasWithoutContainment(t *testing.T) {
	_, l := paintPage(t, `<style>html,body,p{margin:0;width:300px;height:200px}body{background:red}</style><p>x`)
	for i := 0; i < l.Len(); i++ {
		if it := l.Item(i); it.Kind == ItemFillRect && it.Rect.W > 300 {
			return
		}
	}
	t.Error("no canvas fill")
}

func TestStyleContainmentScopesCounters(t *testing.T) {
	// CSS Containment 2 section 4: counter-increment inside a style
	// containment subtree makes a fresh counter, and what it does there is
	// not seen outside; counter() still reads counters from outside.
	p := newTestPage(t, `<style>div{contain:style;counter-increment:n}
div::before,div::after{content:counters(n,".") " "}div::after{counter-increment:n 2}</style><div></div>`, 400, 300)
	if got, want := pageText(p), "1 1.2"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	p = newTestPage(t, `<style>ol{margin:0;padding:0;list-style:none}li::before{content:counter(list-item) " "}</style>
<ol start=10><li>A</li><li>B</li><div style="contain:style"><li>X</li><li>Y</li></div><li>C</li></ol>`, 400, 300)
	if got, want := pageText(p), "10 A11 B1 X2 Y12 C"; got != want {
		t.Errorf("list text = %q, want %q", got, want)
	}
}

func TestStyleContainmentScopesQuotes(t *testing.T) {
	// The quote depth a style containment subtree changes is not seen outside
	// it, and inside it starts at the depth its context implies.
	p := newTestPage(t, `<style>div{quotes:"A" "Z" "1" "9"}div::before,span::before{content:open-quote}div::after{content:close-quote}span{contain:style}</style><div><span></span></div>`, 400, 300)
	if got, want := pageText(p), "A1Z"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestContainmentIgnoredOnInlineAndInternalTableBoxes(t *testing.T) {
	// CSS Containment 2 sections 3.1 to 3.3: layout containment does not apply
	// to a non-atomic inline or an internal table box, so the positioned
	// child finds the outer containing block.
	for _, d := range []string{"inline", "table-row"} {
		t.Run(d, func(t *testing.T) { containmentIgnored(t, d) })
	}
}

func containmentIgnored(t *testing.T, d string) {
	wrap, unwrap := "", ""
	if d == "table-row" {
		wrap, unwrap = "<div style=display:table>", "</div>"
	}
	p := newTestPage(t, `<style>body{margin:0}#w{position:relative;width:100px;height:100px;padding:25px;box-sizing:border-box}
#c{contain:layout;display:`+d+`}#a{position:absolute;left:0;top:0;width:10px;height:10px}</style><div id=w>`+wrap+`<div id=c><div id=a></div></div>`+unwrap+`</div>`, 400, 300)
	if r := rectOf(t, p, "a"); r.X != 0 || r.Y != 0 {
		t.Errorf("positioned box at %v,%v, want 0,0", r.X, r.Y)
	}
}

func TestLayoutContainmentMakesStackingContextWithoutBaseline(t *testing.T) {
	// A child at z-index -1 stays inside the contained box's stacking context,
	// so it paints over the box's own background (CSS Containment 2 section 3.3).
	p, l := paintPage(t, `<style>body{margin:0}div{contain:layout;background:white;width:50px;height:20px}span{position:relative;z-index:-1;display:block;background:red;height:5px}</style><div id=d><span id=s></span></div>`)
	d, s := itemsOf(p, l, "d", ItemFillRect), itemsOf(p, l, "s", ItemFillRect)
	if len(d) == 0 || len(s) == 0 || s[0] < d[0] {
		t.Errorf("child fill %v is not painted after the box's own %v", s, d)
	}
}
