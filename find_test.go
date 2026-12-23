package onerender

import (
	"strings"
	"testing"
)

func findTestPage(t *testing.T, html string) (*Page, *Page) {
	t.Helper()
	p := newTestPage(t, html, 300, 200)
	return p, p
}

// A match runs across inline elements, but not across a block boundary or a
// line break; white space runs match one space and case is ignored.
func TestFindAcrossInlineNotBlocks(t *testing.T) {
	p, _ := findTestPage(t, `<p>Hel<b>lo</b>   World</p><div>hello</div><p>hel<br>lo</p><p>hel</p><p>lo</p>`)
	if n := p.FindText("hello world", FindOptions{}); n != 1 {
		t.Fatalf("hello world: %d matches, want 1", n)
	}
	ms := p.FindMatches()
	if len(ms[0].Rects) == 0 || ms[0].Text != "Hello World" {
		t.Fatalf("match = %+v", ms[0])
	}
	if n := p.FindText("hello", FindOptions{}); n != 2 {
		t.Fatalf("hello: %d matches, want 2 (not across the br or the paragraphs)", n)
	}
	if n := p.FindText("hello", FindOptions{MatchCase: true}); n != 1 {
		t.Fatalf("case sensitive hello: %d, want 1 (only the lowercase one)", n)
	}
}

func TestFindWholeWordAndControls(t *testing.T) {
	p, _ := findTestPage(t, `<p>cat concat cat's</p><input id=i value="a cat here"><input type=password value="cat"><textarea id=t>cat
cat</textarea>`)
	if n := p.FindText("cat", FindOptions{WholeWord: true}); n != 2+1+2 {
		t.Fatalf("whole word cat: %d, want 5 (cat, cat's, and three in the controls)", n)
	}
	ms := p.FindMatches()
	in := 0
	for _, m := range ms {
		if m.InControl {
			in++
			if m.Start.Node == NoNode || len(m.Rects) == 0 {
				t.Fatalf("control match without node or box: %+v", m)
			}
		}
	}
	if in != 3 {
		t.Fatalf("control matches = %d, want 3 (password fields are not searched)", in)
	}
	inp := byID(t, p, "i")
	if ms[2].Start.Node != inp || ms[2].Start.Offset != 2 || ms[2].End.Offset != 5 {
		t.Fatalf("input match = %+v", ms[2])
	}
}

// FindNext wraps unless asked not to; the active match is the selection and
// is scrolled into view.
func TestFindNextWrapsAndScrolls(t *testing.T) {
	p, _ := findTestPage(t, `<style>p{margin:0;height:100px}</style><p>one x</p><p>two</p><p>three x</p><p>four</p><p>five x</p>`)
	if n := p.FindText("x", FindOptions{}); n != 3 {
		t.Fatalf("%d matches", n)
	}
	if a := p.FindActive(); a != 0 {
		t.Fatalf("active = %d, want the first in the viewport", a)
	}
	p.FindNext()
	p.FindNext()
	if a := p.FindActive(); a != 2 {
		t.Fatalf("active = %d, want 2", a)
	}
	if _, y := p.ScrollOffset(p.Tree().Root()); y <= 0 {
		t.Fatalf("the page did not scroll to the third match: %v", y)
	}
	if !p.FindNext() || p.FindActive() != 0 {
		t.Fatalf("FindNext did not wrap, active %d", p.FindActive())
	}
	if txt := p.SelectedText(); !strings.Contains(txt, "x") {
		t.Fatalf("selection = %q", txt)
	}
	p.FindText("x", FindOptions{NoWrap: true})
	p.FindPrevious()
	if p.FindPrevious() {
		t.Fatal("FindPrevious wrapped with NoWrap")
	}
}

// A button's label is content like any other: it is found, highlighted and
// scrolled to.
func TestFindInButton(t *testing.T) {
	p, _ := findTestPage(t, `<p>Press</p><div style="height:3000px"></div><button id=b><span>Pre</span><b>ss</b> me</button>`)
	if n := p.FindText("Press me", FindOptions{}); n != 1 {
		t.Fatalf("%d matches, want 1", n)
	}
	m := p.FindMatches()[0]
	if m.InControl || len(m.Rects) == 0 {
		t.Fatalf("match = %+v", m)
	}
	b, _ := p.BoundingClientRect(byID(t, p, "b"))
	if _, y := p.ScrollOffset(p.Tree().Root()); y <= 0 || b.Y < 0 || b.Y+b.H > 200 {
		t.Fatalf("not scrolled to the button: offset %v, button %v", y, b)
	}
	for _, r := range m.Rects {
		if r.X < b.X || r.X+r.W > b.X+b.W || r.Y < b.Y-1 || r.Y+r.H > b.Y+b.H+1 {
			t.Fatalf("rect %v outside the button %v", r, b)
		}
	}
	filled := 0
	for _, it := range paintList(t, p).Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == findActiveFill {
			filled++
		}
	}
	if filled == 0 {
		t.Fatal("no highlight in the button")
	}
}

