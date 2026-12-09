package onerender

import "testing"

// A block with a block-step-size spans a whole number of steps: the space
// after its border box goes into its end margin (CSS Rhythmic Sizing 1
// section 3).
func TestBlockStepSizeRoundsUp(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=c style="display:flow-root;width:100px">
<div id=a style="block-step-size:50px;height:51px"></div>
<div id=z style="block-step-size:30px"></div>
<div id=n style="block-step-size:50px;height:60px;block-step-round:nearest"></div>
<div id=d style="block-step-size:50px;height:60px;block-step-round:down"></div>
<div id=pad style="block-step-size:50px;height:60px;block-step-insert:padding-box;background:red"></div>
<div id=e style="height:1px"></div></div></body>`, 400, 600)
	wantRect(t, p, "a", 0, 0, 100, 51)
	// 51 rounds to 100, so z starts at 100; an empty box takes one step.
	wantRect(t, p, "z", 0, 100, 100, 0)
	wantRect(t, p, "n", 0, 130, 100, 60)
	wantRect(t, p, "d", 0, 180, 100, 60)
	wantRect(t, p, "pad", 0, 230, 100, 100)
	wantRect(t, p, "e", 0, 330, 100, 1)
}

// A block-step-size makes the box a block formatting context, so it sits
// beside a float instead of under it.
func TestBlockStepSizeEstablishesBFC(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="float:left;width:50px;height:100px"></div><div id=s style="block-step-size:1px;height:10px;background:green"></div></body>`, 200, 200)
	wantRect(t, p, "s", 50, 0, 150, 10)
}
