package raster_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
)

// longTableDocs are long tables a paint may leave rows out of: separate and
// collapsed borders, row and cell backgrounds, a row span reaching down, a
// sticky header cell, a cell shadow and a table in a scroller.
func longTableDocs() map[string]string {
	rows := func(n int, fn func(i int) string) string {
		var sb strings.Builder
		for i := range n {
			sb.WriteString(fn(i))
		}
		return sb.String()
	}
	plain := func(i int) string {
		return fmt.Sprintf(`<tr><td>%d<td>item number %d<td style="text-align:right">%d.50</tr>`, i, i, i%13)
	}
	return map[string]string{
		"separate": `<body style="margin:0"><style>td{padding:2px 6px;border:1px solid #888}tr:nth-child(odd){background:#eef}</style><table style="border-spacing:2px"><tbody>` +
			rows(1500, plain) + `</tbody></table>`,
		"collapsed": `<body style="margin:0"><style>td{padding:2px 6px;border:1px solid #888}tr:nth-child(even) td{background:#fee}</style><table style="border-collapse:collapse"><thead><tr><th>a<th>b<th>c</tr></thead><tbody>` +
			rows(1500, plain) + `</tbody></table>`,
		"rowspan": `<body style="margin:0"><style>td{padding:2px 6px}</style><table><tbody>` +
			rows(1200, func(i int) string {
				if i%50 == 0 {
					return fmt.Sprintf(`<tr><td rowspan=7 style="background:#cfc">span %d<td>x</tr>`, i)
				}
				return fmt.Sprintf(`<tr><td>row %d</tr>`, i)
			}) + `</tbody></table>`,
		"sticky": `<body style="margin:0"><style>td,th{padding:2px 6px}th{position:sticky;top:0;background:#ddd}</style><table><thead><tr><th>id<th>name<th>qty</tr></thead><tbody>` +
			rows(1500, plain) + `</tbody></table>`,
		"shadow": `<body style="margin:0"><style>td{padding:2px 6px;box-shadow:0 0 6px #444}</style><table style="border-spacing:4px"><tbody>` +
			rows(1500, plain) + `</tbody></table>`,
		"groups": `<body style="margin:0"><style>td{padding:2px 6px}tbody:nth-of-type(odd){background:#efe}</style><table>` +
			rows(30, func(i int) string {
				return `<tbody>` + rows(50, plain) + `</tbody>`
			}) + `</table>`,
		"scroller": `<body style="margin:0"><div id=box style="height:200px;width:300px;overflow:auto"><table style="width:100%"><tbody>` +
			rows(1500, plain) + `</tbody></table></div>`,
	}
}

// A paint that leaves out the rows of a long table far outside the band the
// clip shows draws the pixels of one that leaves nothing out, at every scroll
// position, and holds fewer items.
func TestCulledTablePaintEqualsFullPaint(t *testing.T) {
	const w, h = 400, 300
	for name, src := range longTableDocs() {
		t.Run(name, func(t *testing.T) {
			p := cullPage(t, src, w, h)
			root := p.Root().Node
			var box onerender.NodeID
			if name == "scroller" {
				box = nodeByID(t, p, "box")
			}
			rng := rand.New(rand.NewSource(11))
			lc, lf := onerender.NewDisplayList(), onerender.NewDisplayList()
			minRatio := 1.0
			for i := range 25 {
				if box != 0 && rng.Intn(2) == 0 {
					p.ScrollTo(box, 0, float64(rng.Intn(30000)))
				} else {
					p.ScrollTo(root, 0, float64(rng.Intn(30000)))
				}
				a := rasterOf(t, p, lc, onerender.PaintOptions{}, w, h)
				b := rasterOf(t, p, lf, onerender.PaintOptions{Tags: true}, w, h)
				if !bytes.Equal(a, b) {
					t.Fatalf("step %d: culled paint differs from the full paint", i)
				}
				if r := float64(lc.Len()) / float64(lf.Len()); r < minRatio {
					minRatio = r
				}
			}
			t.Logf("culled list held %.1f%% of the items at best", minRatio*100)
			switch name {
			case "sticky", "shadow":
				return // rows that cannot be left out keep the paint whole
			}
			if minRatio > 0.3 {
				t.Fatalf("the culled list held %.0f%% of the items of the full one at best", minRatio*100)
			}
		})
	}
}
