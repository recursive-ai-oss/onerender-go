package onerender

import "testing"

func marginBox(tb testing.TB, d *PagedDocument, page int, name string) MarginBox {
	tb.Helper()
	for _, mb := range d.Pages[page].MarginBoxes {
		if mb.Name == name {
			return mb
		}
	}
	tb.Fatalf("page %d has no %s margin box", page, name)
	return MarginBox{}
}

// Percentages resolve against the containing block of the margin box, an
// auto height fills it, and a box with a height and room to spare sits against
// the page area (CSS Paged Media 3 sections 5.3.2 and 5.3.3).
func TestMarginBoxPercentAndAutoSizes(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:500px 400px;margin:100px;
@top-left{border:solid;width:20%;height:20%;content:"a"}
@bottom-right{border:solid;content:"b"}}</style>x`, PagedOptions{})
	tl := marginBox(t, d, 0, "top-left").Rect
	// 20% of 300 plus a 3px border on each side, 20% of 100 plus the same;
	// the top margin box is pushed against the page area.
	if !near(tl.W, 66) || !near(tl.H, 26) || !near(tl.X, 100) || !near(tl.Y, 74) {
		t.Errorf("top-left %v, want 100,74 66x26", tl)
	}
	br := marginBox(t, d, 0, "bottom-right").Rect
	if !near(br.H, 100) || !near(br.Y, 300) {
		t.Errorf("bottom-right %v, want an auto height that fills the margin", br)
	}
}

// Auto margins in the fixed dimension centre the box, and in the other one
// count as zero.
func TestMarginBoxAutoMargins(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:500px 400px;margin:100px;
@top-left{border:solid;width:25px;height:25px;margin:auto;content:"a"}}</style>x`, PagedOptions{})
	r := marginBox(t, d, 0, "top-left").Rect
	if !near(r.X, 100) || !near(r.Y, 34.5) || !near(r.W, 31) {
		t.Errorf("top-left %v, want x 100, y 34.5, width 31", r)
	}
}

// A box taller than its margin, with every margin set, gives up the margin
// away from the page area.
func TestMarginBoxOverConstrained(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:500px 400px;margin:100px;
@top-left{border:solid;width:25px;height:25px;margin-top:90px;content:"a"}}</style>x`, PagedOptions{})
	r := marginBox(t, d, 0, "top-left").Rect
	if !near(r.Y, 69) {
		t.Errorf("top-left y %v, want 69 (flush with the page area)", r.Y)
	}
}

func TestMarginBoxQuotesNest(t *testing.T) {
	_, d := paginate(t, `<style>@page{margin:40px;@top-left{content:open-quote "a" open-quote "b" close-quote "c" close-quote}
@top-right{quotes:"[" "]" "{" "}";content:open-quote "a" open-quote "b" close-quote close-quote}}</style>x`, PagedOptions{})
	if got, want := marginBox(t, d, 0, "top-left").Text, "\u201ca\u2018b\u2019c\u201d"; got != want {
		t.Errorf("default quotes: %q, want %q", got, want)
	}
	if got, want := marginBox(t, d, 0, "top-right").Text, "[a{b}]"; got != want {
		t.Errorf("quotes property: %q, want %q", got, want)
	}
}

// A counter of the document continues through the pages, and one reset in a
// margin box is that box's own (CSS Paged Media 3 section 6.1).
func TestMarginBoxCounterScopes(t *testing.T) {
	_, d := paginate(t, `<style>html{counter-reset:foo 10}
@page{margin:40px;counter-increment:foo;@top-left{content:counter(foo)}
@bottom-left{counter-reset:foo 2;counter-increment:foo;content:counter(foo)}}</style>
<div style="break-after:page">a</div><div>b</div>`, PagedOptions{})
	for i, want := range [][2]string{{"11", "3"}, {"12", "3"}} {
		if got := marginBox(t, d, i, "top-left").Text; got != want[0] {
			t.Errorf("page %d top: %q, want %q", i+1, got, want[0])
		}
		if got := marginBox(t, d, i, "bottom-left").Text; got != want[1] {
			t.Errorf("page %d bottom: %q, want %q", i+1, got, want[1])
		}
	}
}

// Properties that do not apply in a margin context are ignored.
func TestMarginBoxIgnoresInapplicableProperties(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:400px;margin:100px;@top-left-corner{content:"x";position:relative;top:50px;left:90px;columns:2;rotate:45deg}}</style>x`, PagedOptions{})
	if mb := marginBox(t, d, 0, "top-left-corner"); !near(mb.Rect.X, 0) || !near(mb.Rect.Y, 0) || mb.Content.Children == nil {
		t.Errorf("corner %v", mb.Rect)
	}
}

// @page rules in layers cascade by layer order, and width, height and auto
// margins size the page area.
func TestPageContextWidthHeightAndAutoMargins(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:20em 7em;width:12em;height:3em;margin:auto}</style>x`, PagedOptions{})
	a := d.Pages[0].Area
	if !near(a.X, 64) || !near(a.Y, 32) || !near(a.W, 192) || !near(a.H, 48) {
		t.Errorf("area %v, want 64,32 192x48", a)
	}
	_, d = paginate(t, `<style>@page{size:500px;margin:50px;width:200px;height:300px}</style>x`, PagedOptions{})
	if s := d.Pages[0].Size; s != [2]float64{300, 400} {
		t.Errorf("an over-constrained page is %v, want 300x400", s)
	}
}

func TestPageBorderStyleAndOutline(t *testing.T) {
	_, d := paginate(t, `<style>@page{size:300px;margin:50px;border:10px dotted;outline:5px solid red;outline-offset:20px}</style>x`, PagedOptions{})
	pb := d.Pages[0]
	if pb.BorderStyle[0] != BorderDotted || pb.Outline != 5 || pb.OutlineOffset != 20 || pb.OutlineStyle != BorderSolid {
		t.Errorf("border %v outline %v/%v/%v", pb.BorderStyle, pb.Outline, pb.OutlineOffset, pb.OutlineStyle)
	}
	l := NewDisplayList()
	if err := d.PaintPage(l, 0, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	borders := 0
	for _, it := range l.Items() {
		if it.Kind == ItemBorder {
			borders++
		}
	}
	if borders != 2 {
		t.Errorf("%d border items, want the border and the outline", borders)
	}
}
