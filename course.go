package main

import (
	"math"
	"math/rand"
)

// Lanes is the width of the course. Lane i is centred on world x = i.
const Lanes = 7

// Tile characters used in the segment maps below.
//
//	#  grass            =  wooden bridge      .  nothing (you fall)
//	n  low barrier: jump it                   W  tall wall: go around it
//	M  a barrier slides back and forth along this row: jump or dodge it
//	g  grenade pickup on grass
//	o  coin on grass    c  coin on a bridge   *  coin in mid-air over a gap
const (
	tileVoid   = '.'
	tileGrass  = '#'
	tilePlank  = '='
	tileHurdle = 'n'
	tileWall   = 'W'
)

const (
	hurdleHeight = 0.6
	wallHeight   = 1.9

	rollerHalfW = 0.8
	rollerHalfD = 0.35
)

// Segment is one hand-drawn stretch of course. Maps are drawn the way you see
// them in the game: the far end is the top line, and you run upwards.
type Segment struct {
	Name string
	Tier int // 0 = appears from the start, higher = appears later
	Map  []string
}

var segments = []Segment{
	{"first gap", 0, []string{
		"###o###",
		"...*...",
		"...*...",
		"###o###",
	}},
	{"wide bridge", 0, []string{
		"..===..",
		"..=c=..",
		"..===..",
		"..=c=..",
		"..===..",
		"..=c=..",
		"..===..",
	}},
	{"hurdles", 0, []string{
		"nnnnnnn",
		"#######",
		"###o###",
		"###o###",
		"###o###",
		"#######",
		"#######",
		"nnn#nnn",
	}},
	{"two doors", 0, []string{
		"W##WWWW",
		"#o#####",
		"##o####",
		"###o###",
		"####o##",
		"#####o#",
		"WWWW##W",
	}},
	{"twin bridges", 0, []string{
		".==.==.",
		".=c.==.",
		".==.==.",
		".=c.==.",
		".==.==.",
		".=c.==.",
	}},
	{"vault", 0, []string{ // only a grenade gets you in
		"###Woo#",
		"###WooW",
		"###WooW",
		"###WWWW",
		"#######",
		"#######",
		"#######",
		"#######",
		"#######",
		"#####g#",
	}},
	{"broken bridge", 1, []string{
		"..===..",
		"..===..",
		"..=c=..",
		"...*...",
		"...*...",
		"..=c=..",
		"..===..",
		"..===..",
	}},
	{"plank", 1, []string{
		".=.....",
		".c.....",
		".=.....",
		".c.....",
		".=.....",
		".c.....",
		".=.....",
	}},
	{"sweeper", 1, []string{
		"MMMMMMM",
		"#######",
		"###o###",
		"#o###o#",
		"###o###",
		"#######",
		"MMMMMMM",
	}},
	{"dead end", 1, []string{
		"##...##",
		"##...##",
		"WW...=o",
		"##...=o",
		"##...=o",
		"##...==",
		"##...==",
		"#######",
	}},
	{"hedge maze", 1, []string{
		"WWWW#WW",
		"#######",
		"####o##",
		"###o###",
		"##o####",
		"#######",
		"W#WWWWW",
		"#######",
		"##o####",
		"###o###",
		"####o##",
		"#######",
		"WWWW#WW",
	}},
	{"stepping stones", 2, []string{
		"..###..",
		"..#o#..",
		".......",
		".......",
		"####...",
		"#oo#...",
		"#oo#...",
		"####...",
		".......",
		".......",
		"..###..",
		"..#o#..",
		"..###..",
	}},
	{"zigzag", 2, []string{
		"...==..",
		"...=c..",
		"...==..",
		"...==..",
		"..===..",
		"..==...",
		"..c=...",
		"..==...",
		"..==...",
		"..===..",
		"...==..",
		"...=c..",
		"...==..",
	}},
	{"barrier bridge", 2, []string{
		"..===..",
		"..===..",
		"..nnn..",
		"..===..",
		"..=c=..",
		"..=c=..",
		"..===..",
		"..===..",
		"..nnn..",
		"..===..",
		"..===..",
	}},
	{"long jump", 3, []string{
		"#######",
		"...*...",
		"...*...",
		"...*...",
		"#######",
	}},
	{"fork", 3, []string{
		"==...==",
		"==...==",
		"......=",
		"......=",
		"nn...=c",
		"==...=c",
		"==...=c",
		"==...==",
		"==...==",
	}},
	{"leap of faith", 3, []string{
		"..#o#..",
		"..###..",
		".......",
		".......",
		"..#n#..",
		"..###..",
		"..#o#..",
		"..###..",
		".......",
		".......",
		"..#o#..",
	}},
	{"gauntlet", 3, []string{
		"MMMMMMM",
		"#######",
		"#######",
		"#o###o#",
		"#######",
		"WW###WW",
		"#######",
		"#######",
		"###o###",
		"#######",
		"MMMMMMM",
	}},
}

