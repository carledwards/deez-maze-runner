package main

import "math"

type Color struct{ R, G, B float64 }

func (c Color) mul(k float64) Color { return Color{c.R * k, c.G * k, c.B * k} }
func (c Color) mix(d Color, k float64) Color {
	return Color{c.R + (d.R-c.R)*k, c.G + (d.G-c.G)*k, c.B + (d.B-c.B)*k}
}

var (
	colHaze     = Color{120, 170, 200}
	colGrassA   = Color{104, 176, 74}
	colGrassB   = Color{88, 158, 64}
	colDirt     = Color{124, 86, 54}
	colPlankA   = Color{196, 146, 86}
	colPlankB   = Color{172, 124, 70}
	colStone    = Color{150, 150, 164}
	colRed      = Color{222, 58, 48}
	colWhite    = Color{240, 236, 226}
	colWater    = Color{24, 78, 128}
	colFoam     = Color{70, 140, 180}
	colGold     = Color{255, 208, 48}
	colSkin     = Color{240, 190, 150}
	colShirt    = Color{255, 120, 30}
	colPants    = Color{40, 50, 110}
	colCrab     = Color{240, 84, 40}
	colCrabDark = Color{176, 48, 28}
	colHair     = Color{70, 40, 24}
	colGrenade  = Color{38, 48, 40}
	colShield   = Color{70, 200, 255}
	colMagnet   = Color{225, 50, 190}
)

// Camera: a drone hovering behind and above the runner, tilted down.
const (
	camHeight = 7.5
	camBack   = 6.6
	camPitch  = 0.66
	waterY    = -3.0
)

type vec struct{ x, y, z float64 }

// Canvas is a W x H pixel image; each terminal cell shows two stacked pixels.
type Canvas struct {
	W, H  int
	Pix   []Color
	depth []float64

	cam        vec
	focal      float64
	sinP, cosP float64
}

func (cv *Canvas) Resize(w, h int) {
	if w == cv.W && h == cv.H {
		return
	}
	cv.W, cv.H = w, h
	cv.Pix = make([]Color, w*h)
	cv.depth = make([]float64, w*h)
}

type box struct {
	lo, hi vec
	col    Color
	stripe bool
}

func (cv *Canvas) Draw(g *Game) {
	cv.sinP, cv.cosP = math.Sincos(camPitch)
	cv.focal = math.Min(1.4*float64(cv.H), 0.85*float64(cv.W))
	mid := float64(Lanes-1) / 2
	cv.cam = vec{mid + (g.R.X-mid)*0.5, camHeight, g.R.Z - camBack}

	for py := 0; py < cv.H; py++ {
		for px := 0; px < cv.W; px++ {
			i := py*cv.W + px
			cv.Pix[i], cv.depth[i] = cv.trace(g, cv.ray(px, py))
		}
	}
	first := int(g.R.Z) - 4
	for row := max(first, 0); row < min(first+32, len(g.Course.Rows)); row++ {
		r := &g.Course.Rows[row]
		z := float64(row) + 0.5
		if r.Roller {
			x := rollerX(row, g.Time)
			cv.drawBox(box{vec{x - rollerHalfW, 0, z - rollerHalfD}, vec{x + rollerHalfW, hurdleHeight, z + rollerHalfD}, colRed, true})
		}
		for lane, kind := range r.Coin {
			if kind == coinNone {
				continue
			}
			w := 0.08 + 0.18*math.Abs(math.Cos(g.Time*4+z*0.4))
			x, y := float64(lane), coinY(kind)
			cv.drawBox(box{vec{x - w, y - 0.26, z - 0.06}, vec{x + w, y + 0.26, z + 0.06}, colGold, false})
		}
	}
	cv.drawItems(g)
	for _, c := range g.Crabs {
		cv.drawCrab(g, c)
	}
	cv.drawRunner(g)
}

func (cv *Canvas) ray(px, py int) vec {
	x := float64(px) + 0.5 - float64(cv.W)/2
	u := float64(cv.H)/2 - float64(py) - 0.5
	return vec{x, -cv.sinP*cv.focal + cv.cosP*u, cv.cosP*cv.focal + cv.sinP*u}
}

