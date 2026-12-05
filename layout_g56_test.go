package onerender

import "testing"

// A box with size containment takes contain-intrinsic-width and -height as the
// size of its content (CSS Sizing 4 section 5.2), also when a shrink-to-fit
// parent asks for its max-content size.
func TestContainIntrinsicSize(t *testing.T) {
	p := newTestPage(t, `<style>
#o { border: 1px solid blue; width: max-content; }
#t { contain: size; contain-intrinsic-width: 55px; contain-intrinsic-height: 66px;
  border-style: solid; border-width: 2px 3px 5px 7px; }
#n { contain: size; contain-intrinsic-width: none; border: 1px solid; width: max-content }
</style><div id=o><div id=t></div></div><div id=n></div>`, 800, 600)
	wantRect(t, p, "o", 8, 8, 67, 75)
	wantRect(t, p, "t", 9, 9, 65, 73)
	wantRect(t, p, "n", 8, 83, 2, 2)
}

// Lines of a wrapping flex container share the free cross space in 1/64 px
// units, so a third of 800px is the same size as 33.3333% of it.
func TestFlexLinesShareInLayoutUnits(t *testing.T) {
	p := newTestPage(t, `<style>
* { margin: 0; padding: 0 }
#f { display: flex; flex-direction: column; flex-wrap: wrap; height: 100px; width: 800px }
#f p { height: 90px }
#g { width: 33.3333%; height: 10px }
</style><div id=f><p id=a></p><p id=b></p><p id=c></p></div><div id=g></div>`, 800, 600)
	wantRect(t, p, "b", 266.65625, 0, 266.65625, 90)
	wantRect(t, p, "c", 533.3125, 0, 266.65625, 90)
	wantRect(t, p, "g", 0, 100, 266.65625, 10)
}

// Items that share an inline-axis baseline line up their border-box starts as
// a group against the start (first baseline) or the end (last baseline) of
// the column (CSS Grid 2 section 6.6).
func TestGridInlineAxisBaselineGroups(t *testing.T) {
	p := newTestPage(t, `<style>
body { margin: 0 }
.g { display: grid; grid-template-columns: 100px 100px; width: 200px }
.g div { height: 10px }
#f { justify-items: first baseline }
#l { justify-items: last baseline }
</style>
<div class=g id=f><div id=fa style="width:50px"></div><div style="width:60px"></div>
<div id=fd style="width:40px;margin:0 3px"></div></div>
<div class=g id=l><div id=la style="width:50px"></div><div style="width:60px"></div>
<div id=ld style="width:40px;margin:0 3px"></div></div>`, 800, 600)
	wantRect(t, p, "fa", 3, 0, 50, 10)
	wantRect(t, p, "fd", 3, 10, 40, 10)
	wantRect(t, p, "la", 50, 20, 50, 10)
	wantRect(t, p, "ld", 50, 30, 40, 10)
}
