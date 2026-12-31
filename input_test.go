package main

import (
	"reflect"
	"testing"
)

func TestKittyInput(t *testing.T) {
	tty := &gameTty{keys: make(chan Key, 32)}
	if got := tty.filter("\x1bOD"); got != "\x1bOD" {
		t.Fatalf("legacy input should pass through, got %q", got)
	}
	tty.filter("\x1b[?11u")
	// Includes a sequence split across two reads, and an ignored auto-repeat.
	for _, in := range []string{"\x1b[D", "\x1b[1;1:2D", "\x1b[1;1", ":3D", "\x1b[32;1:1u\x1b[32;1:3u", "\x1b[97u", "\x1b[99;5u", "\x1b[O"} {
		if got := tty.filter(in); got != "" {
			t.Errorf("%q leaked %q to tcell", in, got)
		}
	}
	close(tty.keys)
	var got []Key
	for k := range tty.keys {
		got = append(got, k)
	}
	want := []Key{{Cmd: CmdLeft, Release: false}, {Cmd: CmdLeft, Release: true}, {Cmd: CmdJump, Release: false}, {Cmd: CmdJump, Release: true}, {Cmd: CmdLeft, Release: false}, {Cmd: CmdQuit, Release: false}, {Cmd: CmdBlur, Release: false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestHoldGlidesAndTapMovesOneLane(t *testing.T) {
	run := func(release int) int {
		g := NewGame(1)
		g.Reset(1)
		g.Steer(ActLeft, true)
		for i := 0; i < 40; i++ {
			if i == release {
				g.Steer(ActLeft, false)
			}
			g.Tick(1.0 / tickRate)
		}
		return g.R.Lane
	}
	if got := run(6); got != 2 {
		t.Errorf("a 100ms tap ended in lane %d, want 2", got)
	}
	if got := run(99); got != 0 {
		t.Errorf("holding left ended in lane %d, want 0", got)
	}
}

func TestLivesAndCheckpoints(t *testing.T) {
	g := NewGame(1)
	g.Reset(1)
	deaths, prev := 0, g.Mode
	for i := 0; i < 120*tickRate && g.Mode != Over; i++ {
		g.Tick(1.0 / tickRate)
		if g.Mode == Dying && prev != Dying {
			deaths++
		}
		if g.Mode == Ready && prev != Ready {
			for z := int(g.R.Z); z < int(g.R.Z)+6; z++ {
				if g.Course.TileAt(g.R.Lane, z) != tileGrass || g.Course.Rows[z].Roller {
					t.Errorf("respawned at unsafe row %d", z)
				}
			}
		}
		prev = g.Mode
	}
	if g.Mode != Over || deaths != startLives {
		t.Errorf("mode %v after %d deaths, want game over after %d", g.Mode, deaths, startLives)
	}
}

func TestLettersIgnoreCase(t *testing.T) {
	for _, ch := range "FPRQ" {
		if runeCmd(ch) == CmdNone {
			t.Errorf("%c does nothing", ch)
		}
	}
}

func TestTapJumpsOrStarts(t *testing.T) {
	seed := func() int64 { return 1 }
	g := NewGame(1)
	handleTap(g, CmdTap, seed)
	if g.Mode != Playing || g.R.Buffer > 0 {
		t.Fatal("a tap on the title should start a run, and only that")
	}
	handleTap(g, CmdTap, seed)
	if g.R.Buffer <= 0 {
		t.Fatal("a tap during a run did not jump")
	}
	g.Lives, g.Mode, g.R.Fate = 0, Dying, Crashed
	for g.Mode != Over {
		ticks(g, 1)
	}
	handleTap(g, CmdTap, seed)
	if g.Mode != Over {
		t.Fatal("a late jump skipped the game over screen")
	}
	ticks(g, tickRate)
	handleTap(g, CmdTap, seed)
	if g.Mode != Playing {
		t.Fatal("a tap did not start another run")
	}
}
