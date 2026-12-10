package accessibility_test

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
	"recursiveai.org/go/onerender/defaultfonts"
)

func testFonts(t testing.TB) *onerender.Fonts {
	t.Helper()
	f := &onerender.Fonts{}
	if _, err := f.AddPackage(defaultfonts.Package()); err != nil {
		t.Fatal(err)
	}
	return f
}

func facts(t testing.TB, html string, o *accessibility.Options) (*accessibility.Facts, *onerender.Page) {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 800, Height: 600, Fonts: testFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	var opt accessibility.Options
	if o != nil {
		opt = *o
	}
	f, err := accessibility.FromPage(p, opt)
	if err != nil {
		t.Fatal(err)
	}
	return f, p
}

// byID finds the element with an id attribute.
func byID(t testing.TB, f *accessibility.Facts, p *onerender.Page, id string) *accessibility.Node {
	t.Helper()
	for i := range f.Nodes {
		n := &f.Nodes[i]
		if n.Kind == accessibility.KindElement {
			if v, _ := p.Tree().Attr(n.ID, "id"); v == id {
				return n
			}
		}
	}
	t.Fatalf("no element #%s", id)
	return nil
}

func TestBoxesAndNoBoxes(t *testing.T) {
	f, p := facts(t, `<body style="margin:0"><div id=a style="width:100px;height:40px"></div><div id=n style="display:none"></div><div id=c style="display:contents"><i id=i>x</i></div><div id=h style="visibility:hidden;height:10px"></div>`, nil)
	if a := byID(t, f, p, "a"); !a.HasBox || a.Box != (onerender.Rect{X: 0, Y: 0, W: 100, H: 40}) {
		t.Errorf("a: %+v", a.Box)
	}
	if byID(t, f, p, "n").HasBox || byID(t, f, p, "c").HasBox {
		t.Error("display none and contents have no box")
	}
	if !byID(t, f, p, "h").HasBox {
		t.Error("visibility hidden keeps its box")
	}
	if !byID(t, f, p, "i").HasBox {
		t.Error("child of display: contents has a box")
	}
}

func TestPaintOrderFollowsTreeOrderOfLayers(t *testing.T) {
	// c is positioned with z-index auto, o has opacity: both paint in tree
	// order in step 8 of CSS 2.2 Appendix E, c first. z-index 2 paints after
	// z-index 1.
	f, p := facts(t, `<style>body{margin:0} div{width:50px;height:20px;background:#ccc} .p{position:absolute}</style>
<div id=a class=p style="z-index:2"></div><div id=b class=p style="z-index:1"></div><div id=c class=p></div>
<div id=o style="opacity:.5"></div><div id=h style="overflow:hidden"></div><div id=plain></div>`, nil)
	order := func(id string) int { return byID(t, f, p, id).PaintOrder }
	if !(order("c") < order("o") && order("o") < order("b") && order("b") < order("a")) {
		t.Errorf("order c=%d o=%d b=%d a=%d", order("c"), order("o"), order("b"), order("a"))
	}
	if order("plain") != 1 || order("h") <= 1 {
		t.Errorf("plain=%d h=%d: the root layer is 1, a clipping box is a layer of its own", order("plain"), order("h"))
	}
	for id, want := range map[string]bool{"a": true, "b": true, "c": false, "o": true, "h": false, "plain": false} {
		if got := byID(t, f, p, id).Stacking; got != want {
			t.Errorf("%s stacking = %v, want %v", id, got, want)
		}
	}
	if !f.Nodes[0].Stacking {
		t.Error("the root element begins a stacking context")
	}
}

func TestFlexItemWithZIndexIsAStackingContext(t *testing.T) {
	f, p := facts(t, `<div style="display:flex"><div id=i style="z-index:1;width:10px;height:10px"></div><div id=j style="width:10px;height:10px"></div></div>`, nil)
	if !byID(t, f, p, "i").Stacking || byID(t, f, p, "j").Stacking {
		t.Error("only the flex item with a z-index makes a context")
	}
}

