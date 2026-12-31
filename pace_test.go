package main

import (
	"testing"
	"time"
)

// Safari's clock ticks in whole milliseconds. After a hiccup of any length, the
// game must settle back into one even step per frame, at the right speed.
func TestPacing(t *testing.T) {
	const step = time.Second / tickRate
	for _, hz := range []float64{60, 59.94, 120, 30} {
		for hiccup := time.Duration(0); hiccup < 2*step; hiccup += time.Millisecond {
			start := time.Unix(0, 0)
			p, total, uneven := pacer{last: start}, 0, 0
			want := int(max(1, 60/hz+0.01)) // most steps a frame should ever need
			const frames = 3000
			for i := 1; i <= frames; i++ {
				at := time.Duration(float64(i) / hz * float64(time.Second))
				if i > 100 {
					at += hiccup
				}
				n := p.steps(start.Add(at.Truncate(time.Millisecond)), step)
				total += n
				if i > 101 && (n > want || hz <= 60 && n < want) {
					uneven++
				}
			}
			if secs := frames / hz; float64(total) < (secs-0.1)*tickRate || float64(total) > (secs+0.1)*tickRate {
				t.Errorf("%v Hz, hiccup %v: %d steps in %.1fs", hz, hiccup, total, secs)
			}
			if uneven > frames/200 {
				t.Errorf("%v Hz, hiccup %v: %d uneven frames", hz, hiccup, uneven)
			}
		}
	}
}

func TestRestingScreensRarelyRedraw(t *testing.T) {
	g, show, now := NewGame(1), redraw{}, time.Unix(0, 0)
	count := func(seconds int) (n int) {
		for i := 0; i < seconds*tickRate; i++ {
			now = now.Add(time.Second / tickRate)
			g.Tick(1.0 / tickRate)
			if show.due(g, now) {
				n++
			}
		}
		return n
	}
	lively := func(name string) {
		t.Helper()
		if n := count(10); n < 105 || n > 115 {
			t.Errorf("%s drew %d times in 10s, want one per light step", name, n)
		}
		if show.asleep(g, now) {
			t.Errorf("%s fell asleep too soon", name)
		}
		count(6)
		if n := count(10); n != 0 || !show.asleep(g, now) {
			t.Errorf("%s drew %d times after being left alone, want sleep", name, n)
		}
	}
	show.touch(now)
	lively("title screen")
	show.touch(now)
	if show.asleep(g, now) {
		t.Error("still asleep after a press")
	}
	lively("title screen, woken")

	g.Reset(1)
	if n := count(1); n != tickRate {
		t.Errorf("drew %d frames in a second of play, want %d", n, tickRate)
	}
	g.Paused = true
	show.touch(now)
	if show.asleep(g, now) {
		t.Error("slept before drawing the pause panel")
	}
	if n := count(5); n != 1 || !show.asleep(g, now) {
		t.Errorf("drew %d times while paused, want 1, then sleep", n)
	}
	g.Paused = false
	show.touch(now)
	count(1)
	g.Mode = Over // the 15 seconds start when the run ends, not at the last press
	lively("game over screen")
}
