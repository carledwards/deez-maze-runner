# Maze Runner

A terminal runner: sprint along a floating course, seen from a drone behind you.
Cross bridges, jump gaps, dodge walls, grab coins. It starts gently and
speeds up as you go.

**[Play it in your browser](https://carledwards.github.io/funz-stuff-maze-runner/)**, or in a terminal as below.

![Title screen](docs/screenshots/title.png)

| | |
|---|---|
| ![Jumping a broken bridge](docs/screenshots/bridge.png) | ![Blowing open the vault](docs/screenshots/grenade.png) |
| ![Choosing a side at a fork](docs/screenshots/fork.png) | ![Game over](docs/screenshots/game-over.png) |

## Play

Needs Go 1.22 or later.

    go run .            # random course
    go run . -seed 42   # the same course every run

| Key | |
|---|---|
| left / right (or a/d, h/l) | tap to change lane, hold to keep moving |
| space | jump |
| up (or w, k) | hold for turbo; a bar shows how much is on |
| down (or s, j) | hold to slow down |
| F | throw a grenade |
| p, r, q | pause, restart, quit |

You start with three lives and can hold five. You gain one at 200m, 400m and
600m, as the speed climbs, and from heart pickups after 200m. You restart from the last checkpoint when you lose one.

Now and then a crab leaps out of the water and scuttles towards your lane. It can
only move sideways: jump it, dodge it or blow it up.

Pickups:

- **Grenade** (dark, on a gold pad): carry up to three. A throw homes in on the
  first wall in your lane, or else the first barrier, and clears the tiles around it.
- **Shield** (blue): survives one crash, but not a fall.
- **Heart** (red): one extra life.
- **Magnet** (pink): pulls in nearby coins for eight seconds.

Holding a direction is smooth in terminals with the kitty keyboard protocol
(Ghostty, cmux, kitty, WezTerm with it enabled, recent iTerm2). Elsewhere it
falls back to your system's key repeat.

Red stripes can be jumped. Grey walls must be dodged. Needs a true-colour
terminal of at least 50x16; 80x24 or larger is better.

## Adding obstacles

Draw a new map in `segments` in `course.go` (legend at the top of the file).
`go test` searches for a route through every segment, from every lane, at every
speed, and fails if one is impossible.

Speed and jump feel are the constants at the top of `runner.go`.

## Browser version

The same game compiled to WebAssembly, drawn on a canvas instead of a terminal.
On a phone, push the stick left or right to steer (further is faster; a flick is one lane). Tap,
or press the jump button, to jump. The ⇄ button swaps the controls' sides. Push up and hold for turbo, or pull down and
hold to slow down; coming back to where you started, or lifting, returns to normal.

    make        # build it and serve it at http://localhost:8765

`start_web.go` and `screen_web.go` stand in for the terminal, and `web/` is the
page. Every push to `main` is tested and published to GitHub Pages.

## License

MIT — see [LICENSE](LICENSE).
