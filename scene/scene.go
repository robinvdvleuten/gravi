// Package scene describes a marble run as simple 3D shapes: hexagonal blocks
// for tiles, height stacks and transparent level cells, and boxes for the base
// plates, rails and marble paths. The gltf and iso packages draw these shapes.
//
// Coordinates are in meters: x to the right along the board, y up, and z
// toward the front of the board (down in gravi's pictures).
package scene

import (
	"fmt"
	"math"
	"sort"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/check"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// Dimensions in meters.
var (
	Unit = 0.005 // height unit: a small height tile (5 mm)
	// shortcut: hex size derived from a base plate of about 26 cm for 6 columns,
	// not measured; replace once a tile is measured.
	Flat = 0.047 // distance between the flat sides of a tile
)

// Side is the side (and circumradius) of a tile.
func Side() float64 { return Flat / math.Sqrt(3) }

// Kind is what a shape shows.
type Kind int

const (
	Ground Kind = iota // all base plates (a box)
	Tile               // a tile (a block)
	Height             // a height stack (a block)
	Level              // a cell of a transparent level (a block)
	Rail               // a rail or wall (a box)
	Path               // a step of a marble path (a box)
)

// Shape is a hexagonal block (Tile, Height, Level) or a box (Ground, Rail, Path).
type Shape struct {
	Name string
	Kind Kind
	// ID is the tile ID for blocks, the index in run.Rails for rails and the
	// marble number for paths.
	ID    int
	Color string         // marble color of a path
	Elem  *notation.Tile // the tile of a block

	// a block stands on cell X, Y from Bottom to Top (in height units) with
	// the given circumradius (in meters)
	X, Y        int
	Bottom, Top float64
	Radius      float64

	// a box runs from A to B; Thick is its vertical size, Width its horizontal one
	A, B         [3]float64
	Thick, Width float64
}

// Center returns the position of board cell (x, y) as scene x and z.
func Center(x, y int) (float64, float64) {
	cz := Flat * float64(y)
	if perl.Mod(x, 2) == 0 {
		cz += Flat / 2 // even columns sit half a tile lower, like gravi's pictures
	}
	return 1.5 * Side() * float64(x), cz
}

// Build returns the shapes of run. With a simulation (already run) the marble
// paths are included.
func Build(run *notation.Run, s *sim.Sim) []Shape {
	side := Side()
	var out []Shape
	block := func(nm string, k Kind, t *notation.Tile, x, y int, bottom, top, size float64) {
		out = append(out, Shape{Name: nm, Kind: k, ID: t.ID, Elem: t, X: x, Y: y,
			Bottom: bottom, Top: top, Radius: side * size})
	}

	// ground: one slab under all base plates
	x0, z0 := Center(1, 1)
	cols, rows := run.Board()
	x1, _ := Center(cols, 1)
	_, z1 := Center(1, rows) // the odd columns fit on the plates, the even ones stick out
	zc := (z0 + z1) / 2
	out = append(out, Shape{Name: "base plates", Kind: Ground,
		A: [3]float64{x0 - side, -Unit / 2, zc}, B: [3]float64{x1 + side, -Unit / 2, zc},
		Thick: Unit, Width: z1 - z0 + Flat})

	byID := map[int]notation.Tile{}
	for i, t := range run.Tiles {
		byID[t.ID] = t
		tp := &run.Tiles[i]
		pos := hexgrid.Num2Pos(t.X, t.Y, false, false)
		z := float64(t.Z)
		switch {
		case t.Elem == "^" || t.Elem == "=":
			radius := 2
			if t.Elem == "=" {
				radius = 1
			}
			var cells [][2]int
			for p := range hexgrid.Footprint(t.X, t.Y, radius) {
				cells = append(cells, p)
			}
			// map order is random; sort so the same run always gives the same shapes
			sort.Slice(cells, func(i, j int) bool {
				return cells[i][0] < cells[j][0] || cells[i][0] == cells[j][0] && cells[i][1] < cells[j][1]
			})
			for _, p := range cells {
				block(fmt.Sprintf("level %d at %s", t.Level, hexgrid.Num2Pos(p[0], p[1], false, false)),
					Level, tp, p[0], p[1], z-1, z, 1)
			}
		case notation.IsHeight(t.Elem):
			block(fmt.Sprintf("%s %s z%d", pos, catalog.Label(t.Elem), t.Z), Height, tp, t.X, t.Y, z-notation.HeightOf(t.Elem), z, 0.95)
		default:
			block(fmt.Sprintf("%s %s z%d", pos, catalog.Label(t.Elem), t.Z), Tile, tp, t.X, t.Y, z, z+check.TileHeight, 0.9)
		}
	}

	// shortcut: every rail is a straight bar between the tile centers, curved
	// rails and walls included.
	for i, r := range run.Rails {
		if !r.To.Def {
			continue
		}
		t1, ok1 := byID[r.From]
		t2, ok2 := byID[perl.Int(r.To.S)]
		if !ok1 || !ok2 {
			continue
		}
		h1, h2 := notation.RailEnds(t1, t2, r)
		ax, az := Center(t1.X, t1.Y)
		bx, bz := Center(t2.X, t2.Y)
		// lowered by half its thickness: the top of the bar is the track
		out = append(out, Shape{Name: fmt.Sprintf("%s from %s to %s", catalog.Label(r.Elem),
			hexgrid.Num2Pos(t1.X, t1.Y, false, false), hexgrid.Num2Pos(t2.X, t2.Y, false, false)),
			Kind: Rail, ID: i,
			A:     [3]float64{ax, (h1 + check.TileHeight - 0.5) * Unit, az},
			B:     [3]float64{bx, (h2 + check.TileHeight - 0.5) * Unit, bz},
			Thick: Unit, Width: 0.15 * Flat})
	}

	if s != nil {
		for id, path := range s.Paths {
			if len(path) < 2 {
				continue
			}
			color := "silver"
			for _, m := range s.Initial {
				if m.ID == id {
					color = catalog.Colors[m.Color]
				}
			}
			lift := check.TileHeight + check.MarbleHeight/2
			for i := 1; i < len(path); i++ {
				p, q := path[i-1], path[i]
				ax, az := Center(p.X, p.Y)
				bx, bz := Center(q.X, q.Y)
				out = append(out, Shape{Name: fmt.Sprintf("marble %d (%s) step %d", id, color, i),
					Kind: Path, ID: id, Color: color,
					A:     [3]float64{ax, (p.Z + lift) * Unit, az},
					B:     [3]float64{bx, (q.Z + lift) * Unit, bz},
					Thick: Unit / 2, Width: Unit / 2})
			}
		}
	}
	return out
}
