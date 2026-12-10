package onerender

import (
	"math"
	"testing"
)


func boxOf(t *testing.T, p *Page, id string) Rect {
	t.Helper()
	r, ok := p.BoundingClientRect(byID(t, p, id))
	if !ok {
		t.Fatalf("%s has no box", id)
	}
	return r
}

// A range input with a list attribute naming a datalist is 22px high, even
// when the datalist is empty; a list naming nothing leaves it 16px.
func TestRangeWithDatalistIsTallerThanPlain(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><input id=a type=range list=x><datalist id=x></datalist><input id=b type=range list=none><input id=c type=range>`, 400, 200)
	for id, want := range map[string]float64{"a": 22, "b": 16, "c": 16} {
		if h := boxOf(t, p, id).H; h != want {
			t.Errorf("range %s is %v high, want %v", id, h, want)
		}
	}
}

// Date and time inputs use the monospace family by default and a picker
// button as large as the font plus four pixels (a clock a little larger).
// The sizes are Chrome's at the default 13.33px and at 20px.
func TestDateInputDefaultFontAndButton(t *testing.T) {
	p := newTestPage(t, `<!doctype html><body style="margin:0"><input id=d type=date style="display:block"><input id=e type=date style="display:block;font-size:20px;font-family:Liberation Sans"><input id=t type=time style="display:block">`, 800, 400)
	if r := boxOf(t, p, "d"); !nearTol(r.W, 124.33, 0.6) || !nearTol(r.H, 21.33, 0.6) {
		t.Errorf("default date input is %vx%v, want 124.33x21.33", r.W, r.H)
	}
	if ind, ok := p.ControlPart(byID(t, p, "d"), ControlPartPickerIndicator); !ok || !nearTol(ind.W, 17.33, 0.1) {
		t.Errorf("default date button %v, want 17.33 wide", ind)
	}
	if ind, ok := p.ControlPart(byID(t, p, "e"), ControlPartPickerIndicator); !ok || !nearTol(ind.W, 24, 0.1) {
		t.Errorf("20px date button %v, want 24 wide", ind)
	}
	if ind, ok := p.ControlPart(byID(t, p, "t"), ControlPartPickerIndicator); !ok || !nearTol(ind.W, 19.98, 0.1) {
		t.Errorf("default time button %v, want 19.98 wide", ind)
	}
}

// A file or colour input in a line sits on its text baseline or its swatch,
// so a line holding only one is as high as the control (standards mode,
// with and without zoom).
func TestFileAndColorInputsSitOnTheirBaselines(t *testing.T) {
	for _, z := range []string{"1", "2"} {
		zm := map[string]float64{"1": 1, "2": 2}[z]
		p := newTestPage(t, `<!doctype html><body style="margin:0;font:16px Liberation Sans"><div id=f style="zoom:`+z+`"><input type=file></div><div id=c style="zoom:`+z+`"><span id=s>x</span><input type=color></div>`, 800, 300)
		if h := boxOf(t, p, "f").H; !nearTol(h, 21*zm, 1) {
			t.Errorf("zoom %s: line with a file input is %v high, want %v", z, h, 21*zm)
		}
		if h := boxOf(t, p, "c").H; !nearTol(h, 27*zm, 1) {
			t.Errorf("zoom %s: line with a colour input is %v high, want %v", z, h, 27*zm)
		}
		// The text sits 7px (zoomed) below the line top: the swatch bottom is
		// the baseline.
		if y := boxOf(t, p, "s").Y - boxOf(t, p, "c").Y; !nearTol(y, 6.5*zm, 1) {
			t.Errorf("zoom %s: text starts %v below the line top, want about %v", z, y, 6.5*zm)
		}
	}
}

// The room a textarea keeps for a scrollbar is 15 device px whatever the
// zoom (Chrome: 347 wide at zoom 2, 181 at 1).
func TestTextareaScrollbarRoomIsNotZoomed(t *testing.T) {
	for z, want := range map[string]float64{"1": 181, "2": 347} {
		p := newTestPage(t, `<!doctype html><body style="margin:0"><div style="zoom:`+z+`"><textarea id=t></textarea></div>`, 800, 300)
		if w := boxOf(t, p, "t").W; !nearTol(w, want, 1) {
			t.Errorf("zoom %s: textarea is %v wide, want %v", z, w, want)
		}
	}
}

func nearTol(a, b, tol float64) bool { return math.Abs(a-b) <= tol }
