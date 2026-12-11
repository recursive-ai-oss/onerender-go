package onerender

import (
	"strings"
	"testing"
)

// envBenchPage is a document of about a thousand elements, ten of which read
// env(), the shape of an app with a safe-area bar and a keyboard-aware footer.
func envBenchPage(b *testing.B) *Page {
	var sb strings.Builder
	sb.WriteString(`<style>body{margin:0}.row{height:18px;padding:2px 8px}.safe{padding-top:env(safe-area-inset-top);padding-bottom:env(keyboard-inset-bottom)}</style>`)
	for i := 0; i < 250; i++ {
		sb.WriteString(`<div class=row><span>item</span><b>x</b><i>y</i></div>`)
		if i%25 == 0 {
			sb.WriteString(`<div class="row safe">bar</div>`)
		}
	}
	p := NewPage(Options{Width: 800, Height: 600, Fonts: loadTestFonts(b)})
	if err := p.LoadDocument(parseHTML(b, sb.String())); err != nil {
		b.Fatal(err)
	}
	p.Layout()
	return p
}

// BenchmarkSetEnvironment is one host change of env() values on a page of
// about a thousand elements: restyle of the readers, layout and display list.
func BenchmarkSetEnvironment(b *testing.B) {
	p := envBenchPage(b)
	envs := [2]map[string]string{{"safe-area-inset-top": "24px"}, {"safe-area-inset-top": "0px", "keyboard-inset-bottom": "280px"}}
	l := NewDisplayList()
	paintFrame(b, p, l)
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		p.SetEnvironment(envs[i])
		paintFrame(b, p, l)
	}
}

// A change that no element reads costs a comparison and a walk over the
// styles computed so far.
func BenchmarkSetEnvironmentUnread(b *testing.B) {
	p := envBenchPage(b)
	envs := [2]map[string]string{{"safe-area-max-inset-top": "24px"}, {"safe-area-max-inset-top": "0px"}}
	l := NewDisplayList()
	paintFrame(b, p, l)
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		i ^= 1
		p.SetEnvironment(envs[i])
		paintFrame(b, p, l)
	}
}
