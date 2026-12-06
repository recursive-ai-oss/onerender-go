package pdf

import (
	"bytes"
	"errors"
	"testing"

	"recursiveai.org/go/onepdf"
	"recursiveai.org/go/onerender"
)

// pageOf lays out html in a page of the given content size and paints it with
// tags.
func pageOf(t *testing.T, html string, w, h float64) (*onerender.Page, *onerender.DisplayList) {
	t.Helper()
	p := onerender.NewPage(onerender.Options{Width: w, Height: h, Fonts: onerender.NewRegisteredFonts(), Print: true})
	if err := p.LoadDocument(parse(t, html)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{Tags: true}); err != nil {
		t.Fatal(err)
	}
	return p, l
}

func linkCount(t *testing.T, b []byte) int {
	t.Helper()
	d, err := onepdf.OpenBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for pg := range d.Pages() {
		n += len(pg.Links())
	}
	return n
}

// A link to an anchor is kept exactly when a destination of that name is
// added before the file is finished, whether it is added before or after the
// pages that link to it.
func TestLinkNeedsOnlyItsDestination(t *testing.T) {
	finish := func(addDest bool) int {
		p, l := pageOf(t, `<p><a href="#t">go</a></p><p id="t">target</p>`, 300, 200)
		w, err := NewWriter(Options{Pixels: p})
		if err != nil {
			t.Fatal(err)
		}
		if err := w.AddPage(l, 300, 200); err != nil {
			t.Fatal(err)
		}
		if got := w.LinkTargets(); len(got) != 1 || got[0] != "t" {
			t.Fatalf("link targets %v", got)
		}
		if addDest {
			if err := w.AddDestination("t", 0, 40); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		if _, err := w.Finish(&out); err != nil {
			t.Fatal(err)
		}
		return linkCount(t, out.Bytes())
	}
	if n := finish(true); n != 1 {
		t.Errorf("with a destination: %d links, want 1", n)
	}
	if n := finish(false); n != 0 {
		t.Errorf("without a destination: %d links, want 0", n)
	}
}

// Regions of one list can be written on pages of different setups in one
// file; a zero setup means Options.Page.
func TestRegionsWithTheirOwnSetups(t *testing.T) {
	p, l := pageOf(t, `<p>one</p><div style="height:600px"></div><p>two</p>`, 300, 200)
	w, err := NewWriter(Options{Page: PageSetup{Width: 400, Height: 300, Margin: [4]float64{10, 10, 10, 10}}, Pixels: p})
	if err != nil {
		t.Fatal(err)
	}
	r := onerender.Rect{W: 300, H: 200}
	for _, s := range []PageSetup{{}, Letter, {Width: 200, Height: 100}} {
		if err := w.AddRegion(l, r, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.AddRegion(l, r, PageSetup{Width: 3, Height: 100}); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("a setup that cannot make a page: %v", err)
	}
	var out bytes.Buffer
	if _, err := w.Finish(&out); err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]float64{{300, 225}, {612, 792}, {150, 75}}
	if d.PageCount() != len(want) {
		t.Fatalf("%d pages", d.PageCount())
	}
	for i, wh := range want {
		pg, _ := d.Page(i)
		mb := pg.MediaBox()
		if mb.X1-mb.X0 != wh[0] || mb.Y1-mb.Y0 != wh[1] {
			t.Errorf("page %d is %v, want %v points", i, mb, wh)
		}
	}
}

// AddPaged writes every page of a paged document, tagged, with the sizes the
// page boxes have, and refuses a document that stopped at its page limit.
func TestAddPaged(t *testing.T) {
	p := onerender.NewPage(onerender.Options{Width: 200, Height: 100, Fonts: onerender.NewRegisteredFonts(), Print: true})
	if err := p.LoadDocument(parse(t, `<html lang=en><h1>A</h1><p style="break-before:page">B</p><p style="break-before:page">C</p>`)); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	po := onerender.PagedOptions{Width: 300, Height: 200, Margin: [4]float64{20, 20, 20, 20}, MaxPages: 10}
	pd := p.Paginate(po)
	w, err := NewWriter(Options{Pixels: p})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.AddPaged(pd); err != nil {
		t.Fatal(err)
	}
	if w.PageCount() != 3 || w.PageCount() != len(pd.Pages) {
		t.Fatalf("%d pages, document has %d", w.PageCount(), len(pd.Pages))
	}
	var out bytes.Buffer
	if _, err := w.Finish(&out); err != nil {
		t.Fatal(err)
	}
	d, err := onepdf.OpenBytes(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !d.IsTagged() {
		t.Error("AddPaged did not tag the pages")
	}
	pg, _ := d.Page(2)
	if mb := pg.MediaBox(); mb.X1-mb.X0 != 225 || mb.Y1-mb.Y0 != 150 {
		t.Errorf("page size %v, want 225 by 150 points", mb)
	}

	po.MaxPages = 2
	cut := p.Paginate(po)
	if !cut.Truncated {
		t.Fatal("pagination did not stop at the page limit")
	}
	w2, _ := NewWriter(Options{})
	if err := w2.AddPaged(cut); !errors.Is(err, ErrMaxPages) || !errors.Is(err, onerender.ErrLimit) {
		t.Errorf("truncated document: %v", err)
	}
	if err := w2.AddPaged(nil); !errors.Is(err, onerender.ErrInvalidArgument) {
		t.Errorf("nil document: %v", err)
	}
}

// The package's defaults do not read the exported A4 and Letter values.
func TestDefaultPageIgnoresExportedValues(t *testing.T) {
	old := A4
	defer func() { A4 = old }()
	A4.Width = 5
	if err := (Options{}).Validate(); err != nil {
		t.Fatal(err)
	}
	o := Options{}
	if got := o.page(); got != defaultPage || got.Width < 700 {
		t.Errorf("the default page is %+v", got)
	}
	w, err := NewWriter(Options{})
	if err != nil {
		t.Fatal(err)
	}
	_, l := pageOf(t, `<p>x`, 300, 200)
	if err := w.AddRegion(l, onerender.Rect{W: 300, H: 200}, PageSetup{}); err != nil {
		t.Errorf("a region on the default page after A4 was changed: %v", err)
	}
}

// Every sentinel and the errors that must match it.
func TestSentinelMatches(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want []error
	}{
		{"ErrProfile", ErrProfile, []error{ErrRender}},
		{"ErrMaxPages", ErrMaxPages, []error{ErrRender, onerender.ErrLimit}},
		{"ErrRender", ErrRender, nil},
		{"ErrFinished", ErrFinished, nil},
	}
	for _, c := range cases {
		if !errors.Is(c.err, c.err) {
			t.Errorf("%s does not match itself", c.name)
		}
		for _, w := range c.want {
			if !errors.Is(c.err, w) {
				t.Errorf("%s does not match %v", c.name, w)
			}
		}
	}
	if errors.Is(ErrRender, onerender.ErrLimit) || errors.Is(ErrProfile, onerender.ErrLimit) {
		t.Error("a non-limit error matches ErrLimit")
	}
}
