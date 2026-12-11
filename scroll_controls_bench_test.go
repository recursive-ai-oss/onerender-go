package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// scrollControlsPage is a scroll container with buttons and markers beside a
// page of about a thousand other elements.
func scrollControlsPage(n int) string {
	var b strings.Builder
	b.WriteString(scrollControlsDoc[:strings.Index(scrollControlsDoc, "</style>")])
	b.WriteString("#list p{margin:0;height:10px}</style><div id=list>")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "<p><span>%d</span></p>", i)
	}
	b.WriteString("</div>")
	b.WriteString(scrollControlsDoc[strings.Index(scrollControlsDoc, "</style>")+len("</style>"):])
	return b.String()
}

// BenchmarkScrollControlStates scrolls a container over a thousand-element
// page so that its :disabled and :target-current states flip every call.
func BenchmarkScrollControlStates(b *testing.B) {
	p := newTestPage(b, scrollControlsPage(450), 400, 300)
	s := byID(b, p, "s")
	b.ReportAllocs()
	y := 0.0
	for b.Loop() {
		if y == 0 {
			y = 300
		} else {
			y = 0
		}
		p.ScrollTo(s, 0, y)
		p.Layout()
	}
}
