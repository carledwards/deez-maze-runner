package main

import (
	"math"
	"math/rand"
)

const (
	itemNone = iota
	itemGrenade
	itemShield
	itemMagnet
	itemHeart
)

const (
	maxGrenades  = 3
	magnetTime   = 8.0  // seconds
	magnetLanes  = 3    // how far to each side it reaches
	throwRange   = 15   // rows ahead in which a throw finds a target
	throwDefault = 8.0  // rows a throw travels when there is nothing to hit
	throwSpeed   = 14.0 // rows per second, on top of the runner's own speed
	messageTime  = 2.2
)

// Grenade flies along a fixed arc and goes off at the end of it.
type Grenade struct {
	From, To vec
	T, Dur   float64
	Live     bool // false if it will drop into the water
}

func (n Grenade) Pos() vec {
	k := math.Min(1, n.T/n.Dur)
	return vec{n.From.x, n.From.y + (n.To.y-n.From.y)*k + 5*k*(1-k), n.From.z + (n.To.z-n.From.z)*k}
}

// Bit is a scrap of flying debris or flame.
type Bit struct {
	Pos, Vel vec
	Size     float64
	Life     float64
	Col      Color
}

func (g *Game) say(msg string) { g.Msg, g.MsgFor = msg, messageTime }

func (g *Game) pickUp(row, lane int) {
	item := &g.Course.Rows[row].Item[lane]
	if *item == itemNone || g.R.Y > 1 {
		return
	}
	switch *item {
	case itemGrenade:
		if g.Grenades == maxGrenades {
			return
		}
		g.Grenades++
		if touch {
			g.say("GRENADE!  tap throw")
		} else {
			g.say("GRENADE!  press F to throw")
		}
	case itemHeart:
		if g.Lives == maxLives {
			return
		}
		g.Lives++
		g.say("+1 LIFE!")
	case itemShield:
		g.Shield = true
		g.say("SHIELD!  survives one crash")
	case itemMagnet:
		g.Magnet = magnetTime
		g.say("COIN MAGNET!")
	}
	*item = itemNone
}

// Throw lobs a grenade straight ahead. It homes in on the first wall in the
// runner's lane, or failing that the first barrier.
func (g *Game) Throw() {
	if g.Mode != Playing || g.Paused || g.Grenades == 0 {
		return
	}
	g.Grenades--
	from := vec{g.R.X, g.R.Y + 0.9, g.R.Z + 0.3}
	target := 0
	for row := int(g.R.Z) + 1; row <= int(g.R.Z)+throwRange && row < len(g.Course.Rows); row++ {
		tile := g.Course.TileAt(g.R.Lane, row)
		if tile == tileWall {
			target = row
			break
		}
		if target == 0 && (tile == tileHurdle || g.Course.Rows[row].Roller || g.crabOn(row)) {
			target = row
		}
	}
	n := Grenade{From: from, Live: true}
	n.From.x = float64(g.R.Lane)
	if target > 0 {
		n.To = vec{n.From.x, 0.5, float64(target) + 0.5}
	} else {
		n.To = vec{n.From.x, 0, from.z + throwDefault}
		if g.Course.TileAt(g.R.Lane, int(n.To.z)) == tileVoid {
			n.To.y, n.Live = waterY, false
		}
	}
	n.Dur = math.Max(0.08, (n.To.z-n.From.z)/(g.Speed+throwSpeed))
	g.Thrown = append(g.Thrown, n)
}

// blast flattens everything within one tile of the given spot.
func (g *Game) blast(lane, row int) {
	centre := vec{float64(lane), 0.6, float64(row) + 0.5}
	for i := 0; i < 26; i++ {
		col := []Color{colWhite, colGold, colShirt, colRed}[i%4]
		g.burst(centre, 5, 0.45, 0.34, col)
	}
	g.blastCrabs(lane, row)
	for z := max(0, row-1); z <= min(row+1, len(g.Course.Rows)-1); z++ {
		r := &g.Course.Rows[z]
		if r.Roller {
			for i := 0; i < 10; i++ {
				g.burst(vec{rollerX(z, g.Time), 0.4, float64(z) + 0.5}, 4, 0.8, 0.2, stripes(float64(i)*0.5))
			}
			r.Roller = false
		}
		for x := max(0, lane-1); x <= min(lane+1, Lanes-1); x++ {
			if h, _ := tileTop(r.Tile[x]); h == 0 {
				continue
			}
			for i := 0; i < 8; i++ {
				col := colStone.mul(0.7 + 0.4*rand.Float64())
				if r.Tile[x] == tileHurdle {
					col = stripes(float64(i) * 0.5)
				}
				g.burst(vec{float64(x), 0.8, float64(z) + 0.5}, 4, 0.9, 0.24, col)
			}
			r.Tile[x] = g.Course.floorAt(x, z)
		}
	}
}

func (g *Game) burst(at vec, speed, life, size float64, col Color) {
	v := func() float64 { return (rand.Float64()*2 - 1) * speed }
	g.Bits = append(g.Bits, Bit{at, vec{v(), math.Abs(v()) + 2, v() + 3}, size, life * (0.6 + 0.4*rand.Float64()), col})
}

