package main

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// The lights must go all the way round, evenly spaced, and move, on the title
// screen and on game over panels of any width.
func TestChaseLights(t *testing.T) {
	screens := map[string]*Game{"title": NewGame(1)}
	for _, far := range []float64{5, 52, 502, 5002, 50002} {
		for _, coins := range []int{0, 75, 750} {
			g := NewGame(1)
			g.Reset(1)
			g.Mode, g.Lives, g.Far, g.Coins = Over, 0, far, coins
			screens[fmt.Sprintf("game over %vm %d coins", far, coins)] = g
		}
	}
	for name, g := range screens {
		t.Run(name, func(t *testing.T) { checkLights(t, g) })
	}
}

func checkLights(t *testing.T, g *Game) {
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(minCols, minLines)
	brightest := func() (bulbs int, bright map[[2]int]bool) {
		draw(s, &Canvas{}, g)
		bright = map[[2]int]bool{}
		for y := 1; y < minLines; y++ { // skip the score bar
			for x := 0; x < minCols; x++ {
				r, _, st, _ := s.GetContent(x, y)
				if r != '●' {
					continue
				}
				bulbs++
				fg, _, _ := st.Decompose()
				if r, g, b := fg.RGB(); max(r, g, b) > 200 {
					bright[[2]int{x, y}] = true
				}
			}
		}
		return
	}
	bulbs, before := brightest()
	if bulbs == 0 || bulbs%chaseGap != 0 || len(before) != bulbs/chaseGap {
		t.Fatalf("%d bulbs, %d bright: the pattern will not join up", bulbs, len(before))
	}
	ticks(g, 6) // just over one step of the chase
	_, after := brightest()
	for at := range after {
		if before[at] {
			t.Errorf("light at %v did not move", at)
		}
	}
}
