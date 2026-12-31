package main

import "math"

// Tuning. The jump is defined by distance, not time, so a gap that is
// clearable at low speed is clearable at high speed; you just get less time
// to react.
const (
	startSpeed = 7.0  // rows per second, once warmed up
	maxSpeed   = 13.0 // rows per second
	easySpeed  = 4.2  // rows per second at the very start, to learn the controls
	easyFor    = 50.  // rows run at easySpeed
	easyUntil  = 150. // rows by which the warm-up has blended into full speed
	minSpeed   = 3.0  // slowing down never goes below this, or jumps float
	jumpLength = 4.2  // rows covered by a jump on flat ground
	jumpHeight = 1.6
	jumpBuffer = 0.2 // seconds before landing in which a jump press is remembered
	lateJump   = 0.1 // seconds after running off an edge in which a jump still works
	lateMax    = 0.9 // ...but never more than this many rows
	jumpWait   = 2.0 // rows an early press may wait for a spot that clears the gap
	sideBuffer = 1.0 // rows a side-step blocked by a wall is remembered
	edgeGrace  = 0.3 // rows of forgiveness at the edge of a gap
	laneSpeed  = 10. // lanes per second when side-stepping
	leanSpeed  = 3.5 // lanes per second when drifting towards the next lane
	rollSpeed  = 5.5 // lanes per second with the phone's stick pushed all the way
	rollAccel  = 35. // how fast rolling speeds up and slows down, per second
	rollSettle = 5.  // lanes per second when rolling to rest in a lane
	leanMax    = 0.4 // of a lane: under half, so still in the old lane

	jumpV   = 4 * jumpHeight / jumpLength
	gravity = 2 * jumpV / jumpLength
)

// fullSpeed is the pace of the course at row z, leaving out the warm-up.
func fullSpeed(z float64) float64 {
	return math.Min(maxSpeed, startSpeed+z/100)
}

// speedAt is how fast the runner goes at row z without turbo or slowing down.
func speedAt(z float64) float64 {
	warm := math.Max(0, math.Min(1, (z-easyFor)/(easyUntil-easyFor)))
	return easySpeed + (fullSpeed(z)-easySpeed)*warm
}

type Action int

const (
	ActNone Action = iota
	ActLeft
	ActRight
	ActJump
)

type Fate int

const (
	Alive Fate = iota
	Fell
	Crashed
)

// Runner is the complete physical state of the player. It is a plain value so
// tests can copy it and search for a way through each segment.
type Runner struct {
	X, Y, Z  float64
	VY       float64 // height gained per row travelled
	Lane     int
	Grounded bool
	Buffer   float64 // seconds left on a remembered jump press
	Pace     float64 // speed as a fraction of fullSpeed
	Push     float64 // the phone's stick, -1 to 1: sideways speed, not a lane
	Roll     float64 // lanes per second while the stick is pushed
	Settling bool    // rolling to rest after the stick was let go
	Lean     float64 // -1 or 1 while drifting towards the next lane, else 0
	Slipped  bool    // in the air by running off an edge, not by jumping
	Off      float64 // rows since slipping off
	Side     Action  // side-step waiting for a wall to pass
	SideLeft float64 // rows until that side-step is forgotten
	Fate     Fate
}

func NewRunner(lane int, z float64) Runner {
	return Runner{X: float64(lane), Z: z, Lane: lane, Grounded: true, Pace: 1}
}

func (r *Runner) Act(c *Course, a Action) {
	if r.Fate != Alive {
		return
	}
	switch a {
	case ActJump:
		r.Buffer = jumpBuffer
	case ActLeft, ActRight:
		to := r.Lane - 1
		if a == ActRight {
			to = r.Lane + 1
		}
		if to < 0 || to >= Lanes {
			return
		}
		// Side-stepping into something right beside you waits for it to pass.
		if !r.open(c, to) {
			r.Side, r.SideLeft = a, sideBuffer
			return
		}
		r.Lane, r.Side = to, ActNone
	}
}

// roll moves the runner sideways like a ball: the stick sets its speed.
func (r *Runner) roll(c *Course, dt float64) {
	want := math.Copysign(math.Pow(math.Abs(r.Push), 1.6), r.Push) * rollSpeed // gentle near the middle
	r.Roll += math.Max(-rollAccel*dt, math.Min(rollAccel*dt, want-r.Roll))
	x := math.Max(0, math.Min(Lanes-1, r.X+r.Roll*math.Min(1, r.Pace)*dt))
	if lane := int(math.Round(x)); lane != r.Lane && !r.open(c, lane) {
		// Rest against whatever is there, rather than crash into its side.
		x, r.Roll = float64(r.Lane)+math.Copysign(0.45, x-float64(r.Lane)), 0
	}
	r.X, r.Lane, r.Side = x, int(math.Round(x)), ActNone
}

