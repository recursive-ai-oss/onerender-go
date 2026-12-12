package accessibility_test

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"recursiveai.org/go/onehtml"
	onehtmla11y "recursiveai.org/go/onehtml/accessibility"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/accessibility"
)

const updaterPage = `<style>li{padding:2px}</style><div id=app>
<div id=r1 role=status>ready</div>
<ul id=list><li id=i1>one</li><li id=i2>two</li><li id=i3>three</li></ul>
<div id=r2 aria-live=polite><p id=m1>message</p></div>
<button id=b aria-label=Go>x</button>
<input id=in aria-labelledby=lab><span id=lab>Name</span>
</div>`

func findID(d *onehtml.Document, id string) (onehtml.Node, bool) {
	for n := range d.Root().Descendants() {
		if v, ok := n.Get("id"); ok && v == id {
			return n, true
		}
	}
	return onehtml.Node{}, false
}

func newUpdaterPage(t testing.TB, src string) *onerender.Page {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 800, Height: 600, Fonts: testFonts(t)})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	return p
}

// randomEdit picks an edit that touches live regions, labels, lists and text.
func randomEdit(r *rand.Rand, d *onehtml.Document, seq int) (onehtml.Edit, bool) {
	ids := []string{"app", "r1", "i1", "i2", "i3", "r2", "m1", "b", "in", "lab"}
	n, ok := findID(d, ids[r.Intn(len(ids))])
	if !ok {
		return onehtml.Edit{}, false
	}
	switch r.Intn(7) {
	case 0:
		return onehtml.SetAttribute(n, "aria-live", []string{"polite", "assertive", "off"}[r.Intn(3)]), true
	case 1:
		return onehtml.SetAttribute(n, "aria-busy", []string{"true", "false"}[r.Intn(2)]), true
	case 2:
		return onehtml.SetAttribute(n, "aria-label", fmt.Sprint("L", seq)), true
	case 3:
		if k := n.FirstChild(); k.Valid() && k.Kind() == onehtml.TextNode {
			return onehtml.ReplaceText(k, fmt.Sprint("text ", seq)), true
		}
		return onehtml.SetAttribute(n, "title", fmt.Sprint("t", seq)), true
	case 4:
		if n.Name() == "li" {
			return onehtml.InsertHTMLAfter(n, fmt.Sprintf("<li id=n%d>new %d</li>", seq, seq)), true
		}
		return onehtml.AppendHTML(n, fmt.Sprintf("<p id=a%d role=alert>added %d</p>", seq, seq)), true
	case 5:
		if n.Name() == "li" || n.Name() == "p" {
			return onehtml.RemoveNode(n), true
		}
		return onehtml.SetAttribute(n, "hidden", ""), true
	default:
		return onehtml.RemoveAttribute(n, "hidden"), true
	}
}

// The updater's facts equal a fresh collection after every random edit, and
// the change records equal those of a comparison of fresh trees.
func TestUpdaterEqualsFresh(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 4
	}
	patched := 0
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		p := newUpdaterPage(t, updaterPage)
		u := accessibility.NewUpdater(accessibility.Options{})
		if _, err := u.Facts(p); err != nil {
			t.Fatal(err)
		}
		for step := 0; step < 14; step++ {
			edit, ok := randomEdit(r, p.Document(), step)
			if !ok {
				continue
			}
			old := u.Tree()
			nd, cs, err := p.Document().Apply(edit)
			if err != nil {
				continue
			}
			if _, err := p.Update(nd, cs); err != nil {
				t.Fatal(err)
			}
			got, ch, err := u.Update(p, cs)
			if err != nil {
				t.Fatalf("seed %d step %d: %v", seed, step, err)
			}
			want, err := accessibility.FromPage(p, accessibility.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Nodes, want.Nodes) {
				t.Fatalf("seed %d step %d: patched facts differ from fresh facts", seed, step)
			}
			fresh, err := onehtmla11y.Tree(nd)
			if err != nil {
				t.Fatal(err)
			}
			wantCh := old.ChangesTo(fresh, cs)
			if ch.IsEmpty() != wantCh.IsEmpty() || len(ch.Added) != len(wantCh.Added) ||
				len(ch.Removed) != len(wantCh.Removed) || len(ch.Changed) != len(wantCh.Changed) ||
				len(ch.ChildLists) != len(wantCh.ChildLists) || len(ch.Moved) != len(wantCh.Moved) {
				t.Fatalf("seed %d step %d: changes %+v, want %+v", seed, step, ch, wantCh)
			}
			if u.Tree().UpdateInfo().Incremental {
				patched++
			}
		}
	}
	if patched == 0 {
		t.Error("no update patched the tree")
	}
}

// One attribute edit patches the tree and the live facts follow it.
func TestUpdaterPatchesOneEdit(t *testing.T) {
	p := newUpdaterPage(t, updaterPage)
	u := accessibility.NewUpdater(accessibility.Options{})
	f0, err := u.Facts(p)
	if err != nil {
		t.Fatal(err)
	}
	before := u.Tree()
	n, _ := findID(p.Document(), "m1")
	nd, cs, err := p.Document().Apply(onehtml.SetAttribute(n, "aria-busy", "true"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Update(nd, cs); err != nil {
		t.Fatal(err)
	}
	f1, ch, err := u.Update(p, cs)
	if err != nil {
		t.Fatal(err)
	}
	if info := u.Tree().UpdateInfo(); !info.Incremental {
		t.Errorf("the tree was built afresh: %+v", info)
	}
	if u.Tree() == before || ch.IsEmpty() {
		t.Errorf("no new tree or no changes: %+v", ch)
	}
	busy := func(f *accessibility.Facts) bool {
		for i := range f.Nodes {
			if v, _ := p.Tree().Attr(f.Nodes[i].ID, "id"); v == "m1" && f.Nodes[i].Kind == accessibility.KindElement {
				return f.Nodes[i].Busy
			}
		}
		return false
	}
	if busy(f0) || !busy(f1) {
		t.Errorf("busy before %v after %v", busy(f0), busy(f1))
	}
}

// A change set the page does not show, or one that skips an edit, is refused.
func TestUpdaterRefusesWrongChanges(t *testing.T) {
	p := newUpdaterPage(t, updaterPage)
	u := accessibility.NewUpdater(accessibility.Options{})
	if _, err := u.Facts(p); err != nil {
		t.Fatal(err)
	}
	n, _ := findID(p.Document(), "b")
	nd, cs, _ := p.Document().Apply(onehtml.SetAttribute(n, "title", "x"))
	if _, _, err := u.Update(p, cs); err != accessibility.ErrNotShown {
		t.Errorf("page not updated: %v", err)
	}
	if _, err := p.Update(nd, cs); err != nil {
		t.Fatal(err)
	}
	n2, _ := findID(nd, "b")
	nd2, cs2, _ := nd.Apply(onehtml.SetAttribute(n2, "title", "y"))
	_, _ = p.Update(nd2, cs2)
	if _, _, err := u.Update(p, cs2); err != onehtml.ErrStaleChanges {
		t.Errorf("skipped change set: %v", err)
	}
}
