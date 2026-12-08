package onerender

import "testing"

// A rule list assigns its values to the gaps in order, the auto repeater taking
// the ones between the leading and trailing values.
func TestGapListAssignment(t *testing.T) {
	src := `<style>body{margin:0}#g{display:grid;grid-template-columns:repeat(6,10px);column-gap:10px;width:200px;height:20px;
column-rule-style:solid;column-rule-color:red;column-rule-width:1px,repeat(auto,2px,3px),4px}</style><div id=g><i></i><i></i><i></i><i></i><i></i><i></i></div>`
	got := gapRects(t, src, Color{1, 0, 0, 1})
	want := []float64{1, 2, 3, 2, 4}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, w := range want {
		if got[i].W != w {
			t.Errorf("gap %d is %v wide, want %v", i, got[i].W, w)
		}
	}
}

// rule-inset moves the ends of a rule: cap values at the container's edge,
// junction values where another rule crosses.
func TestGapInsetShorthand(t *testing.T) {
	src := `<style>body{margin:0}#g{display:grid;grid-template:20px 20px/50px 50px;gap:10px;width:110px;column-rule:2px solid red;row-rule:2px solid blue;
column-rule-break:intersection;column-rule-inset:1px 3px / 2px 4px}#g i{background:#ccc}</style><div id=g><i></i><i></i><i></i><i></i></div>`
	got := gapRects(t, src, Color{1, 0, 0, 1})
	// The rule is cut at the crossing row gap (20 to 30). Cap insets 1 and 3
	// apply at the container's edges, junction insets 2 and 4 at the cut.
	want := []Rect{{54, 1, 2, 15}, {54, 32, 2, 15}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("segment %d is %v, want %v", i, got[i], want[i])
		}
	}
}

// gapRects returns the rectangles the gap decoration of the test pages paints,
// recognised by their colour.
func gapRects(t *testing.T, src string, col Color) []Rect {
	t.Helper()
	p := newTestPage(t, src, 400, 300)
	var dl DisplayList
	p.Paint(&dl, PaintOptions{})
	var out []Rect
	for _, it := range dl.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == col {
			out = append(out, it.Rect)
		}
	}
	return out
}

func TestGapRulesGeometry(t *testing.T) {
	red := Color{1, 0, 0, 1}
	for _, c := range []struct {
		name, src string
		want      []Rect
	}{
		{"grid", `<style>body{margin:0}#g{display:grid;grid-template-columns:50px 50px;gap:10px;column-rule:2px solid red;row-rule:4px solid red}#g div{height:20px}</style><div id=g><div></div><div></div><div></div><div></div></div>`,
			[]Rect{{54, 0, 2, 50}, {0, 23, 110, 4}}},
		{"flex", `<style>body{margin:0}#g{display:flex;width:110px;gap:10px;column-rule:2px solid red}#g div{width:50px;height:20px}</style><div id=g><div></div><div></div></div>`,
			[]Rect{{54, 0, 2, 20}}},
		{"multicol", `<style>body{margin:0}#g{columns:2;column-gap:10px;width:110px;height:40px;column-rule:2px solid red}</style><div id=g>a<br>b<br>c<br>d</div>`,
			[]Rect{{54, 0, 2, 40}}},
	} {
		got := gapRects(t, c.src, red)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: rule %d is %v, want %v", c.name, i, got[i], c.want[i])
			}
		}
	}
}

// A flex container cut by column breaks shows its decoration piece by piece;
// a cut ends a decoration segment as a cap does.
func TestGapRulesInFragmentedFlex(t *testing.T) {
	red := Color{1, 0, 0, 1}
	got := gapRects(t, `<style>body{margin:0}.m{columns:3;height:47px;column-width:170px;width:510px}
#f{border:2px solid #888;display:flex;column-gap:10px;row-gap:10px;flex-wrap:wrap;width:170px;
column-rule:10px solid red;column-rule-break:intersection;column-rule-inset-cap-start:1px;column-rule-inset-cap-end:-1px;column-rule-inset-junction-start:2px}
.i{width:50px;height:50px}#four{width:100px}</style>
<div class=m><div id=f><div class=i></div><div class=i></div><div class=i></div><div class=i id=four></div><div class=i></div></div></div>`, red)
	want := []Rect{{52, 3, 10, 45}, {112, 3, 10, 45}, {315, 1, 10, 4}, {375, 1, 10, 4}, {365, 17, 10, 31}, {628, 1, 10, 18}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, w := range want {
		ok := false
		for _, g := range got {
			ok = ok || g == w
		}
		if !ok {
			t.Errorf("missing rule %v in %v", w, got)
		}
	}
}

// Wrapped columns have gutters between their rows as well as between columns,
// and the rows' gutters run across every column.
func TestGapRulesInWrappedMulticol(t *testing.T) {
	src := `<style>body{margin:0}.c{border:2px solid #888;width:200px;height:130px;column-height:60px;column-gap:10px;row-gap:10px;
column-rule:4px solid blue;row-rule:4px solid gold;column-wrap:wrap;column-width:60px;column-count:3;column-fill:auto}
p{height:60px;margin:0}</style>
<div class=c><p></p><p></p><p></p><p></p><p></p><p></p></div>`
	check := func(name string, col Color, want []Rect) {
		got := gapRects(t, src, col)
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
			return
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: rule %d is %v, want %v", name, i, got[i], want[i])
			}
		}
	}
	check("column", Color{0, 0, 1, 1}, []Rect{{65, 2, 4, 60}, {65, 72, 4, 60}, {135, 2, 4, 60}, {135, 72, 4, 60}})
	check("row", Color{1, 215.0 / 255, 0, 1}, []Rect{{2, 65, 200, 4}})
}

