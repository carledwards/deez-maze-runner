package main

import (
	"math"
	"testing"
)

// playOn starts a game on open ground with the given stretch 8 rows ahead.
func playOn(ahead ...string) *Game {
	g := NewGame(1)
	g.Reset(1)
	g.Course = &Course{rng: g.Course.rng}
	g.Course.addPad(10)
	g.Course.addSegment(Segment{Map: ahead}, false)
	g.Course.addPad(200)
	return g
}

func ticks(g *Game, n int) {
	for i := 0; i < n; i++ {
		g.Tick(1.0 / tickRate)
	}
}

func TestGrenadeOpensWall(t *testing.T) {
	g := playOn("WWWWWWW")
	g.Throw()
	if len(g.Thrown) != 0 {
		t.Fatal("threw a grenade without having one")
	}
	g.Grenades = 1
	g.Throw()
	ticks(g, 4*tickRate)
	if g.Lives != startLives || g.R.Z < 12 {
		t.Errorf("did not get through: lives %d, row %.1f", g.Lives, g.R.Z)
	}
	if g.Course.TileAt(0, 10) != tileWall {
		t.Error("blast reached the far edge of the wall")
	}
}

func TestGrenadeLeavesBridgeIntact(t *testing.T) {
	g := playOn("..===..", "..nnn..", "..===..")
	g.blast(3, 11)
	for lane, want := range []byte("..===..") {
		if got := g.Course.TileAt(lane, 11); got != want {
			t.Errorf("lane %d: %c, want %c", lane, got, want)
		}
	}
}

func TestGrenadeDestroysSlidingBarrier(t *testing.T) {
	g := playOn("MMMMMMM")
	g.Grenades = 1
	g.Throw()
	ticks(g, tickRate)
	if g.Course.Rows[10].Roller {
		t.Error("sliding barrier survived")
	}
}

func TestShieldSurvivesOneCrash(t *testing.T) {
	g := playOn("WWWWWWW", "#######", "#######", "#######", "WWWWWWW")
	g.Shield = true
	ticks(g, 140) // past the first wall, short of the second
	if g.Shield || g.Lives != startLives {
		t.Fatalf("shield %v, lives %d after first wall", g.Shield, g.Lives)
	}
	ticks(g, tickRate)
	if g.Lives != startLives-1 {
		t.Errorf("lives %d after second wall, want %d", g.Lives, startLives-1)
	}
}

func TestMagnetPullsCoins(t *testing.T) {
	coins := func(magnet float64) int {
		g := playOn("o#####o")
		g.Magnet = magnet
		ticks(g, 2*tickRate)
		return g.Coins
	}
	if got := coins(0); got != 0 {
		t.Errorf("without magnet: %d coins, want 0", got)
	}
	if got := coins(magnetTime); got != 2 {
		t.Errorf("with magnet: %d coins, want 2", got)
	}
}

func TestPickups(t *testing.T) {
	g := playOn("###g###", "###g###", "###g###", "###g###")
	ticks(g, 4*tickRate)
	if g.Grenades != maxGrenades {
		t.Errorf("have %d grenades, want the limit of %d", g.Grenades, maxGrenades)
	}
}

func TestBrakeAndTurbo(t *testing.T) {
	for cmd, factor := range map[Cmd]float64{CmdBrake: brakeTo, CmdTurbo: turboTo} {
		g := playOn("#######")
		check := func(when string, factor float64) {
			t.Helper()
			if want := math.Max(minSpeed, speedAt(g.R.Z)*factor); math.Abs(g.Speed-want) > 0.1 {
				t.Errorf("command %d, %s: speed %.1f, want %.1f", cmd, when, g.Speed, want)
			}
		}
		handleKey(g, Key{Cmd: cmd}, nil)
		ticks(g, tickRate)
		check("held", factor)
		handleKey(g, Key{Cmd: cmd, Release: true}, nil)
		ticks(g, tickRate/3)
		check("released", 1)
		handleTap(g, cmd, nil)
		ticks(g, tickRate/3)
		check("tapped without release events", factor)
		ticks(g, tickRate)
		check("after the tap", 1)
	}
}

func TestExtraLives(t *testing.T) {
	// Run 900m of open ground, passing every speed-up.
	run := func(lives int) *Game {
		g := playOn("#######")
		g.Course.addPad(1100)
		g.Lives = lives
		for g.Distance() < 900 && g.Mode == Playing {
			ticks(g, 1)
		}
		return g
	}
	if g := run(1); g.Lives != 4 || g.Bonus != 3 {
		t.Errorf("from 1 life: %d lives, %d bonuses, want 4 and 3", g.Lives, g.Bonus)
	}
	if g := run(startLives); g.Lives != maxLives {
		t.Errorf("from %d lives: %d, want the limit of %d", startLives, g.Lives, maxLives)
	}
	for lives, want := range map[int]int{1: 2, maxLives: maxLives} {
		g := playOn("#######")
		g.Course.Rows[8].Item[3] = itemHeart
		g.Lives = lives
		ticks(g, 2*tickRate)
		if g.Lives != want {
			t.Errorf("heart with %d lives gave %d, want %d", lives, g.Lives, want)
		}
	}
}