const (
	coinNone = iota
	coinLow
	coinHigh
)

type Row struct {
	Tile   [Lanes]byte
	Coin   [Lanes]byte
	Item   [Lanes]byte
	Roller bool
	Crab   int8 // a crab will jump out here: -1 from the left, 1 from the right
}

// Course is the endless track; rows are appended as the runner approaches.
type Course struct {
	Rows []Row
	Pads []int // first row of each open run-up; these are the checkpoints
	rng  *rand.Rand
	last int
}

func NewCourse(seed int64) *Course {
	c := &Course{rng: rand.New(rand.NewSource(seed)), last: -1}
	c.addPad(14)
	c.Rows[9].Item[Lanes/2] = itemGrenade // one to start with
	return c
}

// Extend makes sure the course exists up to row z.
func (c *Course) Extend(z int) {
	for len(c.Rows) <= z {
		start := float64(len(c.Rows))
		tier := int(start / 120)
		i := c.rng.Intn(len(segments))
		if segments[i].Tier > tier || i == c.last {
			continue
		}
		c.last = i
		c.addSegment(segments[i], c.rng.Intn(2) == 0)
		row, n := len(c.Rows), padFor(fullSpeed(start))
		c.addPad(n)
		c.addItem(row, n)
		c.addCrab(row, n)
	}
}

// padFor is the open run-up between segments: long enough, at a given speed,
// to get from one edge of the course to the other.
func padFor(speed float64) int { return int(math.Ceil(speed*0.75)) + 1 }

func (c *Course) addPad(n int) {
	c.Pads = append(c.Pads, len(c.Rows))
	for i := 0; i < n; i++ {
		c.Rows = append(c.Rows, parseRow("#######", false))
	}
}

// Checkpoint returns the start of the last run-up at or before row z.
func (c *Course) Checkpoint(z float64) float64 {
	at := 0
	for _, p := range c.Pads {
		if float64(p) <= z {
			at = p
		}
	}
	return float64(at)
}

func (c *Course) addSegment(s Segment, mirror bool) {
	for i := len(s.Map) - 1; i >= 0; i-- {
		c.Rows = append(c.Rows, parseRow(s.Map[i], mirror))
	}
}

func parseRow(line string, mirror bool) Row {
	var r Row
	for i := 0; i < Lanes; i++ {
		ch := line[i]
		if mirror {
			ch = line[Lanes-1-i]
		}
		switch ch {
		case 'o':
			r.Tile[i], r.Coin[i] = tileGrass, coinLow
		case 'c':
			r.Tile[i], r.Coin[i] = tilePlank, coinLow
		case 'g':
			r.Tile[i], r.Item[i] = tileGrass, itemGrenade
		case '*':
			r.Tile[i], r.Coin[i] = tileVoid, coinHigh
		case 'M':
			r.Tile[i], r.Roller = tileGrass, true
		default:
			r.Tile[i] = ch
		}
	}
	return r
}

func (c *Course) TileAt(lane, row int) byte {
	if lane < 0 || lane >= Lanes || row >= len(c.Rows) {
		return tileVoid
	}
	if row < 0 {
		return tileGrass
	}
	return c.Rows[row].Tile[lane]
}

// tileTop returns the height of a tile's top surface; ok is false for gaps.
func tileTop(t byte) (h float64, ok bool) {
	switch t {
	case tileVoid:
		return 0, false
	case tileHurdle:
		return hurdleHeight, true
	case tileWall:
		return wallHeight, true
	}
	return 0, true
}

// rollerX is where the sliding barrier on a row is at time t.
func rollerX(row int, t float64) float64 {
	return 3 + 2.2*math.Sin(t*1.8+float64(row)*1.3)
}