func TestBackgroundBehindText(t *testing.T) {
	f, p := facts(t, `<style>body{margin:0;font:16px "Liberation Sans"} p{margin:0;padding:4px}</style>
<p id=a style="background:#336699;color:#fff">white on blue</p>
<div style="background:#ffeecc"><p id=d>wrapper</p></div>
<div style="background:#fff"><p id=b style="background:rgba(255,0,0,.5)">translucent</p></div>
<p id=c style="opacity:.6;background:#009900">faded</p>
<p id=g style="background:linear-gradient(#f00,#00f)">gradient</p>
<p id=e style="background:#abcdef"></p>
<div id=w style="background:#123"><p id=k><b>child</b></p></div>
<p id=m style="background:#eee;mix-blend-mode:multiply">x</p>`, nil)
	check := func(id, want string, opacity float32) {
		t.Helper()
		n := byID(t, f, p, id)
		if !n.HasText || n.TextOpacity != opacity {
			t.Errorf("%s: HasText=%v opacity=%v", id, n.HasText, n.TextOpacity)
		}
		got := ""
		if n.HasBackground {
			got = accessibility.FormatRGB(n.Background)
		}
		if got != want {
			t.Errorf("%s: background %q, want %q", id, got, want)
		}
	}
	check("a", "rgb(51, 102, 153)", 1)
	check("d", "rgb(255, 238, 204)", 1)
	check("b", "rgb(255, 127, 127)", 1)
	check("c", "rgb(102, 194, 102)", 0.6) // the fill fades with the group the text is in
	check("g", "rgb(255, 0, 0)", 1)       // a gradient counts as its first stop
	if n := byID(t, f, p, "e"); n.HasText {
		t.Error("an element with no text has no text facts")
	}
	if n := byID(t, f, p, "k"); n.HasText {
		t.Error("an element with an element child has no text facts")
	}
	if !byID(t, f, p, "m").HasText {
		t.Error("blend element has text")
	}
}

func TestBackgroundAbsentUnderImageOrFilter(t *testing.T) {
	f, p := facts(t, `<style>body{margin:0;font:16px "Liberation Sans"}</style>
<div id=i style="background:url(data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7);color:#000">image</div>
<div style="filter:blur(1px);background:#f00"><span id=f>x</span></div>
<div style="background:#fff"><div style="mix-blend-mode:multiply;background:#0f0;height:5px"></div><p id=after>after</p></div>`, nil)
	if byID(t, f, p, "i").HasBackground {
		t.Error("an image behind the text leaves no single colour")
	}
	if byID(t, f, p, "after").HasBackground == false {
		t.Error("a blended box that does not cover the text must not hide the colour")
	}
}

func TestBackgroundScanLimit(t *testing.T) {
	// Walking back from the text: the border and the shadow of the box come
	// before the white fill that lies behind it.
	const page = `<div style="background:#fff"><div id=a style="border:1px solid #f00;box-shadow:0 0 2px #000">text</div></div>`
	f, p := facts(t, page, &accessibility.Options{BackgroundScanLimit: 2})
	if byID(t, f, p, "a").HasBackground {
		t.Error("the scan limit stops the search")
	}
	f, p = facts(t, page, nil)
	if n := byID(t, f, p, "a"); !n.HasBackground || accessibility.FormatRGB(n.Background) != "rgb(255, 255, 255)" {
		t.Errorf("default limit finds the fill: %+v", n.Background)
	}
}

func TestTextBoxes(t *testing.T) {
	f, _ := facts(t, `<body style="margin:0;font:16px 'Liberation Sans';width:100px"><p>aaa bbb ccc ddd eee fff</p>`, nil)
	for _, n := range f.Nodes {
		if n.Kind == accessibility.KindText && strings.TrimSpace(n.Text) != "" {
			if len(n.TextBoxes) < 2 {
				t.Fatalf("expected the text to wrap into lines, got %d boxes", len(n.TextBoxes))
			}
			var all []string
			for _, b := range n.TextBoxes {
				all = append(all, strings.TrimSpace(b.Text))
				if b.Rect.W <= 0 || b.Rect.H <= 0 {
					t.Errorf("empty box %+v", b)
				}
			}
			if got := strings.Join(all, " "); got != "aaa bbb ccc ddd eee fff" {
				t.Errorf("text boxes cover %q", got)
			}
			return
		}
	}
	t.Fatal("no text node")
}

func TestGeneratedContent(t *testing.T) {
	f, p := facts(t, `<style>p::before{content:"[";color:#c00} p::after{content:"] end";display:block;height:20px} li{display:list-item}</style><p id=p>x</p>`, nil)
	var kinds []string
	for _, n := range f.Nodes {
		if n.Kind == accessibility.KindPseudo {
			if !n.HasBox {
				t.Errorf("%s has no box", n.Tag)
			}
			kinds = append(kinds, n.Tag+"="+n.Text)
			if h := f.Nodes[n.Parent]; h.ID != byID(t, f, p, "p").ID {
				t.Errorf("%s is under %v", n.Tag, h.Tag)
			}
		}
	}
	if got := strings.Join(kinds, ","); got != "::before=[,::after=] end" {
		t.Errorf("pseudo-elements %q", got)
	}
}

