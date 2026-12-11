package render_test

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/render"
)

const envBody = `<body style="margin:0;padding-top:env(safe-area-inset-top,0px)"><div style="height:150px;background:#000"></div>`

// The one-call renderers take the host's env() values: the black block is
// pushed down by the safe-area inset, and a paginated document grows by it.
func TestEnvironmentReachesTheOneCallRenderers(t *testing.T) {
	env := map[string]string{"safe-area-inset-top": "60px"}
	at := func(o render.Options) color.NRGBA {
		o.Width, o.Height = 100, 100
		img, err := render.HTML(envBody, "", o)
		if err != nil {
			t.Fatal(err)
		}
		return img.NRGBAAt(5, 10)
	}
	if got := at(render.Options{}); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("without values the block starts at the top: %v", got)
	}
	if got := at(render.Options{Environment: env}); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("with a 60px inset the top is empty: %v", got)
	}
	po := onerender.PagedOptions{Width: 100, Height: 100}
	pages := func(o render.Options) int {
		ps, err := render.Pages(envBody, "", o, po)
		if err != nil {
			t.Fatal(err)
		}
		return len(ps)
	}
	if a, b := pages(render.Options{}), pages(render.Options{Environment: env}); a != 2 || b != 3 {
		t.Errorf("pages without and with the inset: %d, %d; want 2, 3", a, b)
	}
}
