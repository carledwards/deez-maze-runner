// Maze Runner: run, jump and dodge along a floating course, seen from a
// drone following behind. Rendered in the terminal with half-block pixels.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

const (
	tickRate = 60
	// Bigger terminals get a centred picture; past this size, the amount of
	// colour data per frame starts to slow terminals down.
	maxCols, maxLines = 150, 50
	minCols, minLines = 50, 16
)

// touch is set in phone browsers, where the player swipes instead of typing.
var touch bool

func main() {
	seed := flag.Int64("seed", 0, "course seed: the same seed gives the same course every run (0 = random)")
	flag.Parse()

	if err := start(*seed); err != nil {
		fmt.Fprintln(os.Stderr, "funz-stuff-maze-runner:", err)
		os.Exit(1)
	}
}

func run(s tcell.Screen, keys <-chan Key, fixedSeed int64) {
	newSeed := func() int64 {
		if fixedSeed != 0 {
			return fixedSeed
		}
		return time.Now().UnixNano()
	}
	events := make(chan tcell.Event, 64)
	quit := make(chan struct{})
	defer close(quit)
	go s.ChannelEvents(events, quit)

	g := NewGame(newSeed())
	cv := &Canvas{}
	const step = time.Second / tickRate
	frames, stop := newFrames(step)
	defer func() { stop() }()

	pace, skip, show := pacer{last: time.Now()}, false, redraw{}
	show.touch(time.Now())
	// wake restarts the frames, if they had stopped, when something happens.
	wake := func() {
		now := time.Now()
		show.touch(now)
		if frames == nil {
			frames, stop = newFrames(step)
			pace = pacer{last: now} // the time asleep doesn't count
		}
	}
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			wake()
			switch ev := ev.(type) {
			case *tcell.EventResize:
				s.Clear()
				s.Sync()
			case *tcell.EventKey:
				if handleTap(g, tcellCmd(ev), newSeed) {
					return
				}
			}
		case k := <-keys:
			wake()
			if handleKey(g, k, newSeed) {
				return
			}
		case now := <-frames:
			for n := pace.steps(now, step); n > 0; n-- {
				g.Tick(1.0 / tickRate)
			}
			if skip {
				skip = false
				continue
			}
			if !show.due(g, now) {
				if show.asleep(g, now) {
					stop()
					frames = nil // a nil channel never delivers
				}
				continue
			}
			began := time.Now()
			draw(s, cv, g)
			showResting(resting(g))
			// If the terminal can't keep up, drop to 30 fps rather than lag.
			skip = halveWhenSlow && time.Since(began) > step*8/10
		}
	}
}

// pacer turns uneven frame times into an even number of game steps. It follows
// real time, so a slow frame never slows the game down.
type pacer struct {
	last  time.Time
	owed  time.Duration // time not yet stepped
	drift time.Duration // how far rounding has strayed from the real clock
}

// steps returns how many steps are due. Frame times close to a multiple of half
// a step count as exactly that: some browsers round their clocks to whole
// milliseconds, and following every wobble would step 0 times on one frame and
// twice on the next, which looks choppy at any frame rate.
func (p *pacer) steps(now time.Time, step time.Duration) (n int) {
	dt := min(now.Sub(p.last), 6*step)
	p.last = now
	even := dt.Round(step / 2)
	if stray := dt - even; even > 0 && stray.Abs() < step/6 {
		p.drift += stray
		dt = even
		if p.drift.Abs() > step*2/3 {
			dt, p.drift = dt+p.drift, 0
		}
	}
	p.owed += dt
	for ; p.owed >= step/2; p.owed -= step {
		n++
	}
	return n
}

// redraw decides which frames are worth drawing, so that a game nobody is
// playing doesn't keep the processor busy or drain a phone.
type redraw struct {
	dirty  bool      // something was pressed or resized since the last picture
	step   int       // where the marquee lights were in the last picture
	active time.Time // last press, or last moment of a run
}

// restAfter is how long the title and game over screens stay lively untouched.
const restAfter = 15 * time.Second