func TestFormState(t *testing.T) {
	f, p := facts(t, `<form><input id=t value=hello><input id=n type=number value=5><input id=c type=checkbox checked><input id=u type=checkbox><input id=h type=hidden value=h><input id=e>
<textarea id=ta>area
text</textarea><select id=s><option id=o1>one<option id=o2 selected>two<option id=o3>three</select>
<select id=m multiple><optgroup><option id=m1 selected>m1<option id=m2>m2</optgroup><option id=m3 selected>m3</select></form>`, nil)
	want := map[string]string{"t": "hello", "n": "5", "c": "on", "u": "on", "h": "h", "e": ""}
	for id, v := range want {
		n := byID(t, f, p, id)
		if !n.HasInputValue || n.InputValue != v {
			t.Errorf("%s: value %q (set %v), want %q", id, n.InputValue, n.HasInputValue, v)
		}
	}
	if !byID(t, f, p, "c").Checked || byID(t, f, p, "u").Checked {
		t.Error("checked")
	}
	if ta := byID(t, f, p, "ta"); !ta.HasTextValue || ta.TextValue != "area\ntext" {
		t.Errorf("textarea %q", ta.TextValue)
	}
	for id, sel := range map[string]bool{"o1": false, "o2": true, "o3": false, "m1": true, "m2": false, "m3": true} {
		if byID(t, f, p, id).Selected != sel {
			t.Errorf("option %s selected = %v", id, !sel)
		}
	}
}

func TestStylesRequested(t *testing.T) {
	f, p := facts(t, `<body style="font-family:'Liberation Sans'"><div id=a style="width:50%;margin:2px auto;letter-spacing:0">x</div><span id=n style="display:none">y</span>`,
		&accessibility.Options{Styles: []string{"display", "margin-left", "font-family", "letter-spacing", "-webkit-text-fill-color", "no-such-property"}})
	s := byID(t, f, p, "a").Styles
	for k, v := range map[string]string{"display": "block", "margin-left": "196px", "font-family": `"Liberation Sans"`, "letter-spacing": "normal", "-webkit-text-fill-color": "rgb(0, 0, 0)"} {
		if s[k] != v {
			t.Errorf("%s = %q, want %q", k, s[k], v)
		}
	}
	if _, ok := s["no-such-property"]; ok {
		t.Error("an unknown property is absent")
	}
	if byID(t, f, p, "n").Styles != nil {
		t.Error("an element without a box has no styles")
	}
}

func TestStandardStylesCopy(t *testing.T) {
	a := accessibility.StandardStyles()
	if len(a) != 96 {
		t.Fatalf("%d properties", len(a))
	}
	a[0] = "x"
	if accessibility.StandardStyles()[0] != "display" {
		t.Error("the list is shared")
	}
}

func TestNodeLimit(t *testing.T) {
	doc, _ := onehtml.ParseBytes([]byte(`<body>` + strings.Repeat("<p>x</p>", 50)))
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 300})
	_ = p.LoadDocument(doc)
	_, err := accessibility.FromPage(p, accessibility.Options{MaxNodes: 20})
	if !errors.Is(err, accessibility.ErrLimit) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeepDocument(t *testing.T) {
	// A very deep document needs no recursion in any walk.
	html := strings.Repeat("<div style=\"opacity:.99\">", 3000) + "deep" + strings.Repeat("</div>", 3000)
	f, _ := facts(t, html, &accessibility.Options{Styles: []string{"display"}})
	if len(f.Nodes) < 3000 {
		t.Errorf("%d nodes", len(f.Nodes))
	}
}

func TestFromLayoutEqualsFromPage(t *testing.T) {
	doc, _ := onehtml.ParseBytes([]byte(`<style>body{font:16px "Liberation Sans"}</style><div style="background:#ddd;opacity:.8">hello <b>world</b></div>`))
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 300, Fonts: testFonts(t)})
	_ = p.LoadDocument(doc)
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	a, err := accessibility.FromLayout(p, l, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Nodes) != len(b.Nodes) {
		t.Fatal("different node counts")
	}
	for i := range a.Nodes {
		x, y := a.Nodes[i], b.Nodes[i]
		if x.ID != y.ID || x.Box != y.Box || x.PaintOrder != y.PaintOrder || x.Background != y.Background || x.TextOpacity != y.TextOpacity {
			t.Fatalf("node %d differs: %+v %+v", i, x, y)
		}
	}
}

