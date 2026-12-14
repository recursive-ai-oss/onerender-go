package onerender

import (
	"fmt"
	"math"
	"testing"
)

// FuzzAnimationOps drives one animation with arbitrary timing and a stream
// of operations: nothing panics, the current time never turns into NaN, and
// the same input gives the same outcome.
func FuzzAnimationOps(f *testing.F) {
	f.Add(1000.0, 100.0, 2.5, uint8(2), "ease-in", []byte{0, 1, 2, 3, 4, 5, 6, 7})
	f.Add(0.0, -5.0, math.Inf(1), uint8(9), "steps(3)", []byte{7, 7, 3, 3, 1, 6})
	f.Fuzz(func(t *testing.T, dur, delay, iters float64, dir uint8, easing string, ops []byte) {
		if len(ops) > 256 {
			ops = ops[:256]
		}
		run := func() string {
			p := newTestPage(t, animDoc, 200, 100)
			a, err := p.Animate(byID(t, p, "a"), opacityKF("0", "1"), AnimateOptions{AnimationTiming: AnimationTiming{
				Duration: dur, Delay: delay, Iterations: iters, Direction: PlaybackDirection(dir % 4), Fill: FillBoth, Easing: easing}})
			if err != nil {
				return err.Error()
			}
			for i, o := range ops {
				switch o % 10 {
				case 0:
					a.Play()
				case 1:
					a.Pause()
				case 2:
					a.Finish()
				case 3:
					a.Reverse()
				case 4:
					a.SetCurrentTime(float64(i*37) - 100)
				case 5:
					a.SetPlaybackRate(float64(int(o)%7) - 3)
				case 6:
					a.UpdatePlaybackRate(float64(o%5) / 2)
				case 7:
					a.Cancel()
				case 8:
					p.Advance(float64(o))
				case 9:
					p.Layout()
				}
				if ct, ok := a.CurrentTime(); ok && math.IsNaN(ct) {
					t.Fatalf("current time is NaN after op %d", i)
				}
			}
			c := a.ComputedTiming()
			return fmt.Sprint(a.PlayState(), a.PlaybackRate(), c.EndTime, deref(c.Progress), deref(c.CurrentIteration), len(p.Animations(NoNode, false)))
		}
		if a, b := run(), run(); a != b {
			t.Fatalf("not deterministic: %q vs %q", a, b)
		}
	})
}