func (r *redraw) touch(now time.Time) { r.dirty, r.active = true, now }

func resting(g *Game) bool { return g.Paused || g.Mode == Title || g.Mode == Over }

// asleep reports whether nothing will change until the next press.
func (r *redraw) asleep(g *Game, now time.Time) bool {
	return resting(g) && !r.dirty && (g.Paused || now.Sub(r.active) >= restAfter)
}

// due is always true during a run. The title and game over screens only change
// when their lights move on, and a paused game not at all, as its time stops.
func (r *redraw) due(g *Game, now time.Time) bool {
	if !resting(g) {
		r.active = now
	}
	if r.asleep(g, now) {
		return false
	}
	step := int(g.Time * chaseSpeed)
	if resting(g) && !r.dirty && step == r.step {
		return false
	}
	r.dirty, r.step = false, step
	return true
}

// handleKey takes real press and release events.
func handleKey(g *Game, k Key, newSeed func() int64) (quit bool) {
	switch {
	case k.Cmd == CmdBlur:
		g.ReleaseAll()
	case k.Cmd == CmdStick:
		g.Stick(k.X, k.Y)
	case k.Cmd == CmdLeft:
		g.Steer(ActLeft, !k.Release)
	case k.Cmd == CmdRight:
		g.Steer(ActRight, !k.Release)
	case k.Cmd == CmdBrake:
		g.brakeDown = !k.Release
	case k.Cmd == CmdTurbo:
		g.turboDown = !k.Release
	case !k.Release:
		return handleTap(g, k.Cmd, newSeed)
	}
	return false
}

// handleTap takes plain key input, where holding a key just repeats it.
func handleTap(g *Game, c Cmd, newSeed func() int64) (quit bool) {
	switch c {
	case CmdQuit:
		return true
	case CmdPause:
		if g.Mode != Title && g.Mode != Over {
			g.Paused = !g.Paused
		}
	case CmdRestart:
		if g.Mode != Title {
			g.Reset(newSeed())
		}
	case CmdBrake:
		g.brakeFor, g.turboFor = speedTap, 0
	case CmdTurbo:
		g.turboFor, g.brakeFor = speedTap, 0
	case CmdThrow:
		g.Throw()
	case CmdLeft:
		g.Act(ActLeft)
	case CmdRight:
		g.Act(ActRight)
	case CmdTap:
		switch {
		case g.Mode == Title, g.Mode == Over && g.Time-g.Ended > overPause:
			g.Reset(newSeed())
		default:
			g.Act(ActJump)
		}
	case CmdJump:
		if g.Mode == Title || g.Mode == Over {
			g.Reset(newSeed())
		} else {
			g.Act(ActJump)
		}
	}
	return false
}