// trace walks a ray through the tile grid until it hits a tile or the water.
// Returned depth is the ray parameter t, comparable across objects.
func (cv *Canvas) trace(g *Game, d vec) (Color, float64) {
	o := cv.cam
	if d.y >= -1e-6 {
		return colHaze, math.Inf(1)
	}
	tEnd := (waterY - o.y) / d.y
	t := (wallHeight - o.y) / d.y // nothing is taller than a wall

	x, z := o.x+0.5+d.x*t, o.z+d.z*t
	cx, cz := int(math.Floor(x)), int(math.Floor(z))
	stepX, nextX, dX := axis(o.x+0.5, d.x, cx)
	stepZ, nextZ, dZ := axis(o.z, d.z, cz)
	side := 0 // which axis was crossed last: 0 none, 1 x, 2 z

	for t < tEnd {
		if cx < 0 && stepX <= 0 || cx >= Lanes && stepX >= 0 {
			break // off the side and heading away: only water from here
		}
		exit := tEnd // plain comparisons: this loop is most of the drawing time
		if nextX < exit {
			exit = nextX
		}
		if nextZ < exit {
			exit = nextZ
		}
		tile := g.Course.TileAt(cx, cz)
		if top, ok := tileTop(tile); ok {
			bottom := -0.9
			if tile == tilePlank {
				bottom = -0.25
			}
			y := o.y + d.y*t
			if y < top && y > bottom {
				p := vec{o.x + d.x*t, y, o.z + d.z*t}
				return cv.fog(sideColor(tile, p, side), p.z), t
			}
			if y >= top && o.y+d.y*exit < top {
				tt := (top - o.y) / d.y
				p := vec{o.x + d.x*tt, top, o.z + d.z*tt}
				return cv.fog(shadow(g, topColor(tile, cx, cz, p), p), p.z), tt
			}
		}
		t = exit
		if nextX < nextZ {
			cx += stepX
			nextX += dX
			side = 1
		} else {
			cz += stepZ
			nextZ += dZ
			side = 2
		}
	}
	wx, wz := o.x+d.x*tEnd, o.z+d.z*tEnd
	wave := math.Sin(wx*1.3+g.Time*1.1) + math.Sin(wz*1.7-g.Time*0.8+wx*0.6)
	return cv.fog(colWater.mix(colFoam, math.Max(0, wave-0.9)*0.6), wz), tEnd
}

func axis(o, d float64, cell int) (step int, next, delta float64) {
	switch {
	case d > 1e-9:
		return 1, (float64(cell+1) - o) / d, 1 / d
	case d < -1e-9:
		return -1, (float64(cell) - o) / d, -1 / d
	}
	return 0, math.Inf(1), math.Inf(1)
}

func (cv *Canvas) fog(c Color, z float64) Color {
	k := (z - cv.cam.z - 14) / 22
	return c.mix(colHaze, math.Max(0, math.Min(0.85, k)))
}

func stripes(v float64) Color {
	if math.Mod(v+100, 1) < 0.5 {
		return colRed
	}
	return colWhite
}

func topColor(tile byte, cx, cz int, p vec) Color {
	switch tile {
	case tilePlank:
		c := colPlankA
		if cz%2 == 0 {
			c = colPlankB
		}
		if p.z-math.Floor(p.z) < 0.14 {
			c = c.mul(0.6)
		}
		return c
	case tileHurdle:
		return stripes(p.x * 1.0)
	case tileWall:
		return colStone.mul(1.15)
	}
	if (cx+cz)%2 == 0 {
		return colGrassA
	}
	return colGrassB
}

func sideColor(tile byte, p vec, side int) Color {
	k := 0.8
	if side == 1 {
		k = 0.6
	}
	if p.y < 0 {
		if tile == tilePlank {
			return colPlankB.mul(k * 0.7)
		}
		return colDirt.mul(k)
	}
	if tile == tileHurdle {
		return stripes(p.x).mul(k)
	}
	if math.Mod(p.y, 0.63) < 0.1 { // mortar lines
		k *= 0.75
	}
	return colStone.mul(k * 0.8)
}

// shadow darkens the ground under the runner: the main cue for judging jumps.
func shadow(g *Game, c Color, p vec) Color {
	if g.R.Y < p.y-0.05 {
		return c
	}
	dx, dz := p.x-g.R.X, p.z-g.R.Z
	switch d := dx*dx + dz*dz*1.6; {
	case d < 0.13:
		return c.mul(0.45)
	case d < 0.45 && g.Shield: // power-ups glow around the runner's feet
		return c.mix(colShield, 0.8)
	case d < 0.45 && (g.Magnet > 2 || g.Magnet > 0 && int(g.Magnet*8)%2 == 0):
		return c.mix(colMagnet, 0.8)
	}
	return c
}

func (cv *Canvas) project(p vec) (sx, sy float64, ok bool) {
	x, y, z := p.x-cv.cam.x, p.y-cv.cam.y, p.z-cv.cam.z
	depth := -y*cv.sinP + z*cv.cosP
	if depth < 0.5 {
		return 0, 0, false
	}
	up := y*cv.cosP + z*cv.sinP
	return float64(cv.W)/2 + cv.focal*x/depth, float64(cv.H)/2 - cv.focal*up/depth, true
}