func TestFactsNodeLooksUpByID(t *testing.T) {
	f, p := facts(t, `<body style="margin:0"><div id=a style="width:10px;height:10px"></div><p id=b>text</p>`, nil)
	a := byID(t, f, p, "a")
	if got, ok := f.Node(a.ID); !ok || got != a {
		t.Errorf("Node(%d) = %v, %v; want the node of #a", a.ID, got, ok)
	}
	if _, ok := f.Node(onerender.NodeID(1 << 30)); ok {
		t.Error("an id the page does not have was found")
	}
}

func TestFromHTMLTakesStringsAndStopsOnCancel(t *testing.T) {
	o := accessibility.Options{Page: onerender.Options{Width: 100, Height: 50, Fonts: testFonts(t)}}
	f, err := accessibility.FromHTML(`<div id=x>hi</div>`, `div{width:30px;height:10px}`, o)
	if err != nil || len(f.Nodes) == 0 {
		t.Fatalf("FromHTML: %v, %d nodes", err, len(f.Nodes))
	}
	found := false
	for _, n := range f.Nodes {
		if n.Kind == accessibility.KindElement && n.Tag == "div" && n.Box.W == 30 {
			found = true
		}
	}
	if !found {
		t.Error("the extra style sheet did not apply")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := accessibility.FromHTMLContext(ctx, `<div>hi</div>`, "", o); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled FromHTMLContext returned %v", err)
	}
}

func TestBackgroundIsAnNRGBA(t *testing.T) {
	f, p := facts(t, `<style>body{margin:0;font:16px "Liberation Sans"} p{margin:0;background:#336699;color:#fff}</style><p id=p>hello</p>`, nil)
	n := byID(t, f, p, "p")
	if !n.HasBackground || n.Background != (color.NRGBA{R: 0x33, G: 0x66, B: 0x99, A: 255}) {
		t.Errorf("background %v (has %v)", n.Background, n.HasBackground)
	}
}

func TestShadowTreeFacts(t *testing.T) {
	f, p := facts(t, `<body style="margin:0"><div id=host><template shadowrootmode=open><p id=in style="margin:0;height:30px">in</p><slot></slot></template><b id=lit style="display:block;height:20px">a</b><i slot=none id=lost style="display:block">b</i></div>`, nil)
	in, lit := byID(t, f, p, "in"), byID(t, f, p, "lit")
	if !in.HasBox || in.Box.H != 30 {
		t.Errorf("shadow child: %+v", in)
	}
	// A slotted node is laid out after the shadow content that precedes the slot.
	if !lit.HasBox || lit.Box.Y != 30 {
		t.Errorf("slotted child: %+v", lit)
	}
	// A node naming a slot that does not exist is not in the flat tree.
	for i := range f.Nodes {
		if v, _ := p.Tree().Attr(f.Nodes[i].ID, "id"); v == "lost" && f.Nodes[i].Kind == accessibility.KindElement {
			t.Error("unassigned light child has facts")
		}
	}
	host := byID(t, f, p, "host")
	if in.Parent < 0 || f.Nodes[in.Parent].ID != host.ID {
		t.Errorf("shadow child's parent is not the host")
	}
}

// The date, time, colour and file inputs report the value their controls hold
// (the sanitized value, the colour as #rrggbb, a file's fake path).
func TestFormStateOfPickers(t *testing.T) {
	f, p := facts(t, `<form><input id=d type=date value=2024-02-30><input id=d2 type=date value=2024-02-29><input id=t type=time value="07:08:09.100">
<input id=l type=datetime-local value="2024-05-06 07:08:00"><input id=m type=month value=2024-13><input id=w type=week value=2020-W53>
<input id=c type=color value="#ABCDEF"><input id=c2 type=color value=red><input id=f type=file></form>`, nil)
	for id, v := range map[string]string{"d": "", "d2": "2024-02-29", "t": "07:08:09.100", "l": "2024-05-06T07:08", "m": "", "w": "2020-W53",
		"c": "#abcdef", "c2": "#ff0000", "f": ""} {
		n := byID(t, f, p, id)
		if !n.HasInputValue || n.InputValue != v {
			t.Errorf("%s: value %q (set %v), want %q", id, n.InputValue, n.HasInputValue, v)
		}
	}
	fid := byID(t, f, p, "f").ID
	p.SetFiles(fid, []onerender.File{{Name: "report.pdf", Size: 3}})
	f2, err := accessibility.FromPage(p, accessibility.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if n := byID(t, f2, p, "f"); n.InputValue != `C:\fakepath\report.pdf` {
		t.Errorf("file input value %q", n.InputValue)
	}
}
