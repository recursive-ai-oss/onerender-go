package onerender

import "testing"

func TestMulticolTableHugeVerticalAlignLaysOut(t *testing.T) {
	for _, extra := range []string{"", "border-collapse:collapse;border:1px solid black;"} {
		newTestPage(t, `<style>html,body,span{column-count:2}span{display:table;`+extra+`}a{vertical-align:10000000000000000em}</style><span><a>foo</a></span>`, 800, 600)
	}
}
