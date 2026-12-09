package onerender

import "testing"

// A block-level box that is positioned out of flow keeps the start edge of
// its container for its static position, even when text-align would move a
// line that held only collapsible white space beside it (CSS 2.2 section
// 10.6.4).
func TestAbsoluteBlockBesideWhiteSpaceIgnoresTextAlign(t *testing.T) {
	p := regressPage(t, `<div style="width:200px;text-align:center;position:relative"><div id=a style="position:absolute;width:20px;height:20px"></div> <div id=b style="position:absolute;top:30px;width:20px;height:20px"></div> </div>`, 400, 200)
	wantRect(t, p, "a", 0, 0, 20, 20)
	wantRect(t, p, "b", 0, 30, 20, 20)
}
