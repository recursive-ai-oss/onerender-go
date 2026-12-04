package onerender

import "testing"

// A vertical-rl root stacks its blocks from the right edge, and lines run
// down the viewport's height.
func TestVerticalRootRL(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-rl"><body style="margin:0"><div id=a style="width:30px;height:100px;margin-right:5px"></div><div id=b style="width:20px"></div></body></html>`, 400, 300)
	wantRect(t, p, "a", 365, 0, 30, 100)
	wantRect(t, p, "b", 345, 0, 20, 300)
}

func TestVerticalRootLR(t *testing.T) {
	p := newTestPage(t, `<html style="writing-mode:vertical-lr"><body style="margin:0"><div id=a style="width:30px;height:100px;margin-right:5px"></div><div id=b style="width:20px"></div></body></html>`, 400, 300)
	wantRect(t, p, "a", 0, 0, 30, 100)
	wantRect(t, p, "b", 35, 0, 20, 300)
}

// A vertical box in a horizontal page is as wide as its lines are tall.
func TestVerticalChildOfHorizontal(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=v style="writing-mode:vertical-rl;font:20px/20px Liberation Sans">ab<br>cd<br>ef</div><p id=h>x</p></body>`, 400, 300)
	wantRect(t, p, "v", 0, 0, 60, 22.24609375)
}
