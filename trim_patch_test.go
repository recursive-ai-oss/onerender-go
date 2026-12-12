package onerender

import (
	"math/rand"
	"testing"
)

const trimPatchPage = `<style>
body{margin:0}
@keyframes slide{from{transform:translateX(0)}to{transform:translateX(200px)}}
@keyframes fade{from{opacity:1}to{opacity:.2}}
#box{position:absolute;left:10px;top:10px;width:200px;height:150px;overflow:auto}
#box div{height:40px}
#st{position:sticky;top:0;background:#cde}
.a{animation:slide 1s linear infinite alternate}
.f{animation:fade 700ms linear infinite alternate}
.w{width:60px;height:30px;background:red;position:absolute;left:250px;top:20px}
.w.f2{top:80px}
#t{position:absolute;left:250px;top:200px}
</style><body><div id=box><div id=st>sticky</div><div>1</div><div>2</div><div>3</div><div>4</div><div>5</div><div>6</div><div>7</div><div>8</div></div>
<div class="w a" id=w1></div><div class="w f2" id=w2></div><input id=t value=abc><div style="height:1500px"></div>`

// Patching a list after scrolls, carets, animation frames, edits and memory
// trims gives what painting it afresh gives: a trim only costs time.
func TestPatchingAfterTrimsEqualsFreshPaint(t *testing.T) {
	seeds := 40
	if testing.Short() {
		seeds = 12
	}
	opts := PaintOptions{ScrollPatch: true}
	for seed := 0; seed < seeds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		p := newTestPage(t, trimPatchPage, 500, 400)
		box, in, w2 := byID(t, p, "box"), byID(t, p, "t"), byID(t, p, "w2")
		l := NewDisplayList()
		if err := p.Paint(l, opts); err != nil {
			t.Fatal(err)
		}
		var log []string
		for step := 0; step < 40; step++ {
			switch op := r.Intn(8); op {
			case 0:
				log = append(log, "trim")
				p.TrimMemory()
			case 1:
				ms := float64(1 + r.Intn(400))
				log = append(log, "advance")
				p.Advance(ms)
			case 2:
				log = append(log, "scrollbox")
				p.ScrollTo(box, 0, float64(r.Intn(260)))
			case 3:
				log = append(log, "scrollpage")
				p.SetScroll(0, float64(r.Intn(300)))
			case 4:
				log = append(log, "type")
				p.Focus(in, FocusOptions{})
				p.InsertText(string(rune('a' + r.Intn(26))))
			case 5:
				log = append(log, "caret")
				p.Focus(in, FocusOptions{})
				p.KeyDown(KeyInput{Key: "ArrowLeft"})
				p.Advance(500)
			case 6:
				log = append(log, "class")
				doc := p.doc
				ed := doc.Edit()
				cls := []string{"w", "w f", "w a", "w f2 f"}[r.Intn(4)]
				_ = ed.SetAttribute(doc.ElementByID("w2"), "class", cls)
				cs := ed.Commit()
				if _, err := p.Update(cs.New, cs); err != nil {
					t.Fatal(err)
				}
				box, in, w2 = byID(t, p, "box"), byID(t, p, "t"), byID(t, p, "w2")
			default:
				log = append(log, "blur")
				p.Blur()
			}
			_ = w2
			if p.PatchAnimations(l, nil) {
				if err := p.Paint(l, opts); err != nil {
					t.Fatal(err)
				}
			}
			fresh := NewDisplayList()
			if err := p.Paint(fresh, opts); err != nil {
				t.Fatal(err)
			}
			if !listsClose(t, l, fresh) {
				t.Fatalf("seed %d step %d (%v): the patched list differs from a fresh paint", seed, step, log)
			}
		}
	}
}
