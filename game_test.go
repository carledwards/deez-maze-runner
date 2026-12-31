package main

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func TestSegmentMapsAreWellFormed(t *testing.T) {
	for _, s := range segments {
		for i, l := range s.Map {
			if len(l) != Lanes {
				t.Errorf("%s line %d: width %d, want %d", s.Name, i, len(l), Lanes)
			}
		}
	}
}

// Every segment must be beatable from every lane, at every speed, mirrored or
// not, by a player who presses at most one key every 8 ticks (7.5 per second).
func TestEverySegmentIsBeatable(t *testing.T) {
	for _, seg := range segments {
		for _, speed := range []float64{minSpeed, easySpeed, startSpeed, 10, maxSpeed} {
			t.Run(fmt.Sprintf("%s/%v", seg.Name, speed), func(t *testing.T) {
				t.Parallel()
				for _, mirror := range []bool{false, true} {
					for lane := 0; lane < Lanes; lane++ {
						for _, now := range []float64{0, 0.9, 1.7, 2.6} {
							c := &Course{}
							c.addPad(padFor(speed))
							c.addSegment(seg, mirror)
							end := float64(len(c.Rows)) + 1
							c.addPad(6)
							if !beatable(c, NewRunner(lane, 0), end, speed, now) {
								t.Errorf("%q impossible: speed %v, mirror %v, lane %d, time %v", seg.Name, speed, mirror, lane, now)
							}
							if !slices.ContainsFunc(c.Rows, func(r Row) bool { return r.Roller }) {
								break // nothing moves, so other start times are the same search
							}
						}
					}
				}
			})
		}
	}
}

// stateKey identifies runner states that are close enough to be the same.
type stateKey struct {
	lane, side, sideLeft, x, y, vy, buffer, off int
	slipped                                     bool
}

func keyOf(r Runner) stateKey {
	q := func(v, scale float64) int { return int(math.Round(v * scale)) }
	return stateKey{r.Lane, int(r.Side), q(r.SideLeft, 10), q(r.X, 100), q(r.Y, 100), q(r.VY, 100),
		q(max(r.Buffer, 0), 100), q(r.Off, 10), r.Slipped}
}

// beatable searches depth first: one way through is all it needs, so it only
// backs up when a route fails.
func beatable(c *Course, start Runner, end, speed, now float64) bool {
	const dt, every = 1.0 / tickRate, 8 // one key press per this many ticks
	type node struct {
		r    Runner
		tick int
	}
	type visit struct {
		stateKey
		tick int
	}
	start.Pace = speed / startSpeed // below 1 in the warm-up or when slowing down
	seen := map[visit]bool{}
	for stack := []node{{start, 0}}; len(stack) > 0; {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, a := range []Action{ActLeft, ActRight, ActJump, ActNone} { // last is tried first
			r, tick := n.r, n.tick
			r.Act(c, a)
			for i := 0; i < every && r.Fate == Alive; i++ {
				r.Step(c, dt, speed, now+float64(tick)*dt)
				tick++
				if r.Fate == Alive && r.Z >= end && r.Grounded {
					return true
				}
			}
			if k := (visit{keyOf(r), tick}); r.Fate == Alive && !seen[k] {
				seen[k] = true
				stack = append(stack, node{r, tick})
			}
		}
	}
	return false
}

// A two-row gap, a short island, another two-row gap, then solid ground.
func islandHop(t *testing.T, speed float64, island int, presses ...float64) Fate {
	t.Helper()
	c := &Course{}
	c.addPad(10)
	for _, n := range []int{island, 12} {
		c.addSegment(Segment{Map: []string{".......", "......."}}, false)
		c.addPad(n)
	}
	r := NewRunner(3, 5)
	for now := 0.0; r.Z < 10+2+float64(island)+2+3 && r.Fate == Alive; now += 1.0 / tickRate {
		if len(presses) > 0 && r.Z >= presses[0] {
			r.Act(c, ActJump)
			presses = presses[1:]
		}
		r.Step(c, 1.0/tickRate, speed, now)
	}
	return r.Fate
}

