package onerender

import (
	"fmt"
	"math"
	"testing"
)

// text-decoration-skip-spaces leaves the spaces at the ends of a line bare by
// default, all of them with all, and none with none (CSS Text Decoration 4
// section 3.5).
func TestDecorationSkipSpaces(t *testing.T) {
	const sty = `<style>body{margin:0;font:20px/1 "Liberation Serif"}div{white-space:pre;text-decoration:underline;text-decoration-skip-ink:none;%s}</style><div>%s</div>`
	spans := func(skip, text string) [][2]float64 {
		return underlineSpans(t, fmt.Sprintf(sty, skip, text))
	}
	bare := spans("", "AB CD")
	if len(bare) != 1 {
		t.Fatalf("plain text: %v, want one underline", bare)
	}
	// The width of one preserved space, from the line that underlines them all.
	none := spans("text-decoration-skip-spaces:none", "    AB CD    ")
	if len(none) != 1 {
		t.Fatalf("none: %v, want one underline", none)
	}
	sp := (none[0][1] - none[0][0] - (bare[0][1] - bare[0][0])) / 8
	if sp < 3 {
		t.Fatalf("none: %v, want the spaces underlined too", none)
	}
	pad := spans("", "    AB CD    ")
	if len(pad) != 1 || math.Abs(pad[0][0]-4*sp) > 1.5 || math.Abs(pad[0][1]-pad[0][0]-(bare[0][1]-bare[0][0])) > 1.5 {
		t.Errorf("start end: %v, want the width of AB CD only, starting after the spaces (bare %v)", pad, bare)
	}
	start := spans("text-decoration-skip-spaces:start", "    AB CD    ")
	if len(start) != 1 || math.Abs(start[0][0]-pad[0][0]) > 1.5 || start[0][1] < pad[0][1]+4*sp-1.5 {
		t.Errorf("start: %v, want the underline from AB, through the trailing spaces", start)
	}
	all := spans("text-decoration-skip-spaces:all", "AB CD")
	if len(all) != 2 {
		t.Errorf("all: %v, want the underline cut at the space", all)
	}
	ls := spans("text-decoration-skip-spaces:all;letter-spacing:10px", "AB")
	noLs := spans("letter-spacing:10px", "AB")
	if len(ls) != 1 || len(noLs) != 1 || math.Abs((noLs[0][1]-ls[0][1])-10) > 0.6 {
		t.Errorf("all with letter-spacing: %v against %v, want the last letter's spacing dropped", ls, noLs)
	}
}

func FuzzParseSkipSpaces(f *testing.F) {
	for _, s := range []string{"", "start end", "end start", "all", "none", "start none", "start start", "all end", "\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got := parseSkipSpaces(s); got != parseSkipSpaces(s) || got > SkipSpacesAll {
			t.Fatalf("%q: %v", s, got)
		}
	})
}
