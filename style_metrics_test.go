package onerender

import (
	"fmt"
	"strings"
	"testing"
)

// A length in ch or ex in a property the page does not read again from its
// declaration (a border width) takes the digit width or x-height of the face
// the element uses (CSS Values 4 section 6.1.1), not the estimate of half an
// em.
func TestFontUnitsInBorderWidthUseTheFace(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div id=a style="`+monoCSS+`border-left:4ch solid;width:50px">x</div>
<div id=b style="font:20px 'Liberation Mono';border-left:4ex solid;width:50px">x</div></body>`, 600, 400)
	// Four digit widths of Liberation Mono at 20px, whole device pixels.
	if r := rectOf(t, p, "a"); r.W != 98 {
		t.Errorf("4ch border: box width = %v, want 98 (48px border + 50px)", r.W)
	}
	// 4ex is four x-heights of the face, not two ems: 4 x 10.6 floors to 42.
	if r := rectOf(t, p, "b"); r.W < 90 || r.W > 94 {
		t.Errorf("4ex border: box width = %v, want about 92", r.W)
	}
}

// The bare monospace family is 13px at the medium size, but a size the author
// gave in px reaches a monospace descendant as it is (CSS Fonts 4 section
// 2.5: only keyword sizes follow the family's own default).
func TestMonospaceKeepsAuthorPxSize(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="font:20px 'Liberation Sans'"><code id=a>iiii</code></div>
<div style="font-size:20px"><code id=b style="font-size:1em">iiii</code><code id=c style="font-size:larger">iiii</code></div>
<code id=d>iiii</code></body>`, 600, 400)
	for id, want := range map[string]float64{"a": 20, "b": 20, "c": 24, "d": 13} {
		got := p.Tree().Style(byID(t, p, id)).FontSize
		if !near(got, want) {
			t.Errorf("#%s font-size = %v, want %v", id, got, want)
		}
	}
}

// A unitless line-height follows a font size the page corrects after the
// cascade: the monospace family keeps an author's px size, and the line height
// is that size times the factor, whether the factor came from the font
// shorthand, a declaration or inheritance.
func TestLineHeightFactorFollowsCorrectedFontSize(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:16px/1.25 'Liberation Sans'"><pre id=a style="margin:0">a
b</pre><div style="line-height:1.5;font-size:20px"><code id=b>x</code></div></body>`, 600, 400)
	if r := rectOf(t, p, "a"); !near(r.H, 40) {
		t.Errorf("two lines of a 16px monospace pre at 1.25: height = %v, want 40", r.H)
	}
	if st := p.Tree().Style(byID(t, p, "b")); !near(st.LineHeight, 30) || !near(st.LineHeightNumber, 1.5) {
		t.Errorf("code under line-height 1.5 at 20px: line height %v factor %v, want 30 and 1.5", st.LineHeight, st.LineHeightNumber)
	}
}

// A declaration invalid at computed-value time raises one invalid-value
// diagnostic per element, however often the style is computed.
func TestInvalidDeclarationsRaiseDiagnostics(t *testing.T) {
	p := newTestPage(t, `<p style="--x:1px;width:var(--x) var(--x)">a</p><p style="--x:2px;width:var(--x) var(--x)">b</p><p style="width:3px">c</p>`, 400, 300)
	p.Layout()
	if got := p.DiagnosticReport().Counts[DiagInvalidValue]; got != 2 {
		t.Errorf("invalid-value diagnostics = %d, want 2", got)
	}
}

func BenchmarkInvalidDeclarations1000(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("<body>")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, `<p style="--x:%dpx;width:var(--x) var(--x)">x</p>`, i)
	}
	src := sb.String()
	b.ReportAllocs()
	for b.Loop() {
		p := newTestPage(b, src, 800, 600)
		if p.DiagnosticReport().Counts[DiagInvalidValue] != 1000 {
			b.Fatal("missing diagnostics")
		}
	}
}
