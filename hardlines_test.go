package onerender

import (
	"fmt"
	"hash/fnv"
	"html"
	"math/rand"
	"strings"
	"testing"
)

// dumpLineFragments describes every fragment of the page: kind, box, text and the
// offsets that map it back to the node's data.
func dumpLineFragments(p *Page) string {
	var sb strings.Builder
	var walk func(f *Fragment, depth int)
	walk = func(f *Fragment, depth int) {
		if depth > 200 {
			return
		}
		fmt.Fprintf(&sb, "%d k%d [%.3f %.3f %.3f %.3f]", depth, f.Kind, f.X, f.Y, f.W, f.H)
		if f.Kind == FragText {
			h := fnv.New64a()
			for _, r := range f.Runs {
				fmt.Fprintf(h, "%d %v %v|", len(r.Glyphs), r.Glyphs, r.Clusters)
				for _, a := range r.Advances {
					fmt.Fprintf(h, "%.4f,", a)
				}
			}
			fmt.Fprintf(&sb, " ps%d/%d %q runs%x", f.psOff, f.psFlags, f.Text, h.Sum64())
		}
		fmt.Fprintf(&sb, " base%.3f\n", f.baseline)
		for _, k := range f.Children {
			walk(k, depth+1)
		}
	}
	if r := p.Root(); r != nil {
		walk(r, 0)
	}
	return sb.String()
}

// hardLineText makes preformatted text of random words and line feeds.
func randomPreText(r *rand.Rand, minBytes int, plain bool) string {
	words := []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta", "x", "wide-word-that-is-long", "\u00e9t\u00e9", "AVAV", "...", "1234"}
	var sb strings.Builder
	for sb.Len() < minBytes {
		switch n := r.Intn(14); {
		case n == 0:
			sb.WriteByte('\n')
		case n == 1:
			sb.WriteString("\n\n")
		case n == 2:
			sb.WriteString("   ")
		case n == 3:
			sb.WriteByte('\t')
		case n == 4:
			sb.WriteString(" \n")
		case n == 5:
			sb.WriteString("\n  ")
		case n == 6 && !plain:
			sb.WriteString([]string{"\u05d0\u05d1", "\u4e2d\u6587", "\U0001F600", "\u0627"}[r.Intn(4)])
		default:
			sb.WriteString(words[r.Intn(len(words))])
			sb.WriteByte(' ')
		}
	}
	return sb.String()
}

func editRandomly(r *rand.Rand, s string, plain bool) string {
	if len(s) == 0 {
		return randomPreText(r, 10, plain)
	}
	at := r.Intn(len(s) + 1)
	for at > 0 && at < len(s) && s[at]&0xC0 == 0x80 {
		at--
	}
	switch r.Intn(7) {
	case 0:
		return s[:at] + "\n" + s[at:]
	case 1:
		return s[:at] + "q" + s[at:]
	case 2:
		return s[:at] + " " + s[at:]
	case 3:
		end := min(len(s), at+1+r.Intn(3))
		for end < len(s) && s[end]&0xC0 == 0x80 {
			end++
		}
		return s[:at] + s[end:]
	case 4:
		return s[:at] + randomPreText(r, 20+r.Intn(400), plain) + s[at:]
	case 5:
		end := min(len(s), at+r.Intn(600))
		for end < len(s) && s[end]&0xC0 == 0x80 {
			end++
		}
		return s[:at] + s[end:]
	default:
		return s[:at] + "\n" + s[at:]
	}
}