// Text in closed details and hidden=until-found content is found; making a
// match active fires beforematch at each until-found ancestor, then shows it.
func TestFindRevealsHiddenContent(t *testing.T) {
	p, _ := findTestPage(t, `<details id=d><summary>sum</summary><div id=h hidden=until-found><div id=g hidden=until-found><span id=s>needle</span></div></div></details>`)
	var edits []string
	p.SetAttributeEditor(func(e AttributeEdit) {
		edits = append(edits, p.Tag(e.Node)+":"+e.Name)
	})
	var got []string
	for _, id := range []string{"h", "g"} {
		id := id
		p.AddEventListener(byID(t, p, id), EventBeforeMatch, func(e *Event) {
			if e.Target == e.CurrentTarget {
				got = append(got, id)
			}
		}, ListenerOptions{})
	}
	if n := p.FindText("needle", FindOptions{}); n != 1 {
		t.Fatalf("%d matches in hidden content, want 1", n)
	}
	want := []string{"h", "g"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("beforematch order = %v, want outermost first %v", got, want)
	}
	wantEdits := "details:open div:hidden div:hidden"
	if strings.Join(edits, " ") != wantEdits {
		t.Fatalf("edits = %v, want %s", edits, wantEdits)
	}
}

func TestFindLimitsAndEmptyQuery(t *testing.T) {
	p, _ := findTestPage(t, `<p>`+strings.Repeat("a ", 30000)+`</p>`)
	if n := p.FindText("a", FindOptions{}); n != maxFindMatches {
		t.Fatalf("matches = %d, want the limit %d", n, maxFindMatches)
	}
	if n := p.FindText("", FindOptions{}); n != 0 || p.FindCount() != 0 {
		t.Fatal("an empty query did not clear")
	}
}

func TestFindHighlightPaints(t *testing.T) {
	p, _ := findTestPage(t, `<p style="margin:0">aa bb aa</p>`)
	p.FindText("aa", FindOptions{})
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	yellow, orange := 0, 0
	for _, it := range l.Items() {
		if it.Kind != ItemFillRect {
			continue
		}
		switch it.Paint.Color {
		case findFill:
			yellow++
		case findActiveFill:
			orange++
		}
	}
	if yellow != 1 || orange != 1 {
		t.Fatalf("highlights: %d yellow, %d orange; want 1 and 1", yellow, orange)
	}
	p.ClearFind()
	l2 := NewDisplayList()
	_ = p.Paint(l2, PaintOptions{})
	for _, it := range l2.Items() {
		if it.Kind == ItemFillRect && (it.Paint.Color == findFill || it.Paint.Color == findActiveFill) {
			t.Fatal("highlight left after ClearFind")
		}
	}
}

// Author rules for ::search-text and ::search-text:current set the colours of
// the highlights; the user agent's yellow and orange apply otherwise.
func TestFindHighlightFollowsAuthorStyle(t *testing.T) {
	p, _ := findTestPage(t, `<style>.x::search-text{background-color:#ff0000;color:#ffffff}.x::search-text:current{background-color:#0000ff}
.y::search-text{background-color:transparent}</style><p class=x style="margin:0">aa bb aa</p><p class=y style="margin:0">aa</p><p style="margin:0">aa</p>`)
	if n := p.FindText("aa", FindOptions{}); n != 4 {
		t.Fatalf("matches = %d, want 4", n)
	}
	l := NewDisplayList()
	if err := p.Paint(l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	got := map[Color]int{}
	for _, it := range l.Items() {
		if it.Kind == ItemFillRect {
			got[it.Paint.Color]++
		}
	}
	red, blue := rgb8(255, 0, 0), rgb8(0, 0, 255)
	if got[red] != 1 || got[blue] != 1 || got[findFill] != 1 || got[findActiveFill] != 0 {
		t.Fatalf("fills = %v: want one red, one blue (current), one default yellow, none for the transparent one", got)
	}
}

// Button inputs are found by the label they show, and a match does not run
// into or out of a button.
func TestFindButtonLabels(t *testing.T) {
	p, _ := findTestPage(t, `<div>ab<button style="display:inline">cd</button>ef</div><input type=submit><input type=reset value="Clear all"><input type=button value="Go on">`)
	for q, want := range map[string]int{"cd": 1, "abcd": 0, "cdef": 0, "Submit": 1, "Clear all": 1, "Go on": 1, "Reset": 0} {
		if n := p.FindText(q, FindOptions{}); n != want {
			t.Errorf("%q: %d matches, want %d", q, n, want)
			continue
		}
		if want == 1 {
			if m := p.FindMatches()[0]; len(m.Rects) == 0 {
				t.Errorf("%q: no box", q)
			}
			filled := false
			for _, it := range paintList(t, p).Items() {
				filled = filled || it.Kind == ItemFillRect && it.Paint.Color == findActiveFill
			}
			if !filled {
				t.Errorf("%q: no highlight", q)
			}
		}
	}
}
