package onerender

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"math"
	"testing"
)

// Filter Effects 2 section 3.1: isolation does not make a backdrop root, so
// no group but the filtered box's own may separate a backdrop-filter from what lies behind its isolating
// ancestor.
func TestIsolationIsNotBackdropRoot(t *testing.T) {
	_, l := paintPage(t, `<!doctype html><body style="margin:0"><div style="position:absolute;width:100px;height:100px;background:green"><div style="isolation:isolate"><div style="width:50px;height:50px;backdrop-filter:invert(1)"></div></div></div></body>`)
	if n := listKinds(l, ItemPushGroup); n != 1 {
		t.Fatalf("%d groups, want only the backdrop-filter box's own", n)
	}
}

// A cell holding a block-level table aligns on that table's first row, like
// any other cell content with a baseline.
func TestCellWithBlockTableAlignsOnItsFirstRow(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/20px sans-serif"><div style="display:table"><div style="display:table-row"><div style="display:table-cell"><div id=t style="display:table"><div style="display:table-row"><div style="display:table-cell">x</div></div></div></div><div style="display:table-cell;padding-top:10px">y</div></div></div></body>`, 400, 200)
	if r := rectOf(t, p, "t"); r.Y != 10 {
		t.Fatalf("inner table at y=%v, want 10 (the other cell's top padding)", r.Y)
	}
}

// A table stretched to its grid area still obeys max-width and min-width,
// which count the padding and border when the table is content-box.
func TestGridStretchedTableKeepsWidthLimits(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:grid;width:150px"><table id=a style="box-sizing:content-box;padding:5px;border:3px solid;max-width:50px"><td></td></table></div><div style="display:grid;width:150px"><table id=b style="min-width:80px;width:10px"><td></td></table></div></body>`, 400, 200)
	if r := rectOf(t, p, "a"); r.W != 66 {
		t.Errorf("max-width table is %v wide, want 66", r.W)
	}
	if r := rectOf(t, p, "b"); r.W != 80 {
		t.Errorf("min-width table is %v wide, want 80", r.W)
	}
}

// A scroll container with a percentage height in a table cell whose own
// height is auto has nothing to resolve against, so it is as tall as its
// content (CSS Tables 3 section 3.10.2 counts it as 0 only under a cell with
// a height in lengths).
func TestPercentHeightScrollerInAutoCell(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:table"><div id=a style="overflow:auto;height:100%"><div style="width:100px;height:100px"></div></div></div></body>`, 400, 300)
	if r := rectOf(t, p, "a"); r.H != 100 {
		t.Fatalf("scroller is %v tall, want 100", r.H)
	}
}

