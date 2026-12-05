package onerender

import (
	"errors"
	"math"
	"testing"
)

func solid(r, g, b float32) Paint { return SolidPaint(Color{r, g, b, 1}) }

func TestDisplayListScopesMustNest(t *testing.T) {
	l := NewDisplayList()
	if err := l.PushClipRect(MakeItemID(1, 1, 0), Rect{0, 0, 10, 10}); err != nil {
		t.Fatal(err)
	}
	if err := l.PushGroup(MakeItemID(1, 2, 0), 0.5, BlendNormal); err != nil {
		t.Fatal(err)
	}
	// the innermost scope is the group, not the clip
	if err := l.PopClip(); !errors.Is(err, ErrListMismatch) {
		t.Fatalf("PopClip inside a group: %v, want ErrListMismatch", err)
	}
	if err := l.Validate(); !errors.Is(err, ErrListUnclosed) {
		t.Fatalf("Validate with two open scopes: %v, want ErrListUnclosed", err)
	}
	if err := l.PopGroup(); err != nil {
		t.Fatal(err)
	}
	if err := l.PopClip(); err != nil {
		t.Fatal(err)
	}
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := l.Len(); got != 4 {
		t.Fatalf("Len = %d, want 4", got)
	}
}

func TestDisplayListRejectsBadInput(t *testing.T) {
	l := NewDisplayList()
	if err := l.FillRect(0, Rect{0, 0, 1, 1}, solid(1, 0, 0)); !errors.Is(err, ErrListID) {
		t.Errorf("zero id: %v, want ErrListID", err)
	}
	id := MakeItemID(7, 1, 0)
	if err := l.FillRect(id, Rect{0, 0, 1, 1}, solid(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := l.FillRect(id, Rect{0, 0, 1, 1}, solid(1, 0, 0)); !errors.Is(err, ErrListID) {
		t.Errorf("duplicate id: %v, want ErrListID", err)
	}
	nan := 0.0
	nan = nan / nan
	if err := l.FillRect(MakeItemID(8, 1, 0), Rect{nan, 0, 1, 1}, solid(1, 0, 0)); !errors.Is(err, ErrListRange) {
		t.Errorf("NaN coordinate: %v, want ErrListRange", err)
	}
	if err := l.FillRect(MakeItemID(9, 1, 0), Rect{0, 0, 2 * ListMaxCoordinate, 1}, solid(1, 0, 0)); !errors.Is(err, ErrListRange) {
		t.Errorf("huge coordinate: %v, want ErrListRange", err)
	}
	// a refused item leaves the list as it was
	if l.Len() != 1 {
		t.Errorf("Len = %d after refused items, want 1", l.Len())
	}
	if l.Find(id) != 0 || l.Find(MakeItemID(99, 1, 0)) != -1 {
		t.Error("Find does not locate items by id")
	}
}

func TestDisplayListDepthLimit(t *testing.T) {
	l := NewDisplayList()
	var err error
	n := 0
	for ; n < ListMaxScopeDepth+8; n++ {
		if err = l.PushClipRect(MakeItemID(uint32(n+1), 1, 0), Rect{0, 0, 10, 10}); err != nil {
			break
		}
	}
	if !errors.Is(err, ErrLimit) || n != ListMaxScopeDepth {
		t.Fatalf("opened %d scopes, error %v; want %d and ErrLimit", n, err, ListMaxScopeDepth)
	}
	if l.OpenDepth() != ListMaxScopeDepth {
		t.Fatalf("OpenDepth = %d", l.OpenDepth())
	}
	for i := 0; i < n; i++ {
		if err := l.PopClip(); err != nil {
			t.Fatal(err)
		}
	}
	// The refused push is still the list's first error.
	if err := l.Validate(); !errors.Is(err, ErrLimit) || !errors.Is(l.Err(), ErrLimit) {
		t.Fatalf("Validate = %v, Err = %v; want ErrLimit", err, l.Err())
	}
}

func TestDisplayListBoundsFollowTransformsAndClips(t *testing.T) {
	l := NewDisplayList()
	l.PushClipRect(MakeItemID(1, 1, 0), Rect{0, 0, 50, 50})
	l.PushTransform(MakeItemID(1, 2, 0), Matrix{1, 0, 0, 1, 40, 0})
	l.FillRect(MakeItemID(2, 1, 0), Rect{0, 0, 30, 30}, solid(0, 0, 1))
	l.PopTransform()
	l.PopClip()
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	it := l.Item(l.Find(MakeItemID(2, 1, 0)))
	if it.Local != (Rect{0, 0, 30, 30}) {
		t.Errorf("Local = %v", it.Local)
	}
	// moved right by 40 and cut by the clip at x = 50
	if it.Root != (Rect{40, 0, 10, 30}) {
		t.Errorf("Root = %v, want {40 0 10 30}", it.Root)
	}
}

func TestPatchTransformMovesWhatIsInside(t *testing.T) {
	build := func(dx float64) *DisplayList {
		l := NewDisplayList()
		l.PushTransform(MakeItemID(1, 1, 0), Matrix{1, 0, 0, 1, dx, 0})
		l.FillRect(MakeItemID(2, 1, 0), Rect{0, 0, 10, 10}, solid(1, 0, 0))
		l.PopTransform()
		return l
	}
	a, want := build(5), build(80)
	var d DamageRegion
	if err := a.PatchTransform(MakeItemID(1, 1, 0), Matrix{1, 0, 0, 1, 80, 0}, &d); err != nil {
		t.Fatal(err)
	}
	if !listsEqual(t, a, want) {
		t.Fatal("a patched list differs from one built with the new transform")
	}
	// the damage covers where the item was and where it went
	b := d.Bounds()
	if b.X > 5 || b.X+b.W < 90 {
		t.Errorf("damage %v does not cover x 5..90", b)
	}
	if err := a.PatchTransform(MakeItemID(2, 1, 0), Matrix{1, 0, 0, 1, 0, 0}, &d); !errors.Is(err, ErrListPatchTarget) {
		t.Errorf("patching a rect: %v, want ErrListPatchTarget", err)
	}
	if err := a.PatchOpacity(MakeItemID(1, 1, 0), 0.5, &d); !errors.Is(err, ErrListPatchTarget) {
		t.Errorf("patching opacity of a transform: %v, want ErrListPatchTarget", err)
	}
}

func TestPatchOpacity(t *testing.T) {
	build := func(o float64) *DisplayList {
		l := NewDisplayList()
		l.PushGroup(MakeItemID(1, 1, 0), o, BlendNormal)
		l.FillRect(MakeItemID(2, 1, 0), Rect{0, 0, 10, 10}, solid(1, 0, 0))
		l.PopGroup()
		return l
	}
	a := build(1)
	var d DamageRegion
	if err := a.PatchOpacity(MakeItemID(1, 1, 0), 0.25, &d); err != nil {
		t.Fatal(err)
	}
	if !listsEqual(t, a, build(0.25)) {
		t.Fatal("patched list differs from a list built with the new opacity")
	}
	if d.Empty() {
		t.Error("an opacity patch left no damage")
	}
}

// A transform or opacity patch on a warm retained list allocates nothing.
func TestPatchesDoNotAllocate(t *testing.T) {
	r := NewRetainedList()
	l := r.Begin()
	l.PushTransform(MakeItemID(1, 1, 0), Matrix{1, 0, 0, 1, 0, 0})
	l.PushGroup(MakeItemID(1, 2, 0), 1, BlendNormal)
	l.FillRect(MakeItemID(2, 1, 0), Rect{0, 0, 10, 10}, solid(1, 0, 0))
	l.PopGroup()
	l.PopTransform()
	if err := r.Commit(); err != nil {
		t.Fatal(err)
	}
	x := 0.0
	allocs := testing.AllocsPerRun(100, func() {
		x++
		r.PatchTransform(MakeItemID(1, 1, 0), Matrix{1, 0, 0, 1, x, 0})
		r.PatchOpacity(MakeItemID(1, 2, 0), 0.5)
		r.ClearDamage()
	})
	if allocs != 0 {
		t.Fatalf("patching allocates %v times per call, want 0", allocs)
	}
}

func TestComputeDamageCoversChangedItems(t *testing.T) {
	build := func(second Rect) *DisplayList {
		l := NewDisplayList()
		l.FillRect(MakeItemID(1, 1, 0), Rect{0, 0, 10, 10}, solid(1, 0, 0))
		l.FillRect(MakeItemID(2, 1, 0), second, solid(0, 1, 0))
		return l
	}
	prev, next := build(Rect{100, 100, 10, 10}), build(Rect{200, 100, 10, 10})
	var d DamageRegion
	ComputeDamage(prev, next, &d)
	b := d.Bounds()
	if b.X > 100 || b.X+b.W < 210 || b.Y > 100 || b.Y+b.H < 110 {
		t.Fatalf("damage %v does not cover both positions of the moved item", b)
	}
	if b.X < 100 {
		t.Fatalf("damage %v reaches the unchanged item", b)
	}
	var same DamageRegion
	ComputeDamage(next, build(Rect{200, 100, 10, 10}), &same)
	if !same.Empty() {
		t.Fatalf("equal lists damage %v", same.Bounds())
	}
}

func TestRequiredMinorGrowsWithEffects(t *testing.T) {
	l := NewDisplayList()
	l.FillRect(MakeItemID(1, 1, 0), Rect{0, 0, 1, 1}, solid(0, 0, 0))
	if l.RequiredMinor() != 0 {
		t.Fatalf("a list of rectangles needs minor %d, want 0", l.RequiredMinor())
	}
	l.PushHost(MakeItemID(2, 1, 0), 7)
	l.PopHost()
	if l.RequiredMinor() != 3 {
		t.Fatalf("a list with a host scope needs minor %d, want 3", l.RequiredMinor())
	}
	l.Clear()
	if l.RequiredMinor() != 0 || l.Len() != 0 {
		t.Fatal("Clear keeps state")
	}
}

// listsEqual compares two lists item by item through their public fields,
// leaving out the storage indexes.
func listsEqual(tb testing.TB, a, b *DisplayList) bool {
	tb.Helper()
	if a.Len() != b.Len() {
		tb.Logf("lengths %d and %d", a.Len(), b.Len())
		return false
	}
	for i := 0; i < a.Len(); i++ {
		x, y := *a.Item(i), *b.Item(i)
		x.aux, y.aux = 0, 0
		if x != y {
			tb.Logf("item %d differs:\n  %+v\n  %+v", i, x, y)
			return false
		}
		if x.Kind == ItemPushTransform3D && !sameMatrix3D(a.Matrix3D(i), b.Matrix3D(i)) {
			tb.Logf("item %d: 3D matrices differ", i)
			return false
		}
	}
	return true
}

// sameMatrix3D compares the matrices the pointers lead to (the pointers
// themselves are always different between two lists).
func sameMatrix3D(a, b *Matrix3D) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestFillRoundedRectBleedChecks(t *testing.T) {
	var l DisplayList
	r := Rect{W: 10, H: 10}
	for _, b := range []float64{-1, math.NaN(), math.Inf(1)} {
		if err := l.FillRoundedRectBleed(1, r, Radii{}, b, solid(1, 0, 0)); err == nil {
			t.Errorf("bleed %v accepted", b)
		}
	}
	if err := l.FillRoundedRectBleed(1, r, Radii{2, 2, 2, 2, 2, 2, 2, 2}, 0.5, solid(1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if it := l.Items()[0]; it.Bleed != 0.5 || it.Rect != r {
		t.Errorf("item %+v", it)
	}
}
