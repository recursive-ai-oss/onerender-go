package onerender

import "testing"

// A column container with an automatic height and flex-wrap: balance sizes
// to the balanced lines, not to one tall column.
func TestFlexBalanceColumnAutoHeightSplitsIntoLineCount(t *testing.T) {
	p := flexPage(t, `<div id=f style="display:flex;flex-direction:column;flex-wrap:balance;flex-line-count:2;gap:20px;width:max-content"><div style="width:40px;height:40px"></div><div style="width:40px;height:40px"></div><div style="width:40px;height:40px"></div></div>`, 800)
	wantRect(t, p, "f", 0, 0, 100, 100)
}

// With a definite width, the row lines are balanced to the shortest bound.
func TestFlexBalanceRowLines(t *testing.T) {
	p := flexPage(t, `<div id=f style="display:flex;flex-wrap:balance;flex-line-count:2;width:200px"><div id=a style="width:60px;height:10px"></div><div id=b style="width:60px;height:10px"></div><div id=c style="width:60px;height:10px"></div></div>`, 800)
	wantRect(t, p, "f", 0, 0, 200, 20)
	wantRect(t, p, "a", 0, 0, 60, 10)
	wantRect(t, p, "b", 60, 0, 60, 10)
	wantRect(t, p, "c", 0, 10, 60, 10)
}

// A legacy -webkit-box keeps its items on one line whatever flex-wrap says.
func TestFlexBalanceIgnoredByLegacyBox(t *testing.T) {
	p := flexPage(t, `<div id=f style="display:-webkit-box;flex-wrap:balance;flex-line-count:2;width:100px"><div id=a style="width:50px;height:100px;-webkit-box-flex:1"></div><div id=b style="width:50px;height:100px;-webkit-box-flex:1"></div><div id=c style="width:50px;height:100px;-webkit-box-flex:1"></div></div>`, 800)
	wantRect(t, p, "f", 0, 0, 100, 100)
}
