// Package iso draws a marble run in SVG as seen from the front, above and a
// little to the side, like the pictures in a building booklet.
//
// It draws the shapes of the scene package: the base plates with their
// positions, height tiles one by one, tiles with gravi's top view drawing on
// them, transparent levels, rails and marble paths. The projection is
// orthographic and shapes are painted back to front.
package iso

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/scene"
)

// Style says how a shape is drawn.
type Style int

const (
	Hidden Style = iota
	Faded
	Shown
)

// Width is the width of a picture in pixels.
const Width = 800.0

const (
	azimuth   = 25 * math.Pi / 180 // the board turned this much, its left side to the front
	elevation = 40 * math.Pi / 180 // the eye this much above the board
	margin    = 24.0
)

var light = unit([3]float64{-0.4, 1, 0.6})

func unit(v [3]float64) [3]float64 {
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// depth is how far toward the eye a horizontal position lies.
func depth(x, z float64) float64 { return -x*math.Sin(azimuth) + z*math.Cos(azimuth) }

// facing tells whether a surface with normal n faces the eye.
func facing(n [3]float64) bool {
	return depth(n[0], n[2])*math.Cos(elevation)+n[1]*math.Sin(elevation) > 1e-9
}

// picture maps scene points (meters) to pixels.
type picture struct {
	scale, tx, ty float64
	doc           *draw.Canvas
}

func project(p [3]float64) (float64, float64) {
	sx := p[0]*math.Cos(azimuth) + p[2]*math.Sin(azimuth)
	sy := depth(p[0], p[2])*math.Sin(elevation) - p[1]*math.Cos(elevation)
	return sx, sy
}

func (pc *picture) pt(p [3]float64) (float64, float64) {
	sx, sy := project(p)
	return sx*pc.scale + pc.tx, sy*pc.scale + pc.ty
}

func (pc *picture) points(ps [][3]float64) string {
	var b strings.Builder
	for i, p := range ps {
		x, y := pc.pt(p)
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.1f,%.1f", x, y)
	}
	return b.String()
}

// shade darkens a color for a surface with normal n.
func shade(color string, n [3]float64) string {
	v, err := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 32)
	if err != nil {
		return color
	}
	f := 0.6 + 0.4*math.Max(0, n[0]*light[0]+n[1]*light[1]+n[2]*light[2])
	c := func(shift uint) uint64 { return uint64(math.Round(float64(v>>shift&0xff) * f)) }
	return fmt.Sprintf("#%02x%02x%02x", c(16), c(8), c(0))
}

// face is a polygon of a shape.
type face struct {
	pts    [][3]float64
	normal [3]float64
}

// hexagon returns the corners of a block's top or bottom at height y.
func hexagon(cx, cz, r, y float64) [][3]float64 {
	var ps [][3]float64
	for k := 0; k < 6; k++ {
		a := float64(k) * math.Pi / 3
		ps = append(ps, [3]float64{cx + r*math.Cos(a), y, cz + r*math.Sin(a)})
	}
	return ps
}

// blockFaces returns the visible faces of a block; skip tells which sides
// (0..5) to leave out.
func blockFaces(cx, cz, r, bottom, top float64, skip func(k int) bool) []face {
	lo, hi := hexagon(cx, cz, r, bottom), hexagon(cx, cz, r, top)
	var fs []face
	for k := 0; k < 6; k++ {
		a := (float64(k) + 0.5) * math.Pi / 3
		n := [3]float64{math.Cos(a), 0, math.Sin(a)}
		if !facing(n) || skip != nil && skip(k) {
			continue
		}
		j := (k + 1) % 6
		fs = append(fs, face{[][3]float64{lo[k], lo[j], hi[j], hi[k]}, n})
	}
	return append(fs, face{hi, [3]float64{0, 1, 0}})
}

// boxFaces returns the visible faces of a box from a to b.
func boxFaces(a, b [3]float64, thick, width float64) []face {
	if a == b {
		return nil // a marble that stays on a tile
	}
	u := unit([3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]})
	w := [3]float64{1, 0, 0} // for a vertical box, such as a marble falling down
	if math.Abs(u[0])+math.Abs(u[2]) > 1e-9 {
		w = unit([3]float64{-u[2], 0, u[0]})
	}
	v := cross(w, u)
	if v[1] < 0 {
		v = [3]float64{-v[0], -v[1], -v[2]}
	}
	corner := func(end [3]float64, sv, sw float64) [3]float64 {
		var p [3]float64
		for i := range p {
			p[i] = end[i] + sv*thick/2*v[i] + sw*width/2*w[i]
		}
		return p
	}
	var fs []face
	add := func(n [3]float64, ps ...[3]float64) {
		if facing(n) {
			fs = append(fs, face{ps, n})
		}
	}
	neg := func(x [3]float64) [3]float64 { return [3]float64{-x[0], -x[1], -x[2]} }
	add(v, corner(a, 1, -1), corner(b, 1, -1), corner(b, 1, 1), corner(a, 1, 1))
	add(neg(v), corner(a, -1, -1), corner(a, -1, 1), corner(b, -1, 1), corner(b, -1, -1))
	add(w, corner(a, -1, 1), corner(a, 1, 1), corner(b, 1, 1), corner(b, -1, 1))
	add(neg(w), corner(a, -1, -1), corner(b, -1, -1), corner(b, 1, -1), corner(a, 1, -1))
	add(u, corner(b, -1, -1), corner(b, -1, 1), corner(b, 1, 1), corner(b, 1, -1))
	add(neg(u), corner(a, -1, -1), corner(a, 1, -1), corner(a, 1, 1), corner(a, -1, 1))
	return fs
}

