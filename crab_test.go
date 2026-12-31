package main

import (
	"fmt"
	"testing"
)

func crabAhead(side int8) *Game {
	g := playOn("#######", "#######", "#######", "#######", "#######", "#######")
	g.Course.Rows[14].Crab = side
	return g
}

func TestCrabChasesSideways(t *testing.T) {
	for _, side := range []int8{-1, 1} {
		g := crabAhead(side)
		for g.Lives == startLives && g.R.Z < 30 {
			ticks(g, 1)
			for _, c := range g.Crabs {
				if c.Row != 14 {
					t.Fatalf("crab moved to row %d", c.Row)
				}
			}
		}
		if !g.Snipped {
			t.Errorf("side %d: standing still in lane, crab missed", side)
		}
	}
}

func TestCrabCanBeJumpedShieldedOrBlasted(t *testing.T) {
	for name, act := range map[string]func(*Game){
		"jump":    func(g *Game) { g.Act(ActJump) },
		"shield":  func(g *Game) { g.Shield = true },
		"grenade": func(g *Game) { g.Grenades = 1; g.Throw() },
	} {
		g := crabAhead(1)
		for g.R.Z < 12.4 {
			ticks(g, 1)
		}
		act(g)
		for g.Lives == startLives && g.R.Z < 16 {
			ticks(g, 1)
		}
		if name == "shield" && g.Shield {
			t.Error("shield: the crab never touched the runner")
		}
		if name == "grenade" && len(g.Crabs) != 0 {
			t.Error("grenade: the crab survived")
		}
		if g.Lives != startLives {
			t.Errorf("%s: crab still won", name)
		}
	}
}

// There must be room to get past a crab before and after every segment. The
// crab is replaced by a barrier across all lanes, which is harder than any crab.
func TestCrabsLeaveRoom(t *testing.T) {
	for _, seg := range segments {
		for _, speed := range []float64{minSpeed, easySpeed, startSpeed, 10, maxSpeed} {
			t.Run(fmt.Sprintf("%s/%v", seg.Name, speed), func(t *testing.T) {
				t.Parallel()
				n := padFor(max(speed, startSpeed))
				crabPad := func(c *Course) {
					row := len(c.Rows) + crabRow(n)
					c.addPad(n)
					c.Rows[row] = parseRow("nnnnnnn", false)
				}
				before, after := &Course{}, &Course{}
				crabPad(before)
				before.addSegment(seg, false)
				after.addPad(n)
				after.addSegment(seg, false)
				crabPad(after)
				for lane := 0; lane < Lanes; lane += 3 {
					for name, c := range map[string]*Course{"before": before, "after": after} {
						c := &Course{Rows: append([]Row{}, c.Rows...)}
						end := float64(len(c.Rows)) + 1
						c.addPad(6)
						if !beatable(c, NewRunner(lane, 0), end, speed, 0.9) {
							t.Errorf("no way past a crab %s it from lane %d", name, lane)
						}
					}
				}
			})
		}
	}
}

func TestCrabsTurnUpOnOpenGround(t *testing.T) {
	c := NewCourse(3)
	c.Extend(6000)
	crabs := 0
	for i, r := range c.Rows {
		if r.Crab == 0 {
			continue
		}
		crabs++
		for z := i - 2; z <= i+2; z++ {
			if c.Rows[z].Tile != parseRow("#######", false).Tile || c.Rows[z].Roller {
				t.Errorf("crab at row %d is too close to an obstacle", i)
			}
		}
	}
	t.Logf("%d crabs in 6000 rows", crabs)
	if crabs < 20 {
		t.Errorf("only %d crabs in 6000 rows", crabs)
	}
}