// In a vertical writing mode the column gaps (along the inline axis) run
// across the page and the row gaps run down it, whatever the container.
func TestGapRulesInVerticalWritingModes(t *testing.T) {
	red := Color{1, 0, 0, 1}
	items := `<div class=i></div><div class=i></div><div class=i></div><div class=i></div><div class=i></div><div class=i></div>`
	cases := map[string]string{
		"grid":     `.g{display:grid;grid-template:repeat(2,50px)/repeat(3,50px);gap:10px}.i{}`,
		"flex":     `.g{display:flex;flex-wrap:wrap;gap:10px}.i{width:50px;height:50px}`,
		"multicol": `.g{column-count:3;column-width:50px;column-height:50px;gap:10px;column-wrap:wrap}.i{width:50px;height:50px}`,
	}
	for name, css := range cases {
		for _, m := range []string{"vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr"} {
			got := gapRects(t, `<style>body{margin:0}`+css+`.g{column-rule:10px solid red;row-rule:10px solid red;width:110px;height:170px;writing-mode:`+m+`}</style><div class=g>`+items+`</div>`, red)
			want := map[Rect]bool{{0, 50, 110, 10}: true, {0, 110, 110, 10}: true, {50, 0, 10, 170}: true}
			if name != "grid" {
				// each line or row has gutters of its own
				want = map[Rect]bool{{0, 50, 50, 10}: true, {60, 50, 50, 10}: true, {0, 110, 50, 10}: true, {60, 110, 50, 10}: true, {50, 0, 10, 170}: true}
			}
			if len(got) != len(want) {
				t.Errorf("%s %s: got %v", name, m, got)
				continue
			}
			for _, r := range got {
				if !want[r] {
					t.Errorf("%s %s: unexpected rule %v in %v", name, m, r, got)
				}
			}
		}
	}
}

// Room that align-content leaves between the lines of a flex container is
// decorated in one piece, but not once the container is cut by column breaks.
func TestGapRuleInFreeSpaceOfFlexLines(t *testing.T) {
	page := func(wrap string) []Rect {
		return gapRects(t, `<style>body{margin:0}.m{columns:2;column-width:100px;height:60px;width:210px;column-gap:10px}#f{display:flex;flex-wrap:wrap;width:100px;height:100px;align-content:space-between;row-rule:5px solid red}.i{width:50px;height:20px}</style>`+wrap, Color{1, 0, 0, 1})
	}
	items := `<div id=f><div class=i></div><div class=i></div><div class=i></div><div class=i></div></div>`
	if got := page(items); len(got) != 1 {
		t.Errorf("whole container: %v", got)
	}
	if got := page(`<div class=m>` + items + `</div>`); len(got) != 0 {
		t.Errorf("cut container: %v", got)
	}
}

// A tree built in Go sets gap decorations through its declarations like any
// other property.
func TestBuilderGapDecorations(t *testing.T) {
	b := NewBuilder(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
	body := shell(t, b)
	g, _ := b.AddElement(body, "div")
	for k, v := range map[string]string{"display": "grid", "grid-template-columns": "50px 50px", "column-gap": "10px", "column-rule": "2px solid red", "row-rule-inset": "1px"} {
		if !b.SetProperty(g, k, v) {
			t.Fatalf("%s refused", k)
		}
	}
	for i := 0; i < 2; i++ {
		c, _ := b.AddElement(g, "div")
		b.SetProperty(c, "height", "20px")
	}
	if _, err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	var dl DisplayList
	b.Page().Paint(&dl, PaintOptions{})
	n := 0
	for _, it := range dl.Items() {
		if it.Kind == ItemFillRect && it.Paint.Color == (Color{1, 0, 0, 1}) {
			n++
			if it.Rect != (Rect{54, 0, 2, 20}) {
				t.Errorf("rule %v, want {54 0 2 20}", it.Rect)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d rules, want 1", n)
	}
}
