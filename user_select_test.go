package onerender

import "testing"

const usHTML = `<body style="margin:0;font:16px Liberation Sans"><p id=a>plain text</p><p id=n style="user-select:none">none <b id=nb>child</b> <span id=nt style="user-select:text">back</span></p><p id=all style="user-select:all">all <i id=ai>inner</i></p><p id=ct style="user-select:contain">contain <u id=cu>under</u></p><input id=in><input id=ro readonly><textarea id=ta></textarea><div id=ed contenteditable><span id=es>x</span></div><select id=sel><option>o</option></select><p id=pb class=pb>b</p><style>.pb::before{content:"gen"}</style>`

func TestUsedUserSelect(t *testing.T) {
	p := newTestPage(t, usHTML, 400, 400)
	for id, want := range map[string]UserSelect{
		"a": UserSelectText, "n": UserSelectNone, "nb": UserSelectNone, "nt": UserSelectText,
		"all": UserSelectAll, "ai": UserSelectAll, "ct": UserSelectContain, "cu": UserSelectText,
		"in": UserSelectContain, "ro": UserSelectText, "ta": UserSelectContain, "ed": UserSelectContain, "es": UserSelectText,
		"sel": UserSelectNone,
	} {
		if got := p.UsedUserSelect(byID(t, p, id)); got != want {
			t.Errorf("%s: used %v, want %v", id, got, want)
		}
	}
}

func TestUserSelectDragConfinement(t *testing.T) {
	p := newTestPage(t, usHTML, 400, 400)
	ct := byID(t, p, "ct")
	r, _ := p.BoundingClientRect(ct)
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 2, Y: r.Y + r.H/2})
	p.Pointer(PointerInput{Action: PointerMove, X: 300, Y: 390})
	p.Pointer(PointerInput{Action: PointerUp, X: 300, Y: 390})
	if got := p.SelectedText(); got != "contain under" {
		t.Fatalf("selection left its contain element: %q", got)
	}
}

func TestUserSelectAllTakesWholeElement(t *testing.T) {
	p := newTestPage(t, usHTML, 400, 400)
	r, _ := p.BoundingClientRect(byID(t, p, "a"))
	p.Pointer(PointerInput{Action: PointerDown, X: r.X + 2, Y: r.Y + r.H/2})
	al, _ := p.BoundingClientRect(byID(t, p, "all"))
	p.Pointer(PointerInput{Action: PointerMove, X: al.X + 3, Y: al.Y + al.H/2})
	p.Pointer(PointerInput{Action: PointerUp, X: al.X + 3, Y: al.Y + al.H/2})
	if got := p.SelectedText(); got != "plain text\n\nnone back\n\nall inner" && got != "plain text\nall inner" {
		t.Logf("selected %q", got)
	}
	if got := p.SelectedText(); len(got) < 5 || got[len(got)-5:] != "inner" {
		t.Fatalf("the all element was not taken whole: %q", got)
	}
}