func TestShortIslandsAreLenient(t *testing.T) {
	for _, speed := range []float64{minSpeed, easySpeed, startSpeed, 10, maxSpeed} {
		for _, island := range []int{3, 4} {
			end := 12 + float64(island)
			for name, presses := range map[string][]float64{
				"on time":              {9.5, end - 0.5},
				"second jump late":     {9.5, end + 0.5},
				"both jumps late":      {10.5, end + 0.5},
				"second press mid-air": {8.5, 8.5 + jumpLength - 0.1*speed},
			} {
				if f := islandHop(t, speed, island, presses...); f != Alive {
					t.Errorf("%s: died at speed %v on a %d-row island", name, speed, island)
				}
			}
			if islandHop(t, speed, island) == Alive {
				t.Errorf("crossed a gap without jumping at speed %v", speed)
			}
		}
	}
}

func BenchmarkFrame(b *testing.B) {
	g, cv := NewGame(1), &Canvas{}
	cv.Resize(maxCols, maxLines*2)
	for i := 0; i < b.N; i++ {
		cv.Draw(g)
	}
}

func TestBoostFollowsTurbo(t *testing.T) {
	g := NewGame(1)
	g.Reset(1)
	ticks(g, 30)
	if g.Boost() != 0 {
		t.Fatalf("boost %.2f without turbo", g.Boost())
	}
	g.turboDown = true
	ticks(g, 2)
	if b := g.Boost(); b <= 0 || b >= 1 {
		t.Fatalf("boost %.2f just after starting, want it part way", b)
	}
	ticks(g, 20)
	if b := g.Boost(); b < 0.95 {
		t.Fatalf("boost %.2f, want full", b)
	}
	g.turboDown = false
	ticks(g, 20)
	if g.Boost() != 0 {
		t.Fatalf("boost %.2f after letting go", g.Boost())
	}
}

// flat is a course of nothing but grass, for testing steering alone.
func flat(g *Game) {
	g.Course.Extend(300)
	for i := range g.Course.Rows {
		for lane := range g.Course.Rows[i].Tile {
			g.Course.Rows[i].Tile[lane] = g.Course.Rows[0].Tile[Lanes/2]
		}
		g.Course.Rows[i].Roller = false
		g.Course.Rows[i].Crab = 0
	}
}

func TestSteeringIsSmooth(t *testing.T) {
	for _, a := range []Action{ActLeft, ActRight} {
		// Slow taps still move exactly one lane, and settle on it.
		for held := 1; held <= 11; held++ { // up to 0.18 seconds
			g := NewGame(1)
			g.Reset(1)
			flat(g)
			g.Steer(a, true)
			ticks(g, held)
			g.Steer(a, false)
			ticks(g, 20)
			if d := math.Abs(g.R.X - Lanes/2); d != 1 {
				t.Errorf("a tap of %d ticks moved %.2f lanes", held, d)
			}
		}
		// A hold never stops on the way to the edge.
		g := NewGame(1)
		g.Reset(1)
		flat(g)
		g.Steer(a, true)
		for i := 0; g.R.X > 0.05 && g.R.X < Lanes-1.05; i++ {
			before := g.R.X
			g.Tick(1.0 / tickRate)
			if step := math.Abs(g.R.X - before); step < 0.03 { // the gentlest drift, during the warm-up, is 0.035
				t.Fatalf("stopped after %d ticks at %.2f", i, g.R.X)
			}
			if i > 40 {
				t.Fatal("never reached the edge")
			}
		}
	}
}

func TestSideStepsSlowWithTheRunner(t *testing.T) {
	cross := func(setup func(*Game)) (seconds, rows float64) {
		g := NewGame(1)
		g.Reset(1)
		flat(g)
		g.R.Z = easyUntil // where the runner is at full speed
		setup(g)
		ticks(g, 30) // settle at the new speed
		z := g.R.Z
		g.Act(ActLeft)
		g.Act(ActLeft)
		n := 0
		for ; g.R.X != float64(g.R.Lane); n++ {
			ticks(g, 1)
		}
		return float64(n) / tickRate, g.R.Z - z
	}
	normal, rows := cross(func(*Game) {})
	slow, slowRows := cross(func(g *Game) { g.brakeDown = true })
	turbo, _ := cross(func(g *Game) { g.turboDown = true })
	t.Logf("two lanes: normal %.2fs over %.1f rows, slow %.2fs over %.1f rows, turbo %.2fs", normal, rows, slow, slowRows, turbo)
	if r := normal / slow; math.Abs(r-brakeTo) > 0.06 {
		t.Errorf("side-steps ran at %.2f of normal while slowed, want %.2f", r, brakeTo)
	}
	if math.Abs(slowRows-rows) > 0.15 {
		t.Errorf("side-steps covered %.2f rows while slowed, %.2f normally", slowRows, rows)
	}
	if turbo != normal {
		t.Errorf("turbo changed side-steps: %.2fs, normally %.2fs", turbo, normal)
	}
}

