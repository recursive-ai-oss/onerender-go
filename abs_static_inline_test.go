package onerender

import "testing"

// A box whose static position lies inside a relatively positioned inline
// box moves with it (CSS 2.2 section 9.4.3).
func TestAbsStaticPositionFollowsRelativeInline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 Ahem"><div style="width:200px">X<span style="position:relative;left:15px;top:20px">X<span id=a style="position:absolute">YY</span></span></div></body>`, 400, 100)
	wantRect(t, p, "a", 47, 20, 32, 16)
}

// A block-level absolutely positioned box among inline content starts at the
// block container's start edge even when the neighbouring text is a run of
// the opposite direction (CSS 2.2 section 10.3.7).
func TestAbsBlockStaticPositionFollowsContainerDirection(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1 Ahem"><div style="width:200px;direction:rtl">X<span>X<div id=a style="position:absolute">XX</div><br><i>YY</i></span></div></body>`, 400, 100)
	wantRect(t, p, "a", 168, 16, 32, 16)
}
