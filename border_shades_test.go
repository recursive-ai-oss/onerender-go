package onerender

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func hex8(c Color) string {
	b := func(v float32) int { return int(v*255 + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", b(c.R), b(c.G), b(c.B))
}

// The pairs are the shades a browser paints for outset and inset borders of
// each colour, read from its screenshot of the borders.
// within reports whether two #rrggbb colours differ by at most d per channel.
func within(a, b string, d int) bool {
	for i := 1; i < 7; i += 2 {
		x, _ := strconv.ParseInt(a[i:i+2], 16, 32)
		y, _ := strconv.ParseInt(b[i:i+2], 16, 32)
		if diff := int(x - y); diff > d || diff < -d {
			return false
		}
	}
	return true
}

func TestBorderShadesMatchBrowserShades(t *testing.T) {
	for _, tc := range []struct{ c, light, dark string }{
		{"#000000", "#a8a8a8", "#545454"},
		{"#ffffff", "#ffffff", "#ababab"},
		{"#ff0000", "#ff0000", "#ab0000"},
		{"#00ff00", "#00ff00", "#00ab00"},
		{"#0000ff", "#0000ff", "#0000ab"},
		{"#808080", "#d4d4d4", "#2c2c2c"},
		{"#336699", "#4f9eee", "#172e45"},
		{"#ffcc00", "#ffcc00", "#ab8900"},
		{"#202020", "#c8c8c8", "#747474"},
		{"#e0e0e0", "#ffffff", "#8c8c8c"},
		{"#aabbcc", "#d5eaff", "#646e78"},
		{"#123456", "#2367aa", "#000101"},
		{"#300000", "#d80000", "#840000"},
		{"#102030", "#4890d8", "#2c5884"},
		{"#080018", "#4000c0", "#24006c"},
		{"#2a2a00", "#7e7e00", "#000000"},
		{"#242424", "#787878", "#000000"},
		{"#500000", "#a40000", "#000000"},
		{"#000080", "#0000d4", "#00002c"},
		{"#202000", "#c8c800", "#747400"},
	} {
		c, ok := cssColor(tc.c, Color{A: 1})
		if !ok {
			t.Fatal(tc.c)
		}
		l, d := BorderShades(c)
		if !within(hex8(l), tc.light, 1) || !within(hex8(d), tc.dark, 1) {
			t.Errorf("BorderShades(%s) = %s, %s; want %s, %s", tc.c, hex8(l), hex8(d), tc.light, tc.dark)
		}
	}
	c := Color{R: 0.2, G: 0.4, B: 0.6, A: 0.5}
	if l, d := BorderShades(c); l.A != 0.5 || d.A != 0.5 {
		t.Errorf("alpha not kept: %v %v", l.A, d.A)
	}
}

func ExampleBorderShades() {
	l, d := BorderShades(Color{R: 0.2, G: 0.4, B: 0.6, A: 1})
	fmt.Println(hex8(l), hex8(d))
	// Output: #4f9eee #172e45
}

// Every one of 1,040 colours gets the very shades a browser paints, level for
// level (testdata/border_shades.csv).
func TestBorderShadesEqualBrowserShadesExactly(t *testing.T) {
	f, err := os.Open("testdata/border_shades.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil || len(rows) != 1040 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	bad := 0
	for _, r := range rows {
		c, ok := cssColor("#"+r[0], Color{A: 1})
		if !ok {
			t.Fatal(r[0])
		}
		l, d := BorderShades(c)
		if hex8(l) != "#"+r[1] || hex8(d) != "#"+r[2] {
			if bad++; bad <= 10 {
				t.Errorf("BorderShades(#%s) = %s, %s; browser: #%s, #%s", r[0], hex8(l), hex8(d), r[1], r[2])
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d colours differ", bad, len(rows))
	}
}