// open reports whether nothing blocks a side-step into a lane.
func (r *Runner) open(c *Course, lane int) bool {
	if lane < 0 || lane >= Lanes {
		return false
	}
	h, ok := tileTop(c.TileAt(lane, int(math.Floor(r.Z))))
	return !ok || h <= r.Y+0.2
}

func (r *Runner) Step(c *Course, dt, speed, now float64) {
	if r.Fate != Alive {
		return
	}
	dz := speed * dt
	r.Z += dz
	if r.Side != ActNone {
		left := r.SideLeft - dz
		if r.Act(c, r.Side); r.Side != ActNone {
			if r.SideLeft = left; left <= 0 {
				r.Side = ActNone
			}
		}
	}
	goal, rate := float64(r.Lane), laneSpeed
	if r.Settling {
		rate = rollSettle
	}
	if r.Lean != 0 {
		goal, rate = goal+r.Lean*leanMax, leanSpeed
	}
	// Slowing down slows side-steps to match, so they cover the same ground.
	// Turbo doesn't speed them up: that would only make steering twitchy.
	rate *= math.Min(1, r.Pace)
	if d := goal - r.X; r.Push != 0 {
		r.roll(c, dt)
	} else if math.Abs(d) <= rate*dt {
		r.X, r.Settling = goal, false
	} else {
		r.X += math.Copysign(rate*dt, d)
	}

	r.Off += dz
	switch {
	case r.Buffer <= 0:
	case r.Grounded:
		// A press made in mid-air may hold on for a better take-off point; a
		// press made on the ground always jumps at once.
		if r.Buffer < jumpBuffer && r.shouldWait(c) {
			r.Buffer += dt
		} else {
			r.VY, r.Grounded, r.Slipped, r.Buffer = jumpV, false, false, 0
		}
	case r.Slipped && r.Off <= math.Min(lateJump*speed, lateMax):
		// Land where a jump from the edge would have, so that being late
		// doesn't overshoot a small island.
		left := jumpLength - r.Off
		r.VY, r.Slipped, r.Buffer = gravity*left/2-r.Y/left, false, 0
	}
	r.Buffer -= dt

	if !r.Grounded {
		r.Y += r.VY*dz - gravity*dz*dz/2
		r.VY -= gravity * dz
	}

	lane := int(math.Round(r.X))
	tile := c.TileAt(lane, int(math.Floor(r.Z)))
	top, solid := tileTop(tile)
	// Clipping the top of a hurdle is forgiven. Walls never are: the peak of a
	// jump comes close enough to the top to climb on otherwise.
	if solid && (top > r.Y+0.35 || tile == tileWall) {
		if r.Y < 0 {
			r.Fate = Fell
		} else {
			r.Fate = Crashed
		}
		return
	}
	if !solid {
		// Gap edges are forgiving: ground just behind or ahead still counts.
		for _, off := range []float64{-edgeGrace, edgeGrace} {
			h, ok := tileTop(c.TileAt(lane, int(math.Floor(r.Z+off))))
			if ok && h == 0 {
				top, solid = 0, true
			}
		}
	}
	switch {
	case solid && r.VY <= 0 && r.Y <= top:
		r.Y, r.VY, r.Grounded = top, 0, true
	case r.Grounded && (!solid || r.Y > top):
		r.Grounded, r.VY = false, 0
		r.Slipped, r.Off = true, 0
	}
	if r.Y < -0.35 {
		r.Fate = Fell
		return
	}

	for row := int(r.Z) - 1; row <= int(r.Z)+1; row++ {
		if row < 0 || row >= len(c.Rows) || !c.Rows[row].Roller {
			continue
		}
		if math.Abs(r.Z-float64(row)-0.5) < rollerHalfD+0.1 &&
			math.Abs(r.X-rollerX(row, now)) < rollerHalfW+0.15 &&
			r.Y < hurdleHeight-0.1 {
			r.Fate = Crashed
			return
		}
	}
}

// shouldWait reports whether jumping now would land in a gap, while jumping a
// little further along the same ground would clear it.
func (r *Runner) shouldWait(c *Course) bool {
	flat := func(z float64) bool {
		h, ok := tileTop(c.TileAt(r.Lane, int(math.Floor(z))))
		return ok && h == 0
	}
	if flat(r.Z + jumpLength) {
		return false
	}
	for d := 0.1; d <= jumpWait; d += 0.1 {
		row := int(r.Z + d)
		if !flat(r.Z+d) || row < len(c.Rows) && c.Rows[row].Roller {
			return false
		}
		if flat(r.Z + d + jumpLength) {
			return true
		}
	}
	return false
}
