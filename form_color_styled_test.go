package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// A colour input without its native face (appearance: none, or an author
// background) still shows its swatch, inset 4px above and below and 2px at the
// sides of the content box, and its border takes the text colour.
func TestStyledColorInputKeepsSwatch(t *testing.T) {
	for _, style := range []string{"appearance:none;width:80px;height:30px", "background:#eee;width:80px;height:30px"} {
		p := newTestPage(t, `<style>body{margin:0}</style><input type=color value="#336699" id=a style="`+style+`">`, 200, 60)
		got := dumpList(p)
		// content box: border 1, padding 1px 2px -> x 3..77, y 2..28
		want := fmt.Sprintf("%.3f %.3f %.3f %.3f", 5.0, 6.0, 70.0, 18.0)
		if !strings.Contains(got, want) {
			t.Errorf("%s: no swatch at %s in\n%s", style, want, got)
		}
		st := p.tree.nodes[byID(t, p, "a")].style
		if st.BorderColor[0] != st.Color {
			t.Errorf("%s: border colour %v, want the text colour %v", style, st.BorderColor[0], st.Color)
		}
	}
}

// The native face of a colour input is zoomed with the control: border and
// swatch outline grow with it.
func TestZoomedColorInputFace(t *testing.T) {
	p := newTestPage(t, `<style>body{margin:0}</style><input type=color id=a style="zoom:2">`, 200, 80)
	got := dumpList(p)
	// the swatch starts 4 zoomed px inside the face and 5 below its top
	if !strings.Contains(got, fmt.Sprintf("%.3f %.3f %.3f %.3f", 8.0, 10.0, 84.0, 34.0)) {
		t.Errorf("no zoomed swatch outline in\n%s", got)
	}
}
