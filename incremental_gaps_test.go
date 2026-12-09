package onerender

import (
	"testing"

	"recursiveai.org/go/onehtml"
)

// Each case edits a style attribute through the incremental path and compares
// the page with a full layout of the edited document.

func setStyleAt(path []int, css string) func(*onehtml.Editor, *onehtml.Document) {
	return func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(nodeAt(d, path), "style", css)
	}
}

func TestIncrementalGapInlineBlockInInline(t *testing.T) {
	src := `<body><b><span style="display:inline-block;width:40px">x y z</span> tail</b></body>`
	if d := editDiff(t, src, setStyleAt([]int{1, 0, 0}, "display:inline-block;width:120px")); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapRelativeFloat(t *testing.T) {
	src := `<body><div style="float:left;width:40px;height:20px">a</div>text</body>`
	if d := editDiff(t, src, setStyleAt([]int{1, 0}, "float:left;width:40px;height:20px;position:relative;top:5px;left:7px")); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapRootFontSize(t *testing.T) {
	src := `<html style="font-size:16px"><body><p>hello world this wraps around</p></body></html>`
	edit := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(d.DocumentElement(), "style", "font-size:30px")
	}
	if d := editDiff(t, src, edit); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapAbsFlexLineHeight(t *testing.T) {
	src := `<body><div style="position:absolute;display:flex;top:0;left:0">flex text</div></body>`
	if d := editDiff(t, src, setStyleAt([]int{1, 0}, "position:absolute;display:flex;top:0;left:0;line-height:40px")); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapEmptyInlineDiv(t *testing.T) {
	src := `<body><div style="display:inline"></div>x</body>`
	for _, css := range []string{"display:inline;font-size:30px", "display:inline-block;font-size:30px"} {
		if d := editDiff(t, `<body><div style="display:inline-block"></div>x</body>`, setStyleAt([]int{1, 0}, css)); d != "" {
			t.Fatal(css, d)
		}
	}
	_ = src
}

func TestIncrementalGapGridVW(t *testing.T) {
	for _, tracks := range []string{
		"grid-template-columns:20vw 1fr;grid-template-rows:10vh auto",
		"grid-template-columns:repeat(auto-fill,minmax(20vw,1fr))",
		"grid-template-columns:calc(10vw + 5px) 1fr;grid-auto-rows:minmax(5vh,auto)",
		"grid-template-columns:repeat(3,minmax(0,30vw));gap:2vw",
		"grid-template-areas:'a b';grid-template-columns:min(30vw,100px) max(10vw,20px)",
	} {
		src := `<body style="margin:0"><div style="display:grid;` + tracks + `"><p>a</p><p>b</p><p>c</p></div></body>`
		doc := parseHTML(t, src)
		inc := NewPage(Options{Width: 300, Height: 200, Fonts: loadTestFonts(t)})
		if err := inc.LoadDocument(doc); err != nil {
			t.Fatal(err)
		}
		inc.Layout()
		inc.SetViewport(600, 500)
		inc.Layout()
		full := NewPage(Options{Width: 600, Height: 500, Fonts: loadTestFonts(t)})
		_ = full.LoadDocument(doc)
		full.Layout()
		if a, b := dumpGeometry(inc), dumpGeometry(full); a != b {
			t.Errorf("%s\n%s", tracks, firstDiff(a, b))
		}
	}
}

func TestIncrementalGapEmptyInlineInherits(t *testing.T) {
	src := `<body><div style="font-size:16px">a longer run of words<div style="display:inline"></div></div></body>`
	if d := editDiff(t, src, setStyleAt([]int{1, 0}, "font-size:20px")); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapMoveEmptyInline(t *testing.T) {
	src := `<body><div style="font-size:20px">a longer run of words</div><span></span></body>`
	move := func(ed *onehtml.Editor, d *onehtml.Document) {
		if err := ed.AppendChild(nodeAt(d, []int{1, 0}), nodeAt(d, []int{1, 1})); err != nil {
			t.Fatal(err)
		}
	}
	if d := editDiff(t, src, move); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapRootDisplay(t *testing.T) {
	src := `<html style="display:inline"><body style="float:left;width:40px;margin:0">text</body></html>`
	edit := func(ed *onehtml.Editor, d *onehtml.Document) {
		_ = ed.SetAttribute(d.DocumentElement(), "style", "display:flex")
	}
	if d := editDiff(t, src, edit); d != "" {
		t.Fatal(d)
	}
}

func TestIncrementalGapMoveNestedEmptyInline(t *testing.T) {
	src := `<body><span style="font-size:20px"><b></b></span><i><u><s></s></u></i></body>`
	move := func(ed *onehtml.Editor, d *onehtml.Document) {
		if err := ed.AppendChild(nodeAt(d, []int{1, 0}), nodeAt(d, []int{1, 1, 0})); err != nil {
			t.Fatal(err)
		}
	}
	if d := editDiff(t, src, move); d != "" {
		t.Fatal(d)
	}
}

// A relatively positioned block in column strips keeps its offset only once:
// relaying out its container must not add the offset again.
func TestIncrementalGapRelativeInColumns(t *testing.T) {
	src := `<body><div style="columns:2;orphans:3;widows:3"><ul style="position:relative;top:5px;left:7px"><li>one two three</li><li>four five six</li></ul></div><div style="columns:2">tail</div></body>`
	for _, edit := range []func(*onehtml.Editor, *onehtml.Document){
		setStyleAt([]int{1, 1}, "display:none"),
		setStyleAt([]int{1, 0}, "columns:2;orphans:3;widows:3;display:list-item"),
		setStyleAt([]int{1, 0}, "columns:3"),
	} {
		if d := editDiff(t, src, edit); d != "" {
			t.Fatal(d)
		}
	}
}
