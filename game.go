package main

import (
	"fmt"
	"math"
)

type Mode int

const (
	Title Mode = iota
	Ready      // back at a checkpoint, about to run
	Playing
	Dying
	Over
)

const (
	startLives = 3
	maxLives   = 5
	lifeEvery  = 200 // metres between bonus lives, until top speed is reached
	dyingTime  = 0.8
	overPause  = 0.6 // seconds a tap is ignored after a run ends: it was meant as a jump
	readyTime  = 0.7
	brakeTo    = 0.6  // fraction of full speed while slowing down
	turboTo    = 1.4  // multiple of full speed while turbo is held
	speedTap   = 0.6  // seconds one press lasts where releases aren't reported
	brakeRate  = 25.0 // how fast speed changes, in rows per second per second
	holdDelay  = 0.20 // seconds a key is held before a tap becomes a glide
	flickTime  = 0.20 // seconds: a shorter push of the stick moves a whole lane
	flickPush  = 0.3  // how far it has to be pushed for that
	coast      = 0.06 // seconds of rolling on after the stick is let go
)

type Game struct {
	Course *Course
	R      Runner
	Mode   Mode
	Paused bool
	Time   float64
	Dead   float64 // seconds since death
	Ended  float64 // when the run ended
	Coins  int
	Lives  int
	Bonus  int     // bonus lives handed out so far
	Far    float64 // furthest point reached
	Wait   float64 // seconds left in Ready

	Grenades int
	Shield   bool
	Magnet   float64 // seconds left
	Thrown   []Grenade
	Bits     []Bit
	Pulled   []vec // coins flying towards the runner
	Crabs    []Crab
	SeenCrab bool
	Snipped  bool // a crab got the runner
	Msg      string
	MsgFor   float64

	Speed     float64 // current speed, in rows per second
	brakeDown bool
	turboDown bool
	brakeFor  float64
	turboFor  float64

	leftDown, rightDown bool
	held                Action
	heldFor             float64
	stickX, stickY      float64 // the phone's stick, -1 to 1; up is positive
	pushFor, pushMost   float64 // how long and how far it has been pushed sideways
	pushFrom            int     // the lane it was pushed from
	Best                int
	Record              bool
}

func NewGame(seed int64) *Game {
	g := &Game{}
	g.Reset(seed)
	g.Mode = Title
	return g
}

func (g *Game) Reset(seed int64) {
	*g = Game{Course: NewCourse(seed), R: NewRunner(Lanes/2, 2), Mode: Playing, Best: g.Best, Lives: startLives, Far: 2, Speed: easySpeed}
	g.Course.Extend(60)
}

func (g *Game) Distance() int { return int(g.Far) - 2 }
func (g *Game) Score() int    { return g.Distance() + 10*g.Coins }

func (g *Game) Act(a Action) {
	if g.Mode == Playing && !g.Paused {
		g.R.Act(g.Course, a)
	}
}

// Steer handles a real key press or release. A press moves one lane at once;
// keeping it down glides on, lane after lane.
func (g *Game) Steer(a Action, down bool) {
	if a == ActLeft {
		g.leftDown = down
	} else {
		g.rightDown = down
	}
	switch {
	case down:
		g.held, g.heldFor = a, 0
		g.Act(a)
	case g.leftDown:
		g.held = ActLeft
	case g.rightDown:
		g.held = ActRight
	default:
		g.held = ActNone
	}
}

// Boost is how much of the turbo's extra speed the runner has, from 0 to 1. It
// builds and fades with the real speed, not with the key.
func (g *Game) Boost() float64 {
	if g.Mode != Playing {
		return 0
	}
	b := (g.Speed/speedAt(g.R.Z) - 1) / (turboTo - 1)
	if b < 0.04 { // ordinary changes in speed
		return 0
	}
	return math.Min(1, b)
}

func (g *Game) ReleaseAll() {
	g.leftDown, g.rightDown, g.held = false, false, ActNone
	g.brakeDown, g.turboDown = false, false
	g.stickX, g.stickY = 0, 0
}

// Stick handles the phone's stick. How far it is pushed sets how fast the
// runner rolls sideways, and how much turbo or slowing down there is.
func (g *Game) Stick(x, y float64) {
	if g.stickX != 0 && g.stickX*x <= 0 {
		g.letGo()
	}
	if x != 0 && g.stickX*x <= 0 {
		g.pushFor, g.pushMost, g.pushFrom = 0, 0, g.R.Lane
		g.R.Roll = 0
	}
	g.pushMost = math.Max(g.pushMost, math.Abs(x))
	g.stickX, g.stickY = x, y
}

// letGo brings a roll to rest in a lane. A flick always gets to the next one.
func (g *Game) letGo() {
	r, dir := &g.R, ActRight
	if g.stickX < 0 {
		dir = ActLeft
	}
	flick := g.pushFor < flickTime && g.pushMost >= flickPush && r.Lane == g.pushFrom
	if flick || int(math.Round(r.X+r.Roll*coast)) != r.Lane {
		r.Act(g.Course, dir)
	}
	r.Settling = !flick
}

