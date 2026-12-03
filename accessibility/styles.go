package accessibility

// standardStyles is the list of computed properties the usual accessibility
// capture asks the browser for, in the order the capture names them.
var standardStyles = []string{
	"display", "visibility", "content", "content-visibility", "opacity", "position", "top", "right", "bottom", "left", "z-index",
	"float", "clear", "overflow", "overflow-x", "overflow-y", "clip", "clip-path", "pointer-events", "transform", "filter",
	"mix-blend-mode", "isolation", "contain", "width", "height", "min-width", "min-height", "max-width", "max-height",
	"margin-top", "margin-right", "margin-bottom", "margin-left", "padding-top", "padding-right", "padding-bottom", "padding-left",
	"color", "background-color", "background-image", "background-position", "background-size", "background-repeat",
	"background-clip", "background-attachment", "-webkit-text-fill-color", "-webkit-text-stroke-color", "-webkit-text-stroke-width",
	"text-shadow", "box-shadow", "border-top-color", "border-top-style", "border-top-width", "border-right-color",
	"border-right-style", "border-right-width", "border-bottom-color", "border-bottom-style", "border-bottom-width",
	"border-left-color", "border-left-style", "border-left-width", "outline-color", "outline-style", "outline-width",
	"outline-offset", "font-family", "font-size", "font-style", "font-weight", "font-variant", "line-height", "letter-spacing",
	"word-spacing", "text-align", "text-indent", "text-transform", "text-decoration-line", "text-decoration-color",
	"text-decoration-style", "text-overflow", "white-space", "word-break", "overflow-wrap", "vertical-align", "direction",
	"unicode-bidi", "writing-mode", "cursor", "user-select", "appearance", "forced-color-adjust", "color-scheme",
	"list-style-type", "table-layout",
}

// StandardStyles returns the 96 computed properties that the usual
// accessibility capture of a browser records, in a fresh slice the caller may
// change. Pass it as [Options].Styles to get the same values a captured page
// would carry.
func StandardStyles() []string {
	return append([]string(nil), standardStyles...)
}
