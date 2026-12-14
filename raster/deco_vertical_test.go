package raster_test

import (
	"testing"

	"recursiveai.org/go/onerender/render"
)

// greenColumns returns the first and last pixel column holding the green of an
// underline, or -1 for both when there is none.
func greenColumns(t *testing.T, body string) (int, int) {
	t.Helper()
	img, err := render.HTML(`<body style="margin:8px"><div style="font:20px/1 Ahem;color:transparent;text-decoration:green underline;writing-mode:vertical-lr;`+body+`">XXXX</div>`, "", render.Options{Width: 100, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	x0, x1 := -1, -1
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			if c := px(img, x, y); int(c.G) > int(c.R)+40 && int(c.G) > int(c.B)+40 {
				if x0 < 0 {
					x0 = x
				}
				x0, x1 = min(x0, x), max(x1, x)
			}
		}
	}
	return x0, x1
}

// An underline of vertical text lies beside the em box with one pixel between
// them: on the left unless the language puts it on the right.
func TestVerticalUnderlineSitsBesideEmBox(t *testing.T) {
	if a, b := greenColumns(t, "text-decoration-skip-ink:none"); a != 5 || b != 6 {
		t.Errorf("no language: columns %d..%d, want 5..6", a, b)
	}
	img, err := render.HTML(`<body style="margin:8px"><div lang="ja" style="font:20px/1 Ahem;color:transparent;text-decoration:green underline;writing-mode:vertical-lr">XXXX</div>`, "", render.Options{Width: 100, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	if c := px(img, 29, 40); c.G < 100 || c.R > 60 {
		t.Errorf("Japanese underline: pixel at 29 is %v, want green", c)
	}
}

// With skip-ink auto an underline pulled into transparent Ahem text leaves
// nothing, while the automatic offset keeps it outside the glyphs.
func TestVerticalUnderlineSkipInk(t *testing.T) {
	if a, _ := greenColumns(t, "text-decoration-skip-ink:auto;text-underline-offset:-0.2em"); a != -1 {
		t.Errorf("underline inside the ink is visible from column %d", a)
	}
	if a, _ := greenColumns(t, "text-decoration-skip-ink:auto;text-underline-offset:auto"); a < 0 {
		t.Error("underline outside the ink is missing")
	}
}

// Mongolian text takes its vertical underline on the left, like text in a
// language that sets no side; Japanese and Korean take the right.
func TestVerticalUnderlineSideByLanguage(t *testing.T) {
	col := func(lang string) int {
		img, err := render.HTML(`<body lang="`+lang+`" style="margin:8px"><div style="font:20px/1 Ahem;color:transparent;text-decoration:green underline;writing-mode:vertical-lr">XXXX</div>`, "", render.Options{Width: 100, Height: 100})
		if err != nil {
			t.Fatal(err)
		}
		for x := 0; x < 100; x++ {
			if c := px(img, x, 40); int(c.G) > int(c.R)+40 && int(c.G) > int(c.B)+40 {
				return x
			}
		}
		return -1
	}
	if m, e := col("mn"), col("en"); m != e || m < 0 {
		t.Errorf("Mongolian underline at column %d, want %d as for English", m, e)
	}
	if ja, ko := col("ja"), col("ko"); ja != ko || ja < 20 {
		t.Errorf("Japanese at %d and Korean at %d, want both on the right", ja, ko)
	}
}
