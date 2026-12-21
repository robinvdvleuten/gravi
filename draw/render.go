package draw

import (
	"io"
	"regexp"
	"strconv"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/instructions"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// Options control rendering.
type Options struct {
	Motion   bool // animate the marbles
	Fill     bool // write coordinates on all empty board positions
	Relative bool // coordinates relative to base plates
}

// File is a rendered SVG picture. Level is the level drawn up to, or -1 for
// the complete run.
type File struct {
	Level int
	SVG   string
}

// renderer implements instructions.Drawer.
type renderer struct {
	c      *Canvas
	run    *notation.Run
	s      *sim.Sim
	motion bool
	fill   bool
	files  []File
}

// Render draws a run like gravi does when it writes SVG files: one picture
// per finished level and a final one with all levels and the marbles.
func Render(run *notation.Run, opts Options) ([]File, error) {
	c := CanvasFor(run, opts.Relative)
	// gravi reuses its marble counter from do_run for the ids of drawn marbles
	if len(run.Marbles) > 0 {
		c.marbleID = strconv.Itoa(len(run.Marbles))
	}
	s := sim.New(run)
	if opts.Motion {
		s.Run()
	}
	r := &renderer{c: c, run: run, s: s, motion: opts.Motion, fill: opts.Fill}
	err := instructions.Write(io.Discard, run, instructions.Options{Relative: opts.Relative, Draw: r})
	return r.files, err
}

// CanvasFor creates a canvas sized for the base plates of run, as gravi
// sizes its pictures.
func CanvasFor(run *notation.Run, relative bool) *Canvas {
	bx := float64((run.SizeX + 5) / 6)
	by := float64((run.SizeY + 4) / 5)
	pw, ph := 800.0, by/(bx+0.2)*800.0
	if ph > 600 {
		pw *= 600 / ph
		ph = 600
	}
	c := NewCanvas(pw, ph)
	c.Relative = relative || run.SizeX > 35 || run.SizeY > 35
	return c
}

// BoardExcl converts excluded base plates to the form Canvas.Board takes.
func BoardExcl(excl []notation.Exclude) [][2]int {
	var e [][2]int
	for _, x := range excl {
		e = append(e, [2]int{x.X, x.Y})
	}
	return e
}

func (r *renderer) Board(by, bx int, excl []notation.Exclude, name string) {
	r.c.Board(by, bx, r.fill, BoardExcl(excl), name)
}

func (r *renderer) Tile(sym string, x, y, z int, orient, detail catalog.Val) {
	r.c.Tile(sym, x, y, z, orient, detail)
}

func (r *renderer) Rail(sym string, x1, y1, x2, y2, dir int, detail catalog.Val) {
	r.c.Rail(sym, x1, y1, x2, y2, dir, detail)
}

func (r *renderer) LevelDone(level int) {
	if level >= 0 {
		if !r.motion {
			r.initBalls(level)
		}
	} else {
		r.balls()
	}
	r.files = append(r.files, File{Level: level, SVG: r.c.Doc.XML()})
}

// initBalls draws the marbles of one level at their start positions (gravi's display_init_balls).
func (r *renderer) initBalls(level int) {
	tiles := r.s.Tiles()
	mult := map[string]int{}
	for _, m := range r.run.Marbles {
		t := tiles[strconv.Itoa(m.Tile)]
		if t == nil || t.Level != level {
			continue
		}
		key := t.Sym + ":" + strconv.Itoa(m.Dir)
		mult[key]++
		off := float64(mult[key]) * catalog.Offsets[t.Sym]
		r.c.putMarble(float64(t.X), float64(t.Y), 0, off, strconv.Itoa(m.Dir), m.Color, 0, -1)
	}
}

var reBall = regexp.MustCompile(`^(\d+)o(.)(.)`)

// balls draws moving marbles with their animation and the marbles that did
// not move (gravi's display_balls).
func (r *renderer) balls() {
	moved := map[int]bool{}
	for i, p := range r.s.Paths {
		if len(p) < 2 {
			continue
		}
		moved[i] = true
		begin, dur, paths := r.c.generatePath(p)
		mult := 1.0
		if p[0].Sym == "M" {
			mult = 2
		}
		color := ""
		if i < len(r.run.Marbles) {
			color = r.run.Marbles[i].Color
		}
		r.c.putBalls(p[0].X, p[0].Y, mult*catalog.Offsets[p[0].Sym], i, dirVal(p[0].Dir), color, begin, dur, paths)
	}
	for _, t := range r.s.TilesWithBalls() {
		mult := map[string]int{}
		for _, part := range splitBalls(t.Balls) {
			m := reBall.FindStringSubmatch(part)
			if m == nil {
				continue
			}
			id, _ := strconv.Atoi(m[1])
			if id < len(r.s.Paths) && len(r.s.Paths[id]) > 0 {
				continue
			}
			mult[m[2]]++
			r.c.putBalls(t.X, t.Y, float64(mult[m[2]])*catalog.Offsets[t.Sym], id, m[2], m[3], nil, nil, nil)
		}
	}
}

func splitBalls(s string) []string {
	var out []string
	cur := ""
	for _, ch := range s {
		if ch == ':' {
			if cur != "" {
				out = append(out, cur)
			}
			cur = ""
			continue
		}
		cur += string(ch)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
