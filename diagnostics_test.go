package onerender_test

import (
	"errors"
	"testing"

	"recursiveai.org/go/onerender"
)

// A builder's notes live in its page's diagnostics, typed like every other.
func TestBuilderDiagnosticsGoThroughItsPage(t *testing.T) {
	b := onerender.NewBuilder(onerender.Options{Fonts: &onerender.Fonts{}, Limits: onerender.Limits{MaxTreeNodes: 3}})
	root, err := b.AddRoot("html")
	if err != nil {
		t.Fatal(err)
	}
	var last error
	for range 5 {
		_, last = b.AddElement(root, "div")
	}
	if last == nil {
		t.Fatal("no node refused past the limit")
	}
	ds := b.Page().Diagnostics()
	if len(ds) != 1 || ds[0].Kind != onerender.DiagLimitExceeded {
		t.Fatalf("diagnostics %v, want one limit-exceeded", ds)
	}
	if got, want := ds[0].String(), "limit-exceeded: limit reached: tree nodes"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	r := b.Page().DiagnosticReport()
	if r.Count(onerender.DiagLimitExceeded) != 1 || r.Count(onerender.DiagMissingGlyph) != 0 || r.Count(onerender.DiagnosticKind(200)) != 0 {
		t.Errorf("counts: limit %d glyph %d", r.Count(onerender.DiagLimitExceeded), r.Count(onerender.DiagMissingGlyph))
	}
}

func TestDiagnosticKindsAreEnumerable(t *testing.T) {
	n := 0
	for k := onerender.DiagnosticKind(0); k.Valid(); k++ {
		n++
	}
	if n != 5 {
		t.Errorf("%d valid kinds, want 5", n)
	}
}

func TestDefaultLimitsAreFilledAndSteerTheBuilder(t *testing.T) {
	d := onerender.DefaultLimits()
	if d.MaxBoxDepth != 512 || d.MaxTreeNodes != 2_000_000 || d.MaxLayoutWork != 100_000_000 || d.Fonts.MaxInputBytes != 32<<20 || d.Fonts.MaxTables != 256 {
		t.Errorf("DefaultLimits() = %+v", d)
	}
	// A value above a ceiling is lowered to it, and a builder reads the tree
	// limits from Options.Limits.
	b := onerender.NewBuilder(onerender.Options{Limits: onerender.Limits{MaxTreeDepth: 2}})
	root, _ := b.AddRoot("html")
	child, err := b.AddElement(root, "body")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.AddElement(child, "div"); !errors.Is(err, onerender.ErrTreeLimit) || !errors.Is(err, onerender.ErrLimit) {
		t.Errorf("a third level under MaxTreeDepth 2: %v", err)
	}
}
