package main

import "testing"

// On a phone the head is under two pixels wide. It must not shrink to one just
// because of where the runner stands.
func TestHeadKeepsItsWidthOnSmallScreens(t *testing.T) {
	for w := 50; w <= 62; w++ {
		g := NewGame(1)
		g.Reset(1)
		flat(g)
		cv := &Canvas{}
		cv.Resize(w, 86)
		for x := 0.0; x <= Lanes-1; x += 0.05 {
			for _, y := range []float64{0, 0.8, jumpHeight} {
				g.R.X, g.R.Y, g.R.Grounded = x, y, y == 0
				cv.Draw(g)
				widest := 0
				for py := 0; py < cv.H; py++ {
					n := 0
					for _, c := range cv.Pix[py*w : (py+1)*w] {
						if isHair(c) {
							n++
						}
					}
					widest = max(widest, n)
				}
				if widest != 2 {
					t.Fatalf("%d columns, x %.2f, y %.1f: head is %d wide, want 2", w, x, y, widest)
				}
			}
		}
	}
}

// isHair matches the hair colour under any of the shades a box face can have.
func isHair(c Color) bool {
	for _, k := range []float64{0.65, 0.82, 1} {
		h := colHair.mul(k)
		if max(c.R-h.R, h.R-c.R)+max(c.G-h.G, h.G-c.G)+max(c.B-h.B, h.B-c.B) < 1 {
			return true
		}
	}
	return false
}
