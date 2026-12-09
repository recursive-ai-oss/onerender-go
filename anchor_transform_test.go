package onerender

import "testing"

// Transforms of a preserve-3d chain compose in three dimensions before the
// anchor box is flattened: a rotation and its inverse leave the box where it
// was (CSS Transforms 2 section 9).
func TestAnchorBoxThroughPreserve3D(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="width:100px;height:100px"><div style="height:100px;transform-origin:0 0;transform-style:preserve-3d;transform:rotate3d(1,1,1,90deg)"><div style="anchor-name:--a;height:50px;transform-origin:0 0;transform:rotate3d(1,1,1,-90deg)"></div></div>
<div id=t style="position:absolute;position-anchor:--a;position-area:block-end center;width:anchor-size(width);height:anchor-size(height)"></div></div></body>`, 500, 400)
	wantRect(t, p, "t", 0, 50, 100, 50)
}