func (g *Game) Tick(dt float64) {
	if g.Paused {
		return
	}
	g.Time += dt
	g.tickItems(dt)
	switch g.Mode {
	case Ready:
		if g.Wait -= dt; g.Wait <= 0 {
			g.Mode = Playing
		}
	case Playing:
		g.R.Lean, g.R.Push = 0, g.stickX
		g.pushFor += dt
		if g.held != ActNone {
			g.heldFor += dt
			dir := 1.0
			if g.held == ActLeft {
				dir = -1
			}
			switch arrived := (g.R.X-float64(g.R.Lane))*dir > -0.03; { // near enough: a last tiny step would show as a hitch
			case arrived && g.heldFor >= holdDelay:
				g.Act(g.held)
			case arrived && g.R.open(g.Course, g.R.Lane+int(dir)):
				// Not yet sure this is a hold. Drifting on, rather than waiting
				// at the lane, keeps the start of a glide from feeling sticky.
				g.R.Lean = dir
			}
		}
		g.Course.Extend(int(g.R.Z) + 60)
		target := speedAt(g.R.Z)
		if g.brakeDown || g.brakeFor > 0 {
			target = math.Max(minSpeed, target*brakeTo)
		} else if g.stickY < 0 {
			target = math.Max(minSpeed, target*(1+g.stickY*(1-brakeTo)))
		} else if g.turboDown || g.turboFor > 0 || g.stickY > 0 {
			if g.turboDown || g.turboFor > 0 {
				target *= turboTo
			} else {
				target *= 1 + g.stickY*(turboTo-1)
			}
			if g.R.Grounded { // sparks at the heels
				g.burst(vec{g.R.X, 0.1, g.R.Z - 0.4}, 1.2, 0.25, 0.14, []Color{colGold, colShirt, colWhite}[int(g.Time*tickRate)%3])
			}
		}
		g.brakeFor -= dt
		g.turboFor -= dt
		g.Speed += math.Max(-brakeRate*dt, math.Min(brakeRate*dt, target-g.Speed))
		g.R.Pace = g.Speed / fullSpeed(g.R.Z)
		g.R.Step(g.Course, dt, g.Speed, g.Time)
		g.tickCrabs(dt)
		if g.R.Fate == Alive && g.crabHit() {
			g.R.Fate, g.Snipped = Crashed, true
		}
		if g.R.Fate == Crashed && g.Shield {
			g.Shield, g.R.Fate, g.Snipped = false, Alive, false
			g.blast(int(math.Round(g.R.X)), int(g.R.Z))
			g.say("SHIELD USED")
		}
		if g.Magnet > 0 {
			g.Magnet -= dt
			g.attract()
		}
		g.Far = math.Max(g.Far, g.R.Z)
		g.bonusLife()
		g.collect()
		if g.R.Fate != Alive {
			g.Mode, g.Dead, g.Magnet = Dying, 0, 0
			g.Lives--
			switch g.Lives {
			case 0:
			case 1:
				g.say("LAST LIFE!")
			default:
				g.say(fmt.Sprintf("%d LIVES LEFT", g.Lives))
			}
			if s := g.Score(); g.Lives == 0 && s > g.Best {
				g.Best, g.Record = s, true
			}
		}
	case Dying:
		g.Dead += dt
		if g.R.Fate == Fell {
			g.R.Y -= (3 + 14*g.Dead) * dt
			g.R.Z += 2 * dt
		} else {
			g.R.Y = math.Max(0, g.R.Y-5*dt)
			if g.Dead < 0.2 {
				g.R.Z -= 4 * dt
			}
		}
		if g.Dead > dyingTime {
			if g.Lives == 0 {
				g.Mode, g.Ended = Over, g.Time
				return
			}
			// The checkpoint is taken from Far, as a crash bounces the runner back.
			g.R = NewRunner(Lanes/2, g.Course.Checkpoint(g.Far)+0.5)
			g.Mode, g.Wait = Ready, readyTime
			g.Crabs, g.Snipped = nil, false
		}
	}
}

// bonusLife rewards reaching each new speed: +2 rows per second every 200m.
func (g *Game) bonusLife() {
	next := (g.Bonus + 1) * lifeEvery
	if g.Distance() < next || speedAt(float64(next-lifeEvery)) >= maxSpeed {
		return
	}
	g.Bonus++
	if g.Lives < maxLives {
		g.Lives++
		g.say("SPEED UP!  +1 LIFE")
	} else {
		g.say("SPEED UP!")
	}
}

func coinY(kind byte) float64 {
	if kind == coinHigh {
		return 1.7
	}
	return 0.5
}

func (g *Game) collect() {
	lane := int(math.Round(g.R.X))
	row := int(g.R.Z)
	if lane < 0 || lane >= Lanes || row >= len(g.Course.Rows) {
		return
	}
	g.pickUp(row, lane)
	coin := &g.Course.Rows[row].Coin[lane]
	if *coin != coinNone && math.Abs(g.R.Y+0.5-coinY(*coin)) < 0.9 {
		*coin = coinNone
		g.Coins++
	}
}