func (cv *Canvas) drawBox(b box) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := 0; i < 8; i++ {
		p := b.lo
		if i&1 != 0 {
			p.x = b.hi.x
		}
		if i&2 != 0 {
			p.y = b.hi.y
		}
		if i&4 != 0 {
			p.z = b.hi.z
		}
		sx, sy, ok := cv.project(p)
		if !ok {
			return
		}
		x0, x1 = math.Min(x0, sx), math.Max(x1, sx)
		y0, y1 = math.Min(y0, sy), math.Max(y1, sy)
	}
	for py := max(0, int(y0)); py <= min(cv.H-1, int(y1)); py++ {
		for px := max(0, int(x0)); px <= min(cv.W-1, int(x1)); px++ {
			d := cv.ray(px, py)
			t, face, ok := hitBox(b, cv.cam, d)
			i := py*cv.W + px
			if !ok || t >= cv.depth[i] {
				continue
			}
			col := b.col
			if b.stripe {
				col = stripes(cv.cam.x + d.x*t - b.lo.x)
			}
			col = col.mul([]float64{0.65, 1, 0.82}[face])
			cv.Pix[i], cv.depth[i] = cv.fog(col, cv.cam.z+d.z*t), t
		}
	}
}

// hitBox is a slab test. face is the axis of the face hit: 0 x, 1 y, 2 z.
func hitBox(b box, o, d vec) (t float64, face int, ok bool) {
	near, far := math.Inf(-1), math.Inf(1)
	os, ds := [3]float64{o.x, o.y, o.z}, [3]float64{d.x, d.y, d.z}
	lo, hi := [3]float64{b.lo.x, b.lo.y, b.lo.z}, [3]float64{b.hi.x, b.hi.y, b.hi.z}
	for a := 0; a < 3; a++ {
		if math.Abs(ds[a]) < 1e-9 {
			if os[a] < lo[a] || os[a] > hi[a] {
				return 0, 0, false
			}
			continue
		}
		t0, t1 := (lo[a]-os[a])/ds[a], (hi[a]-os[a])/ds[a]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > near {
			near, face = t0, a
		}
		far = math.Min(far, t1)
	}
	return near, face, near <= far && near > 0
}

func (cv *Canvas) drawRunner(g *Game) {
	r := &g.R
	blink := g.Mode == Ready && int(g.Wait*12)%2 == 1
	if r.Y < waterY || blink {
		return
	}
	// On small screens the head is under two pixels wide, and would be drawn as
	// one or two depending on where it fell. There, the runner's middle is moved
	// to the nearest line between pixels, by at most half a pixel.
	const headWidth = 0.34
	column, snap := 0.0, false
	if sx, _, ok := cv.project(vec{r.X, r.Y + 1.1, r.Z}); ok {
		edge, _, _ := cv.project(vec{r.X + headWidth, r.Y + 1.1, r.Z})
		column, snap = math.Round(sx), edge-sx < 2.4
	}
	part := func(x, y, z, w, h, d float64, c Color) {
		mid := r.X
		if snap {
			p := vec{r.X, r.Y + y + h/2, r.Z + z}
			depth := -(p.y-cv.cam.y)*cv.sinP + (p.z-cv.cam.z)*cv.cosP
			mid = cv.cam.x + (column-float64(cv.W)/2)*depth/cv.focal
		}
		cv.drawBox(box{
			vec{mid + x - w/2, r.Y + y, r.Z + z - d/2},
			vec{mid + x + w/2, r.Y + y + h, r.Z + z + d/2}, c, false})
	}
	if r.Fate == Crashed { // flat on their back
		part(0, 0, 0.1, 0.44, 0.24, 0.5, colShirt)
		part(0, 0, -0.35, 0.3, 0.28, 0.3, colSkin)
		part(-0.12, 0, 0.6, 0.16, 0.18, 0.5, colPants)
		part(0.12, 0, 0.6, 0.16, 0.18, 0.5, colPants)
		return
	}
	swing := math.Sin(r.Z * 2.6)
	arms := 0.5
	if !r.Grounded {
		swing, arms = 0.9, 0.95 // mid-leap: legs split, arms up
	}
	if g.Mode == Title || g.Mode == Ready {
		swing = 0
	}
	part(-0.12, math.Max(0, swing)*0.15, swing*0.28, 0.17, 0.42, 0.2, colPants)
	part(0.12, math.Max(0, -swing)*0.15, -swing*0.28, 0.17, 0.42, 0.2, colPants)
	part(0, 0.4, 0, 0.42, 0.48, 0.26, colShirt)
	part(-0.29, arms, -swing*0.22, 0.14, 0.36, 0.16, colSkin)
	part(0.29, arms, swing*0.22, 0.14, 0.36, 0.16, colSkin)
	part(0, 0.9, 0.02, 0.3, 0.2, 0.28, colSkin)
	part(0, 1.06, -0.02, headWidth, 0.14, 0.34, colHair)
}