// floorAt picks what is left behind when an obstacle is destroyed.
func (c *Course) floorAt(lane, row int) byte {
	if c.TileAt(lane, row-1) == tilePlank || c.TileAt(lane, row+1) == tilePlank {
		return tilePlank
	}
	return tileGrass
}

// tickItems moves everything that keeps going whatever the runner is doing.
func (g *Game) tickItems(dt float64) {
	g.MsgFor -= dt
	thrown := g.Thrown[:0]
	for _, n := range g.Thrown {
		n.T += dt
		if n.T < n.Dur {
			thrown = append(thrown, n)
		} else if n.Live {
			g.blast(int(n.To.x), int(n.To.z))
		}
	}
	g.Thrown = thrown

	bits := g.Bits[:0]
	for _, b := range g.Bits {
		b.Life -= dt
		b.Vel.y -= 12 * dt
		b.Pos = vec{b.Pos.x + b.Vel.x*dt, b.Pos.y + b.Vel.y*dt, b.Pos.z + b.Vel.z*dt}
		if b.Life > 0 {
			bits = append(bits, b)
		}
	}
	g.Bits = bits

	coins := g.Pulled[:0]
	for _, p := range g.Pulled {
		d := vec{g.R.X - p.x, g.R.Y + 0.6 - p.y, g.R.Z - p.z}
		dist := math.Sqrt(d.x*d.x + d.y*d.y + d.z*d.z)
		move := 26 * dt
		if dist <= move+0.2 {
			g.Coins++
			continue
		}
		coins = append(coins, vec{p.x + d.x/dist*move, p.y + d.y/dist*move, p.z + d.z/dist*move})
	}
	g.Pulled = coins
}

// attract pulls nearby coins loose while the magnet is running.
func (g *Game) attract() {
	at := int(g.R.Z)
	for row := max(0, at-1); row <= min(at+4, len(g.Course.Rows)-1); row++ {
		for lane := range g.Course.Rows[row].Coin {
			coin := &g.Course.Rows[row].Coin[lane]
			if *coin == coinNone || math.Abs(float64(lane)-g.R.X) > magnetLanes {
				continue
			}
			g.Pulled = append(g.Pulled, vec{float64(lane), coinY(*coin), float64(row) + 0.5})
			*coin = coinNone
		}
	}
}

// addItem sometimes leaves a pickup on a run-up of n rows starting at row.
func (c *Course) addItem(row, n int) {
	kind := byte(itemNone)
	switch p := c.rng.Float64(); {
	case p < 0.28:
		kind = itemGrenade
	case p < 0.40:
		kind = itemShield
	case p < 0.54:
		kind = itemMagnet
	case p < 0.62 && row >= lifeEvery: // only once it has sped up
		kind = itemHeart
	}
	c.Rows[row+2+c.rng.Intn(n-4)].Item[c.rng.Intn(Lanes)] = kind
}

func (cv *Canvas) drawItems(g *Game) {
	cube := func(p vec, w, h float64, c Color) {
		cv.drawBox(box{vec{p.x - w/2, p.y - h/2, p.z - w/2}, vec{p.x + w/2, p.y + h/2, p.z + w/2}, c, false})
	}
	grenade := func(p vec) {
		cube(p, 0.36, 0.4, colGrenade)
		cube(vec{p.x, p.y + 0.27, p.z}, 0.18, 0.14, colRed)
	}
	first := max(0, int(g.R.Z)-4)
	for row := first; row < min(first+32, len(g.Course.Rows)); row++ {
		for lane, kind := range g.Course.Rows[row].Item {
			if kind == itemNone {
				continue
			}
			p := vec{float64(lane), 0.62 + 0.1*math.Sin(g.Time*5), float64(row) + 0.5}
			pad := vec{p.x, 0.03, p.z}
			switch kind {
			case itemGrenade:
				cube(pad, 0.9, 0.06, colGold)
				grenade(p)
			case itemShield:
				cube(pad, 0.9, 0.06, colWhite)
				cube(p, 0.46, 0.5, colShield)
			case itemHeart:
				cube(pad, 0.9, 0.06, colWhite)
				for _, dx := range []float64{-0.17, 0.17} {
					cube(vec{p.x + dx, p.y + 0.2, p.z}, 0.26, 0.2, colRed)
				}
				cube(p, 0.6, 0.22, colRed)
				cube(vec{p.x, p.y - 0.2, p.z}, 0.26, 0.2, colRed)
			case itemMagnet: // a horseshoe, points up
				cube(pad, 0.9, 0.06, colWhite)
				cube(vec{p.x, p.y - 0.15, p.z}, 0.5, 0.2, colMagnet)
				for _, dx := range []float64{-0.17, 0.17} {
					cube(vec{p.x + dx, p.y + 0.05, p.z}, 0.16, 0.24, colMagnet)
					cube(vec{p.x + dx, p.y + 0.23, p.z}, 0.16, 0.12, colWhite)
				}
			}
		}
	}
	for _, n := range g.Thrown {
		grenade(n.Pos())
	}
	for _, p := range g.Pulled {
		cube(p, 0.3, 0.3, colGold)
	}
	for _, b := range g.Bits {
		cube(b.Pos, b.Size, b.Size, b.Col)
	}
}
