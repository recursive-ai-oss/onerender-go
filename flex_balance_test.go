package onerender

import (
	"fmt"
	"testing"
)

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

// Balancing lays out any mix of item sizes, line counts and gaps without a
// panic and with every item inside the container's width on a row.
func FuzzFlexBalance(f *testing.F) {
	f.Add(uint8(3), uint8(40), uint8(2), uint8(20), false)
	f.Add(uint8(200), uint8(3), uint8(250), uint8(0), true)
	f.Add(uint8(0), uint8(0), uint8(0), uint8(0), true)
	f.Fuzz(func(t *testing.T, n, size, lines, gap uint8, column bool) {
		html := `<div id=f style="display:flex;flex-wrap:balance;`
		if column {
			html += `flex-direction:column;`
		}
		html += fmt.Sprintf(`flex-line-count:%d;gap:%dpx;width:%dpx">`, lines, gap, 20+int(size))
		for i := 0; i < int(n); i++ {
			html += fmt.Sprintf(`<div style="width:%dpx;height:%dpx"></div>`, 1+(i*7+int(size))%60, 1+(i*13+int(size))%50)
		}
		p := flexPage(t, html+`</div>`, 800)
		p.Layout()
	})
}
