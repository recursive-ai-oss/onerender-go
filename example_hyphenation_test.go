package onerender_test

import (
	"fmt"

	"recursiveai.org/go/onerender"
)

func ExampleHyphenationPoints() {
	fmt.Println(onerender.HyphenationPoints("hyphenation", "en-US"))
	fmt.Println(onerender.HyphenationPoints("hyphenation", "xx"))
	// Output:
	// [2 6]
	// []
}