var colors = map[scene.Kind]string{
	scene.Ground: "#dfe4d6", scene.Tile: "#f4f4f4", scene.Height: "#8d929c",
	scene.Level: "#a8d4f5", scene.Rail: "#3d6fcc",
}

var marbleColors = map[string]string{
	"red": "#d81b1b", "green": "#1aa633", "blue": "#1a4de6", "silver": "#b0b0bc", "gold": "#e6b31a",
}

// item is one shape (or one height tile of a stack) ready to paint.
type item struct {
	depth, bottom float64
	shape         *scene.Shape
	faces         []face
	color         string
	top           float64 // top height of a tile block, for its drawing
}

// Render draws the shapes of run; style says which are drawn and how. The
// picture is framed on all shapes, hidden ones too, so pictures of the same
// run line up.
func Render(run *notation.Run, shapes []scene.Shape, style func(scene.Shape) Style) string {
	u := scene.Unit

	// frame
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	grow := func(p [3]float64) {
		x, y := project(p)
		minX, maxX = math.Min(minX, x), math.Max(maxX, x)
		minY, maxY = math.Min(minY, y), math.Max(maxY, y)
	}
	for _, s := range shapes {
		switch s.Kind {
		case scene.Ground, scene.Rail, scene.Path:
			for _, f := range boxFaces(s.A, s.B, s.Thick, s.Width) {
				for _, p := range f.pts {
					grow(p)
				}
			}
		default:
			cx, cz := scene.Center(s.X, s.Y)
			for _, p := range hexagon(cx, cz, s.Radius, s.Top*u) {
				grow(p)
				grow([3]float64{p[0], s.Bottom * u, p[2]})
			}
		}
	}
	// room for the position labels
	for x := 0; x <= run.SizeX; x++ {
		cx, cz := scene.Center(x, 0)
		grow([3]float64{cx, 0, cz})
	}
	for y := 0; y <= run.SizeY; y++ {
		cx, cz := scene.Center(0, y)
		grow([3]float64{cx, 0, cz})
	}
	scale := (Width - 2*margin) / (maxX - minX)
	height := (maxY-minY)*scale + 2*margin
	c := draw.NewCanvas(Width, math.Ceil(height))
	pc := &picture{scale: scale, tx: margin - minX*scale, ty: margin - minY*scale, doc: c}
	root := c.Doc.Root
	// the canvas draws tiles on its own grid; size it like the picture
	c.SetSize(math.Round(scene.Flat * scale))

	// items, back to front
	var items []item
	for i := range shapes {
		s := &shapes[i]
		st := style(*s)
		if st == Hidden {
			continue
		}
		switch s.Kind {
		case scene.Ground:
			items = append(items, item{depth: math.Inf(-1), shape: s, faces: boxFaces(s.A, s.B, s.Thick, s.Width), color: colors[s.Kind]})
		case scene.Rail, scene.Path:
			color := colors[s.Kind]
			if s.Kind == scene.Path {
				if color = marbleColors[s.Color]; color == "" {
					color = marbleColors["silver"]
				}
			}
			items = append(items, item{depth: depth((s.A[0]+s.B[0])/2, (s.A[2]+s.B[2])/2), bottom: math.Min(s.A[1], s.B[1]),
				shape: s, faces: boxFaces(s.A, s.B, s.Thick, s.Width), color: color})
		default:
			cx, cz := scene.Center(s.X, s.Y)
			d := depth(cx, cz)
			switch {
			case s.Kind == scene.Level:
				items = append(items, item{depth: d, bottom: s.Bottom * u, shape: s, color: colors[s.Kind],
					faces: blockFaces(cx, cz, s.Radius, s.Bottom*u, s.Top*u, levelInside(shapes, s))})
			case s.Kind == scene.Height:
				// one block per height tile, so they can be counted
				color := colors[s.Kind]
				step := 2.0
				if s.Elem != nil && notation.HeightOf(s.Elem.Elem) == 1 {
					color, step = "#4f535c", 1
				}
				for b := s.Bottom; b < s.Top-1e-9; b += step {
					items = append(items, item{depth: d, bottom: b * u, shape: s, color: color,
						faces: blockFaces(cx, cz, s.Radius, b*u, math.Min(b+step, s.Top)*u, nil)})
				}
			default:
				items = append(items, item{depth: d, bottom: s.Bottom * u, shape: s, color: colors[s.Kind], top: s.Top * u,
					faces: blockFaces(cx, cz, s.Radius, s.Bottom*u, s.Top*u, nil)})
			}
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].depth != items[j].depth {
			return items[i].depth < items[j].depth
		}
		return items[i].bottom < items[j].bottom
	})

	for _, it := range items {
		g := root
		if style(*it.shape) == Faded {
			g = root.Add("g", draw.Attrs{"opacity": "0.3"})
		}
		for _, f := range it.faces {
			a := draw.Attrs{"points": pc.points(f.pts), "fill": shade(it.color, f.normal),
				"stroke": "#333", "stroke-width": "0.6", "stroke-linejoin": "round"}
			if it.shape.Kind == scene.Level {
				a["fill-opacity"] = "0.45"
				a["stroke"] = "#6aa9d8"
			}
			g.Add("polygon", a)
		}
		if it.shape.Kind == scene.Tile && it.shape.Elem != nil {
			pc.tileDrawing(g, it.shape.Elem, it.top)
		}
		if it.shape.Kind == scene.Ground {
			pc.cells(run)
		}
	}
	pc.labels(run) // last, so tiles at the back do not hide them
	return c.Doc.XML()
}

