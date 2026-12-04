package onerender

import "testing"

// The lines of a wrapping column container share its width: items are sized
// from their content for the line, then the lines stretch (CSS Flexbox 1
// section 9.4 step 7, section 9.6 step 15).
func TestFlexColumnWrapLinesShareWidth(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><div style="display:flex;flex-flow:column wrap;height:200px">
<div id=a style="height:100px">x</div><div id=b style="height:100px">x</div><div id=c style="height:100px">x</div></div>`, 260, 300)
	wantRect(t, p, "a", 0, 0, 130, 100)
	wantRect(t, p, "b", 0, 100, 130, 100)
	wantRect(t, p, "c", 130, 0, 130, 100)
}