// TestHardLinesEqualGeneralLayout lays out preformatted text by hard lines
// and edits it again and again, comparing every state with the general
// paragraph layout of the same text.
func TestHardLinesEqualGeneralLayout(t *testing.T) {
	seeds := 16
	if testing.Short() {
		seeds = 6
	}
	spaces := []string{"pre", "pre-wrap", "pre-line", "break-spaces"}
	for s := 0; s < seeds; s++ {
		ws := spaces[s%len(spaces)]
		t.Run(fmt.Sprintf("%s/%d", ws, s), func(t *testing.T) {
			r := rand.New(rand.NewSource(int64(31 + s)))
			plain := s%3 != 2
			text := randomPreText(r, 9000, plain)
			src := func(text string) string {
				return fmt.Sprintf(`<meta charset=utf-8><body style="margin:0;font:16px Liberation Sans"><div id=d style="width:%dpx;white-space:%s;text-align:%s;tab-size:4">%s</div>`, 200+s*37, ws, []string{"left", "center", "right"}[s%3], html.EscapeString(text))
			}
			fonts := loadTestFonts(t)
			doc := parseHTML(t, src(text))
			p := NewPage(Options{Width: 800, Height: 600, Fonts: fonts})
			if err := p.LoadDocument(doc); err != nil {
				t.Fatal(err)
			}
			p.Layout()
			used := 0
			for step := 0; step < 40; step++ {
				if step > 0 {
					text = editRandomly(r, text, plain)
					ed := doc.Edit()
					_ = ed.ReplaceText(nthText(doc, 0), text)
					cs := ed.Commit()
					if _, err := p.Update(cs.New, cs); err != nil {
						t.Fatal(err)
					}
					doc = cs.New
					p.Layout()
				}
				if hardLinesAt(p) {
					used++
				}
				hardLinesDisabled = true
				fresh := newTestPage(t, src(text), 800, 600)
				hardLinesDisabled = false
				if a, b := dumpLineFragments(p), dumpLineFragments(fresh); a != b {
					t.Fatalf("step %d: hard lines differ from the general layout\n%s", step, firstDiff(a, b))
				}
			}
			if plain && used < 30 {
				t.Fatalf("the hard line layout served only %d of 40 states", used)
			}
		})
	}
}

// hardLinesAt reports whether some block of the page holds lines by hard
// lines.
func hardLinesAt(p *Page) bool {
	var walk func(f *Fragment) bool
	walk = func(f *Fragment) bool {
		if f.Box != nil && f.Box.cold != nil && f.Box.cold.hl != nil {
			return true
		}
		for _, k := range f.Children {
			if k.Kind != FragLine && walk(k) {
				return true
			}
		}
		return false
	}
	return walk(p.Root())
}

// TestHardLinesTextareaEqualsFresh types, deletes and pastes in a long
// textarea and compares every state with a fresh page of the same value laid
// out by the general layout.
func TestHardLinesTextareaEqualsFresh(t *testing.T) {
	seeds := 12
	if testing.Short() {
		seeds = 5
	}
	spaces := []string{"pre", "pre-wrap", "pre-line", "break-spaces"}
	for s := 0; s < seeds; s++ {
		ws := spaces[s%len(spaces)]
		t.Run(fmt.Sprintf("%s/%d", ws, s), func(t *testing.T) {
			r := rand.New(rand.NewSource(int64(77 + s)))
			text := randomPreText(r, 5000, true)
			src := func(v string) string {
				return fmt.Sprintf(`<meta charset=utf-8><body style="margin:0;font:16px Liberation Sans"><textarea id=t style="width:260px;height:150px;white-space:%s">%s</textarea>`, ws, "\n"+html.EscapeString(v))
			}
			p := newTestPage(t, src(text), 800, 600)
			ta := byID(t, p, "t")
			p.Focus(ta, FocusOptions{FromKeyboard: true})
			for step := 0; step < 40; step++ {
				n := utf16Len(text)
				at := r.Intn(n + 1)
				p.SetSelectionRange(ta, at, at, false)
				switch r.Intn(6) {
				case 0:
					p.KeyDown(KeyInput{Key: "Enter"})
				case 1:
					p.KeyDown(KeyInput{Key: "Backspace"})
				case 2:
					p.InsertText(randomPreText(r, 30+r.Intn(300), true))
				case 3:
					p.KeyDown(KeyInput{Key: "Delete"})
				default:
					p.InsertText("x")
				}
				p.Layout()
				text = p.control(ta).value
				hardLinesDisabled = true
				fresh := newTestPage(t, src(text), 800, 600)
				hardLinesDisabled = false
				p.ScrollTo(p.Tree().Root(), 0, 0)
				if a, b := dumpLineFragments(p), dumpLineFragments(fresh); a != b {
					t.Fatalf("step %d: incremental textarea differs from a fresh page\n%s", step, firstDiff(a, b))
				}
			}
		})
	}
}
