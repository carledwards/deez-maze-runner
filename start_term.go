//go:build !js

package main

import (
	"time"

	"github.com/gdamore/tcell/v2"
)

func start(seed int64) error {
	dev, err := tcell.NewDevTty()
	if err != nil {
		return err
	}
	tty := &gameTty{Tty: dev, keys: make(chan Key, 64)}
	s, err := tcell.NewTerminfoScreenFromTty(tty)
	if err != nil {
		return err
	}
	if err := s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	dev.Write([]byte(keysOn))
	defer dev.Write([]byte(keysOff)) // runs before Fini leaves the alternate screen
	run(s, tty.keys, seed)
	return nil
}

// halveWhenSlow: a terminal that falls behind needs fewer frames to catch up.
const halveWhenSlow = true

// showResting is for the browser's on-screen controls.
func showResting(bool) {}

// newFrames says when to draw the next frame.
func newFrames(step time.Duration) (frames <-chan time.Time, stop func()) {
	t := time.NewTicker(step)
	return t.C, t.Stop
}