// A top-aligned table cell with a horizontal scrollbar is as tall as its
// height says: the bar sits inside the content height.
func TestTopAlignedCellKeepsBarInsideHeight(t *testing.T) {
	p := NewPage(Options{Width: 400, Height: 300, Fonts: loadTestFonts(t), Scrollbars: ScrollbarsClassic})
	if err := p.LoadDocument(parseHTML(t, `<body style="margin:0"><div style="width:100px;height:100px"><div style="display:table-cell;max-width:100px;height:100px;overflow-x:auto;vertical-align:top" id=c><div style="width:120px;height:50px"></div></div></div></body>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	if r := rectOf(t, p, "c"); r.H != 100 {
		t.Fatalf("cell is %v tall, want 100", r.H)
	}
}

// The row's length height comes from a sibling cell too, so the scroller of
// the other cell counts as 0 while rows are sized and keeps its min-height.
func TestPercentHeightScrollerBesideCellWithLengthHeight(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><div style="display:table"><div style="display:table-cell;height:100%;vertical-align:top"><div id=a style="overflow-y:auto;height:100%;min-height:100px"><div style="height:300px"></div></div></div><div style="display:table-cell;height:150px"></div></div></body>`, 400, 400)
	if r := rectOf(t, p, "a"); r.H != 100 {
		t.Fatalf("scroller is %v tall, want its min-height 100", r.H)
	}
}

// An inline-block whose content is a block-level table has no inner baseline
// from it, so the box aligns on its bottom edge (CSS 2.2 section 10.8.1).
func TestInlineBlockAroundBlockTableKeepsBottomBaseline(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0;font:20px/20px sans-serif"><div style="display:inline-block;height:100px"><div><table style="border-collapse:collapse"><tr><td style="padding:0;height:20px">x</td></tr></table></div></div><div id=s style="display:inline-block;height:10px"></div></body>`, 400, 200)
	if r := rectOf(t, p, "s"); r.Y != 90 {
		t.Fatalf("sibling at y=%v, want 90 (baseline at the inline-block's bottom edge)", r.Y)
	}
}

// CSS 2.2 section 17.6.2: in the collapsing model the half of the table's
// outer collapsed border inside its box is its border, so background-position
// measures from the padding edge inside it.
func TestCollapsedTableBackgroundOriginIsInsideHalfBorders(t *testing.T) {
	p := newTestPage(t, `<body style="margin:0"><table style="border-collapse:collapse;border:8px solid transparent;background:linear-gradient(red,blue) 0 0/10px 10px no-repeat"><tr><td style="padding:0;border:0"><div style="width:20px;height:20px"></div></td></tr></table></body>`, 400, 200)
	found := false
	for _, it := range paintKinds(t, p) {
		if near(it.Rect.W, 10) && near(it.Rect.H, 10) {
			found = true
			if !near(it.Rect.X, 4) || !near(it.Rect.Y, 4) {
				t.Fatalf("background tile at (%v,%v), want (4,4)", it.Rect.X, it.Rect.Y)
			}
		}
	}
	if !found {
		t.Fatal("no 10x10 background tile painted")
	}
}

// orientedPNG returns a 4x2 PNG (as a data: URL) whose Exif orientation is 6,
// a quarter turn, so it measures 2x4 when oriented and 4x2 as stored.
func orientedPNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 4, 2))
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	// 8 byte signature, then the 25 byte IHDR chunk.
	exif := []byte{'M', 'M', 0, '*', 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0}
	chunk := make([]byte, 0, len(exif)+12)
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(exif)))
	chunk = append(chunk, "eXIf"...)
	chunk = append(chunk, exif...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	out := append(append(append([]byte{}, raw[:33]...), chunk...), raw[33:]...)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out)
}

// CSS Images 3 section 5.2: image-orientation inherits, so an image made by a
// pseudo-element keeps the stored orientation when an ancestor says none.
func TestGeneratedImageInheritsImageOrientation(t *testing.T) {
	u := orientedPNG(t)
	for _, c := range []struct {
		style string
		h     float64
	}{{"image-orientation:none", 2}, {"", 4}} {
		p := newTestPage(t, `<style>#d::before{content:url(`+u+`)}</style><body style="margin:0;font:0/0 sans-serif"><div id=d style="`+c.style+`"></div></body>`, 400, 200)
		if r := rectOf(t, p, "d"); !near(r.H, c.h) {
			t.Fatalf("%q: height %v, want %v", c.style, r.H, c.h)
		}
	}
}

// An inward offset of a diamond moves each edge by the offset measured
// across the edge, not along an axis (CSS Borders 4 section 3.9.4).
func TestOffsetPolygonMovesEdgesByTrueDistance(t *testing.T) {
	var pb PathBuilder
	pb.MoveTo(50, 0)
	pb.LineTo(100, 50)
	pb.LineTo(50, 100)
	pb.LineTo(0, 50)
	pb.Close()
	o, ok := offsetPolygon(pb.P, -10)
	if !ok {
		t.Fatal("a diamond has an offset")
	}
	// The top vertex of a right-angled corner moves in by d*sqrt(2).
	b := o.Bounds()
	w := 100 - 2*10*math.Sqrt2
	if !near(b.W, w) || !near(b.H, w) {
		t.Fatalf("offset diamond is %vx%v, want %v square", b.W, b.H, w)
	}
	if _, ok := offsetPolygon(pb.P, -80); ok {
		t.Fatal("an offset past the inradius must be refused")
	}
}

// A double outline around a shaped box is two rings that follow the shape.
func TestShapedDoubleOutlineIsTwoRings(t *testing.T) {
	_, l := paintPage(t, `<!doctype html><body style="margin:30px"><div style="width:40px;height:100px;border-shape:polygon(50% 0,100% 50%,50% 100%,0 50%);outline:30px double blue"></div></body>`)
	n := 0
	for _, it := range l.Items() {
		if it.Kind == ItemFillPath && it.Paint.Color == (Color{B: 1, A: 1}) {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d blue path fills, want the two rings of a double outline", n)
	}
}
