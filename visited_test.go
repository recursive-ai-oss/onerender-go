package onerender

import (
	"math/rand"
	"testing"
)

const visitedDoc = `<style>
a:link { color: #00f; background: #ddd; width: 50px; display: inline-block }
a:visited { color: #800080; background: #eee; width: 99px; border-left: 4px solid #0a0; text-decoration: underline red }
</style><body style="margin:0"><a id=seen href="/seen">seen</a> <a id=new href="/new">new</a>
<a id=rel href="seen"><b id=inner>x</b></a><a id=plain>no href</a>`

func visitedColor(t *testing.T, p *Page, id string) Color {
	return p.Tree().Style(byID(t, p, id)).Color
}

// A host-supplied visited address turns the matching links to :visited colours
// only: CSS Selectors 4 section 8.2 allows nothing else to change, so the
// width the :visited rule asks for is ignored and a computed-style query
// reports the unvisited style.
func TestVisitedLinksChangeOnlyColours(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 200, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, visitedDoc)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	blue := Color{0, 0, 1, 1}
	if c := visitedColor(t, p, "seen"); c != blue {
		t.Fatalf("unvisited link colour %v", c)
	}
	before, _ := p.BoundingClientRect(byID(t, p, "seen"))
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	purple := visitedColor(t, p, "seen")
	if purple == blue || purple.R < 0.4 {
		t.Errorf("visited link colour %v, want purple", purple)
	}
	if c := visitedColor(t, p, "new"); c != blue {
		t.Errorf("an unvisited link changed: %v", c)
	}
	if c := visitedColor(t, p, "rel"); c == blue {
		t.Error("a relative href resolves against the base and is visited too")
	}
	if c := visitedColor(t, p, "inner"); c == blue || c == (Color{0, 0, 0, 1}) {
		// The text inside a visited link inherits the visited colour.
		t.Errorf("a child of a visited link has colour %v", c)
	}
	after, _ := p.BoundingClientRect(byID(t, p, "seen"))
	if before != after {
		t.Errorf("visiting changed the box from %v to %v", before, after)
	}
	if st := p.Tree().Style(byID(t, p, "seen")); st.BorderColor[3] == (Color{0, 0.627, 0, 1}) && st.BorderWidth[3] != 0 {
		t.Error("the :visited rule created a border")
	}
	p.SetVisitedURLs(nil)
	p.Layout()
	if c := visitedColor(t, p, "seen"); c != blue {
		t.Errorf("clearing the set leaves colour %v", c)
	}
}

func TestVisitedComputedStyleStaysUnvisited(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 200, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := p.LoadDocument(parseHTML(t, visitedDoc)); err != nil {
		t.Fatal(err)
	}
	p.SetVisitedURLs([]string{"http://x.test/seen"})
	p.Layout()
	v, ok := p.ResolvedValue(byID(t, p, "seen"), "", "color")
	if !ok || v != "rgb(0, 0, 255)" {
		t.Errorf("computed color of a visited link = %q, %v; want the unvisited rgb(0, 0, 255)", v, ok)
	}
}

// Setting the visited set on a loaded page paints what loading with the set
// already known paints, for a random subset each time.
func TestIncrementalVisited(t *testing.T) {
	var src = `<style>a:visited{color:red;background-color:#cfc;border-color:#00f;outline-color:#f0f} a{color:#333;border:2px solid #999;display:inline-block}</style><body>`
	urls := []string{"http://x.test/a", "http://x.test/b", "http://x.test/c", "http://x.test/d"}
	for i := 0; i < 12; i++ {
		src += `<a href="/` + string(rune('a'+i%4)) + `">l<span>s</span></a><div><a href="/` + string(rune('a'+(i+1)%4)) + `">m</a></div>`
	}
	doc := parseHTML(t, src)
	r := rand.New(rand.NewSource(5))
	inc := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
	if err := inc.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	inc.Layout()
	for step := 0; step < 20; step++ {
		var set []string
		for _, u := range urls {
			if r.Intn(2) == 0 {
				set = append(set, u)
			}
		}
		inc.SetVisitedURLs(set)
		inc.Layout()
		full := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), BaseURL: "http://x.test/"})
		full.SetVisitedURLs(set)
		if err := full.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		full.Layout()
		if a, b := dumpList(inc), dumpList(full); a != b {
			t.Fatalf("step %d set %v: incremental differs from a fresh load\n%s", step, set, firstDiff(a, b))
		}
	}
}