func draw(s tcell.Screen, cv *Canvas, g *Game) {
	sw, sh := s.Size()
	if sw < minCols || sh < minLines {
		s.Clear()
		text(s, 0, 0, fmt.Sprintf("Need %dx%d, have %dx%d", minCols, minLines, sw, sh), tcell.StyleDefault)
		if g.Mode == Playing {
			g.Paused = true
		}
		s.Show()
		return
	}
	frame.begin(s)
	s = &frame
	w, h := min(sw, maxCols), min(sh, maxLines)
	ox, oy := (sw-w)/2, (sh-h)/2
	hud := tcell.StyleDefault.Background(tcell.NewRGBColor(16, 22, 34)).Foreground(tcell.NewRGBColor(235, 235, 225))

	cv.Resize(w, (h-1)*2)
	cv.Draw(g)
	for y := 0; y < h-1; y++ {
		for x := 0; x < w; x++ {
			st := tcell.StyleDefault.
				Foreground(rgb(cv.Pix[2*y*w+x])).
				Background(rgb(cv.Pix[(2*y+1)*w+x]))
			s.SetContent(ox+x, oy+1+y, '▀', nil, st)
		}
	}

	bar := fmt.Sprintf(" %s  %dm  ● %d  grenades %d",
		strings.Repeat("♥", maxLives), g.Distance(), g.Coins, g.Grenades)
	if g.Shield {
		bar += "  SHIELD"
	}
	if g.Magnet > 0 {
		bar += fmt.Sprintf("  MAGNET %.0f", math.Ceil(g.Magnet))
	}
	bar += fmt.Sprintf("  score %d  best %d", g.Score(), g.Best)
	text(s, ox, oy, fmt.Sprintf("%-*.*s", w, w, bar), hud)
	for i := 0; i < maxLives; i++ { // red: lives left, grey: empty
		col := tcell.NewRGBColor(70, 78, 92)
		if i < g.Lives {
			col = tcell.NewRGBColor(255, 70, 70)
		}
		text(s, ox+1+i, oy, "♥", hud.Foreground(col))
	}
	if b := g.Boost(); b > 0 && !g.Paused {
		turboBar(s, ox+w/2, oy+1, hud, b)
	}
	if g.MsgFor > 0 && g.Mode != Over && !g.Paused {
		msg := "  " + g.Msg + "  "
		text(s, ox+(w-len(msg))/2, oy+2, msg, hud.Bold(true))
	}

	switch {
	case g.Mode == Title:
		titlePanel(s, ox+w/2, oy+2, hud, g.Time)
	case g.Paused:
		panel(s, ox+w/2, oy+h/3, hud, "PAUSED", "", "press p to continue")
	case g.Mode == Over:
		what := "SPLASH!"
		if g.R.Fate == Crashed {
			what = "BONK!"
		}
		if g.Snipped {
			what = "SNIP!"
		}
		best := fmt.Sprintf("best %d", g.Best)
		if g.Record {
			best = "new best!"
		}
		again := "space to run again   q to quit"
		if touch {
			again = "tap to run again"
		}
		litPanel(s, ox+w/2, oy+h/4, hud, g.Time, what, "GAME OVER", "",
			fmt.Sprintf("%dm  +  %d coins  =  %d", g.Distance(), g.Coins, g.Score()),
			best, "", again)
	}
	s.Show()
}

// turboBar shows how much of the turbo's extra speed is on, from 0 to 1.
func turboBar(s tcell.Screen, cx, y int, st tcell.Style, boost float64) {
	const label, cells = " TURBO ", 12
	x := cx - (len(label)+cells+1)/2
	text(s, x, y, label+strings.Repeat(" ", cells+1), st.Foreground(rgb(colGold)).Bold(true))
	for i := 0; i < cells; i++ {
		k := float64(i) / (cells - 1)
		col := colGold.mix(colRed, k)
		if float64(i) >= math.Round(boost*cells) {
			col = Color{44, 52, 70}
		}
		s.SetContent(x+len(label)+i, y, '■', nil, st.Foreground(rgb(col)))
	}
}

func rgb(c Color) tcell.Color {
	// Rounding to steps of 4 is invisible but means far fewer cells change
	// between frames, so less is sent to the terminal.
	q := func(v float64) int32 { return min(255, max(0, int32(v)&^3)) }
	return tcell.NewRGBColor(q(c.R), q(c.G), q(c.B))
}

func text(s tcell.Screen, x, y int, str string, st tcell.Style) {
	for _, r := range str {
		s.SetContent(x, y, r, nil, st)
		x++
	}
}

// panel draws centred lines in a box; litPanel adds the marquee lights.
func panel(s tcell.Screen, cx, y int, st tcell.Style, lines ...string) {
	drawPanel(s, cx, y, panelWidth(lines), st, lines)
}

func litPanel(s tcell.Screen, cx, y int, st tcell.Style, now float64, lines ...string) {
	w, h := panelWidth(lines), len(lines)+2
	// Widen until the chase pattern fits a whole number of times.
	for w%2 == 0 || len(perimeter(w, h))%chaseGap != 0 {
		w++
	}
	drawPanel(s, cx, y, w, st, lines)
	chaseLights(s, cx-w/2, y, w, h, st, now)
}

func panelWidth(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, len([]rune(l)))
	}
	return w + 4
}

