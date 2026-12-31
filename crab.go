package main

import "math"

const (
	crabChance = 0.25 // of a run-up having a crab, once past crabFrom
	crabFrom   = 60   // rows
	crabNotice = 1.5  // seconds before you reach it that it jumps out
	crabSight  = 10.0 // ...but never closer than this many rows
	crabLeap   = 0.5  // seconds in the air
	crabSpeed  = 3.6  // lanes per second
	crabHeight = 0.45
	crabHalfW  = 0.45
)

// Crab leaps out of the water and scuttles towards the runner's lane. It only
// ever moves sideways: Row never changes.
type Crab struct {
	Row  int
	Side float64 // -1 came from the left, +1 from the right
	X, Y float64
	Dir  float64 // which way it is scuttling
	Age  float64
}

// crabRow is where on a run-up of n rows a crab may land: the middle, leaving
// space to land after the last obstacle and to line up for the next.
func crabRow(n int) int { return n / 2 }

func (c *Course) addCrab(row, n int) {
	if row < crabFrom || c.rng.Float64() >= crabChance {
		return
	}
	side := int8(1)
	if c.rng.Intn(2) == 0 {
		side = -1
	}
	c.Rows[row+crabRow(n)].Crab = side
}

func (g *Game) tickCrabs(dt float64) {
	sight := math.Max(crabSight, g.Speed*crabNotice)
	for row := int(g.R.Z); row <= int(g.R.Z+sight) && row < len(g.Course.Rows); row++ {
		r := &g.Course.Rows[row]
		if r.Crab == 0 {
			continue
		}
		c := Crab{Row: row, Side: float64(r.Crab)}
		r.Crab = 0
		c.place()
		g.Crabs = append(g.Crabs, c)
		for i := 0; i < 14; i++ {
			g.burst(vec{c.X, waterY + 0.2, float64(row) + 0.5}, 3, 0.8, 0.22, colFoam.mix(colWhite, float64(i%3)*0.4))
		}
		if !g.SeenCrab {
			g.SeenCrab = true
			g.say("CRAB!  jump it")
		}
	}

	live := g.Crabs[:0]
	for _, c := range g.Crabs {
		c.Age += dt
		switch {
		case c.Age < crabLeap:
			c.place()
		case c.X < -0.6 || c.X > Lanes-0.4: // walked off the edge
			c.X += c.Dir * crabSpeed * dt
			c.Y -= 6 * dt
		default:
			c.Y = 0
			// Once you are past, it keeps going the way it was heading.
			if gap := g.R.X - c.X; g.R.Z < float64(c.Row)+1 {
				c.Dir = math.Copysign(1, gap)
				c.X += c.Dir * math.Min(math.Abs(gap), crabSpeed*dt)
			} else {
				c.X += c.Dir * crabSpeed * dt
			}
		}
		if c.Y > waterY && float64(c.Row) > g.R.Z-6 {
			live = append(live, c)
		}
	}
	g.Crabs = live
}

// place puts a leaping crab on its arc from the water to the edge lane.
func (c *Crab) place() {
	k := math.Min(1, c.Age/crabLeap)
	edge := 3 + 3*c.Side
	c.X = edge + c.Side*2.4*(1-k)
	c.Y = waterY*(1-k) + 9*k*(1-k)
	c.Dir = -c.Side
}

func (g *Game) crabHit() bool {
	for _, c := range g.Crabs {
		if math.Abs(g.R.Z-float64(c.Row)-0.5) < 0.4 &&
			math.Abs(g.R.X-c.X) < crabHalfW+0.15 &&
			math.Abs(g.R.Y-c.Y) < crabHeight {
			return true
		}
	}
	return false
}

func (g *Game) crabOn(row int) bool {
	for _, c := range g.Crabs {
		if c.Row == row {
			return true
		}
	}
	return false
}

func (g *Game) blastCrabs(lane, row int) {
	live := g.Crabs[:0]
	for _, c := range g.Crabs {
		if c.Row < row-1 || c.Row > row+1 || math.Abs(c.X-float64(lane)) > 2.5 {
			live = append(live, c)
			continue
		}
		for i := 0; i < 12; i++ {
			g.burst(vec{c.X, 0.4, float64(c.Row) + 0.5}, 4, 0.9, 0.2, colCrab)
		}
	}
	g.Crabs = live
}

func (cv *Canvas) drawCrab(g *Game, c Crab) {
	z := float64(c.Row) + 0.5
	part := func(x, y, dz, w, h, d float64, col Color) {
		cv.drawBox(box{vec{c.X + x - w/2, c.Y + y, z + dz - d/2}, vec{c.X + x + w/2, c.Y + y + h, z + dz + d/2}, col, false})
	}
	step := 0.07 * math.Sin(c.Age*26)
	snap := 0.08 * math.Abs(math.Sin(c.Age*9))
	part(0, 0.12, 0, 0.62, 0.26, 0.44, colCrab)
	for _, side := range []float64{-1, 1} {
		part(side*0.4, 0, -0.14, 0.2, 0.2+step, 0.1, colCrabDark)
		part(side*0.4, 0, 0.14, 0.2, 0.2-step, 0.1, colCrabDark)
		part(side*0.46, 0.34+snap, -0.1, 0.24, 0.24, 0.2, colCrab) // claw
		part(side*0.13, 0.38, -0.12, 0.12, 0.16, 0.1, colWhite)    // eye
	}
}