// levelInside returns which sides of a level cell touch another cell of the
// same level; those are inside the plate and not drawn.
func levelInside(shapes []scene.Shape, s *scene.Shape) func(k int) bool {
	cells := map[[2]int]bool{}
	for _, o := range shapes {
		if o.Kind == scene.Level && o.ID == s.ID {
			cells[[2]int{o.X, o.Y}] = true
		}
	}
	cx, cz := scene.Center(s.X, s.Y)
	return func(k int) bool {
		a := (float64(k) + 0.5) * math.Pi / 3
		nx, nz := cx+scene.Flat*math.Cos(a), cz+scene.Flat*math.Sin(a)
		for dir := 0; dir < 6; dir++ {
			x, y := hexgrid.ToPosition(s.X, s.Y, dir, 1)
			ox, oz := scene.Center(x, y)
			if math.Abs(ox-nx) < 1e-6 && math.Abs(oz-nz) < 1e-6 {
				return cells[[2]int{x, y}]
			}
		}
		return false
	}
}

// cells draws the positions on the base plates.
func (pc *picture) cells(run *notation.Run) {
	g := pc.doc.Doc.Root.Add("g", draw.Attrs{"fill": "none", "stroke": "#b7bdaa", "stroke-width": "0.6"})
	r := scene.Side() * 0.93
	for x := 1; x <= run.SizeX; x++ {
		for y := 1; y <= run.SizeY; y++ {
			cx, cz := scene.Center(x, y)
			g.Add("polygon", draw.Attrs{"points": pc.points(hexagon(cx, cz, r, 0))})
		}
	}
}

// labels writes the column and row labels of the positions.
func (pc *picture) labels(run *notation.Run) {
	t := pc.doc.Doc.Root.Add("g", draw.Attrs{"font-family": "Arial, sans-serif", "font-size": "11", "fill": "#555", "text-anchor": "middle"})
	label := func(x, y int, s string) {
		cx, cz := scene.Center(x, y)
		px, py := pc.pt([3]float64{cx, 0, cz})
		t.Add("text", draw.Attrs{"x": fmt.Sprintf("%.1f", px), "y": fmt.Sprintf("%.1f", py+4)}).CData(s)
	}
	for x := 1; x <= run.SizeX; x++ {
		label(x, 0, hexgrid.Chr(x))
	}
	for y := 1; y <= run.SizeY; y++ {
		label(0, y, hexgrid.Chr(y))
	}
}

// tileDrawing puts gravi's top view drawing of tile t on top of its block at
// height top: the canvas draws it on its own grid, and an affine transform
// lays that grid onto the projected board plane at that height.
func (pc *picture) tileDrawing(g *draw.Element, t *notation.Tile, top float64) {
	c := pc.doc
	root := c.Doc.Root
	n0 := len(root.Children)
	c.Tile(t.Elem, t.X, t.Y, t.Z, t.Orient, t.Detail)
	drawn := append([]*draw.Element(nil), root.Children[n0:]...)
	root.Children = root.Children[:n0]

	// canvas pixel (px, py) = k*(scene x, z) + (ox, oy), see draw.Canvas.centerPos
	size := math.Round(scene.Flat * pc.scale)
	k := size / scene.Flat
	ox, oy := size-0.75*size/math.Sqrt(3), size/2
	ca, sa := math.Cos(azimuth), math.Sin(azimuth)
	se, ce := math.Sin(elevation), math.Cos(elevation)
	a := pc.scale * ca / k
	cc := pc.scale * sa / k
	b := -pc.scale * sa * se / k
	d := pc.scale * ca * se / k
	e := -a*ox - cc*oy + pc.tx
	f := -b*ox - d*oy - pc.scale*top*ce + pc.ty
	tg := &draw.Element{Name: "g", Attrs: draw.Attrs{
		"transform": fmt.Sprintf("matrix(%.5f %.5f %.5f %.5f %.2f %.2f)", a, b, cc, d, e, f)}}
	tg.Children = drawn
	g.Children = append(g.Children, tg)
}