func drawPanel(s tcell.Screen, cx, y, w int, st tcell.Style, lines []string) {
	for i := 0; i < len(lines)+2; i++ {
		text(s, cx-w/2, y+i, strings.Repeat(" ", w), st)
	}
	for i, l := range lines {
		text(s, cx-w/2+(w-len([]rune(l)))/2, y+1+i, l, st)
	}
}

// titlePanel lists the controls and obstacles in two aligned columns.
func titlePanel(s tcell.Screen, cx, y int, st tcell.Style, now float64) {
	const width, keyCol, textCol = 43, 6, 21
	gold := st.Foreground(tcell.NewRGBColor(255, 208, 72)).Bold(true)
	red := st.Foreground(tcell.NewRGBColor(255, 100, 90))
	grey := st.Foreground(tcell.NewRGBColor(165, 170, 185))

	type row struct {
		key, what string // a row without a key is centred
		style     tcell.Style
	}
	rows := []row{
		{"", "M A Z E   R U N N E R", gold},
		{},
		{"← →", "steer", gold},
		{"space", "jump", gold},
		{"↑ / ↓", "turbo / slow down", gold},
		{"F", "throw grenade", gold},
		{},
		{"red stripes", "jump over", red},
		{"grey walls", "go around", grey},
		{},
		{"", "press space to run", gold},
		{"", "P pause   R restart   Q quit", grey},
	}
	if touch {
		copy(rows[2:], []row{
			{"push ← →", "steer", gold},
			{"tap", "jump", gold},
			{"push ↑", "turbo, while held", gold},
			{"pull ↓", "slow, while held", gold},
		})
		rows[10].what = "tap to run"
		rows[11].what = "push further to go faster"
	}
	left := cx - width/2
	for i := 0; i < len(rows)+2; i++ {
		text(s, left, y+i, strings.Repeat(" ", width), st)
	}
	chaseLights(s, left, y, width, len(rows)+2, st, now)
	for i, r := range rows {
		if r.key == "" {
			text(s, left+(width-len(r.what))/2, y+1+i, r.what, r.style)
			continue
		}
		text(s, left+keyCol, y+1+i, r.key, r.style)
		text(s, left+textCol, y+1+i, r.what, st)
	}
}

const (
	chaseGap   = 4    // one bright bulb in every four
	chaseSpeed = 11.0 // bulbs per second
	chaseHue   = 0.15 // trips round the colour wheel per second
)

// chaseLights runs arcade marquee bulbs clockwise around the edge of a panel.
func chaseLights(s tcell.Screen, x, y, w, h int, st tcell.Style, now float64) {
	bulbs := perimeter(w, h)
	step := int(now * chaseSpeed)
	for i, b := range bulbs {
		behind := ((step-i)%chaseGap + chaseGap) % chaseGap // 0 is the bright one
		glow := [chaseGap]float64{1, 0.5, 0.25, 0.14}[behind]
		col := hue(float64(i)/float64(len(bulbs)) - now*chaseHue).mul(glow)
		if behind == 0 {
			col = col.mix(colWhite, 0.25)
		}
		s.SetContent(x+b[0], y+b[1], '●', nil, st.Foreground(rgb(col)))
	}
}

// perimeter lists bulb positions clockwise from the top left. Cells are twice
// as tall as they are wide, so bulbs use every other column but every row.
func perimeter(w, h int) (at [][2]int) {
	for x := 0; x < w; x += 2 {
		at = append(at, [2]int{x, 0})
	}
	for y := 1; y < h-1; y++ {
		at = append(at, [2]int{w - 1, y})
	}
	for x := w - 1; x >= 0; x -= 2 {
		at = append(at, [2]int{x, h - 1})
	}
	for y := h - 2; y > 0; y-- {
		at = append(at, [2]int{0, y})
	}
	return at
}

// hue returns a fully saturated colour from the wheel; whole turns repeat.
func hue(turn float64) Color {
	channel := func(shift float64) float64 {
		t := turn + shift
		t -= math.Floor(t)
		return 255 * math.Max(0, math.Min(1, math.Abs(t*6-3)-1))
	}
	return Color{channel(0), channel(2.0 / 3), channel(1.0 / 3)}
}