// The search itself must be able to say no.
func TestImpossibleCourseIsNotBeatable(t *testing.T) {
	for name, line := range map[string]string{"wall": "WWWWWWW", "wide gap": "......."} {
		c := &Course{}
		c.addPad(6)
		for i := 0; i < 8; i++ {
			c.Rows = append(c.Rows, parseRow(line, false))
		}
		c.addPad(8)
		for _, speed := range []float64{easySpeed, maxSpeed} {
			if beatable(c, NewRunner(3, 0), float64(len(c.Rows)-6), speed, 0) {
				t.Errorf("%s: found a way through at speed %v", name, speed)
			}
		}
	}
}

func TestWarmUp(t *testing.T) {
	for z := 0.0; z <= easyFor; z++ {
		if speedAt(z) != easySpeed {
			t.Fatalf("speed %.2f at row %v, want a gentle %.1f", speedAt(z), z, easySpeed)
		}
	}
	for z := easyFor; z < 1000; z++ {
		if d := speedAt(z+1) - speedAt(z); d < 0 || d > 0.08 {
			t.Fatalf("speed jumps by %.2f at row %v", d, z)
		}
	}
	for z := easyUntil; z < 1000; z += 50 {
		if speedAt(z) != fullSpeed(z) {
			t.Errorf("still warming up at row %v", z)
		}
	}
}

func stickGame(z float64) *Game {
	g := NewGame(1)
	g.Reset(1)
	flat(g)
	g.R.Z, g.Speed = z, speedAt(z)
	g.R.X, g.R.Lane = 0, 0
	return g
}

func TestStickRollsLikeABall(t *testing.T) {
	for _, z := range []float64{0, easyUntil + 10} {
		last := 0.0
		for _, push := range []float64{0.25, 0.5, 0.75, 1} {
			g := stickGame(z)
			g.Stick(push, 0)
			ticks(g, tickRate/2)
			at := g.R.X
			if at <= last {
				t.Errorf("a push of %.2f rolled %.2f lanes, no more than a smaller one", push, at)
			}
			last = at
			g.Stick(0, 0)
			ticks(g, 20)
			if g.R.X != math.Round(g.R.X) || math.Abs(g.R.X-at) > 0.9 {
				t.Errorf("let go at %.2f, came to rest at %.2f", at, g.R.X)
			}
			t.Logf("at %3.0f m, push %3.0f%% for half a second: %.1f lanes", z, push*100, at)
		}
		for held := 1; held <= 10; held++ {
			g := stickGame(z)
			g.Stick(0.8, 0)
			ticks(g, held)
			g.Stick(0, 0)
			ticks(g, 20)
			if g.R.X != 1 {
				t.Errorf("at %.0f m: a flick of %d ticks moved %.2f lanes", z, held, g.R.X)
			}
		}
	}
}

func TestStickRestsAgainstWalls(t *testing.T) {
	g := stickGame(0)
	for i := range g.Course.Rows {
		g.Course.Rows[i].Tile[2] = tileWall
	}
	g.Stick(1, 0)
	ticks(g, tickRate*2)
	if g.R.Fate != Alive || g.R.Lane != 1 {
		t.Fatalf("fate %v in lane %d", g.R.Fate, g.R.Lane)
	}
}

func TestStickSetsSpeed(t *testing.T) {
	speed := func(y float64) float64 {
		g := stickGame(easyUntil + 10)
		g.Stick(0, y)
		ticks(g, tickRate/2)
		full := g.Speed / speedAt(g.R.Z)
		g.Stick(0, 0)
		ticks(g, tickRate/2)
		if back := g.Speed / speedAt(g.R.Z); math.Abs(back-1) > 0.02 {
			t.Errorf("after a push of %.1f speed stayed at %.2f", y, back)
		}
		return full
	}
	for _, c := range [][2]float64{{1, turboTo}, {0.5, 1.2}, {-0.5, 0.8}, {-1, brakeTo}} {
		if got := speed(c[0]); math.Abs(got-c[1]) > 0.02 {
			t.Errorf("a push of %.1f gave %.2f times the speed, want %.2f", c[0], got, c[1])
		}
	}
}
