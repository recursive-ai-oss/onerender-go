package onerender

import (
	"math"
	"strconv"
	"strings"
)

// DocumentTimeline is a timeline whose zero is originTime ms after the zero
// of the page's default timeline (Web Animations 1 section 4.2, a
// DocumentTimeline made with an originTime). Its current time is the page's
// time less the origin, so a timeline with a positive origin is behind the
// default one. Animations made by [Page.Animate] run on the default timeline.
type DocumentTimeline struct {
	p      *Page
	origin float64
}

// NewDocumentTimeline returns a timeline with the given origin in ms; a NaN
// or infinite origin counts as 0.
func (p *Page) NewDocumentTimeline(originTime float64) *DocumentTimeline {
	if math.IsNaN(originTime) || math.IsInf(originTime, 0) {
		originTime = 0
	}
	return &DocumentTimeline{p: p, origin: originTime}
}

// OriginTime is the origin the timeline was made with, in ms.
func (t *DocumentTimeline) OriginTime() float64 { return t.origin }

// CurrentTime is the timeline's current time in ms: the page's time less the
// origin.
func (t *DocumentTimeline) CurrentTime() float64 { return t.p.Time() - t.origin }

// Behind is how far the timeline is behind the page's default timeline in ms:
// the origin, whatever the time.
func (t *DocumentTimeline) Behind() float64 { return t.p.Time() - t.CurrentTime() }

// easingSpec writes an easing function as the Web Animations getters do (CSS
// Easing 1 serialization, observed in browsers): keywords as written, the
// numbers of cubic-bezier() separated by ", ", and steps() without its
// default jump-end position. Text that is not an easing is returned as it is.
func easingSpec(s string) string {
	t := strings.TrimSpace(s)
	lt := asciiLower(t)
	in := func(name string) (string, bool) {
		if strings.HasPrefix(lt, name+"(") && strings.HasSuffix(lt, ")") {
			return t[len(name)+1 : len(t)-1], true
		}
		return "", false
	}
	num := func(v string) (string, bool) {
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return "", false
		}
		return strconv.FormatFloat(f, 'g', -1, 64), true
	}
	if args, ok := in("cubic-bezier"); ok {
		parts := strings.Split(args, ",")
		if len(parts) == 4 {
			out := make([]string, 4)
			for i, p := range parts {
				if out[i], ok = num(p); !ok {
					return s
				}
			}
			return "cubic-bezier(" + strings.Join(out, ", ") + ")"
		}
	}
	if args, ok := in("steps"); ok {
		parts := strings.Split(args, ",")
		if n, ok := num(parts[0]); ok && len(parts) <= 2 {
			if len(parts) == 2 {
				switch pos := asciiLower(strings.TrimSpace(parts[1])); pos {
				case "end", "jump-end":
				default:
					return "steps(" + n + ", " + pos + ")"
				}
			}
			return "steps(" + n + ")"
		}
	}
	return s
}
