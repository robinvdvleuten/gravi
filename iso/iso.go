// Package iso draws a marble run in SVG as seen from the front and above,
// like the pictures in a building booklet.
//
// It draws the shapes of the scene package: the base plates with their
// positions, height tiles one by one, tiles with their grooves and special
// parts (or gravi's top view drawing) on them, transparent levels, rails and marble paths. New towers get numbered
// badges with how many large (gray) and small (black) height tiles they have.
// The projection is orthographic and shapes are painted back to front.
package iso

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/check"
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
	New // shown, and a tower it is part of gets badges with its height tiles
)

// Width is the width of a picture in pixels.
const Width = 800.0

const (
	azimuth   = 0                  // the board turned this much, its left side to the front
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
	scene.Ground: "#e6e6e6", scene.Tile: "#f4f4f4", scene.Height: "#8f9095",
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
	return render(run, shapes, style, Width, margin)
}

// Icon draws one part, a tile such as a curve or a launch pad, the way the
// pictures show it, in an SVG width pixels wide.
func Icon(elem string, width float64) string {
	t := &notation.Tile{Elem: elem, X: 1, Y: 1, Orient: catalog.V("3")} // its entry toward the front
	shapes := []scene.Shape{{Kind: scene.Tile, Elem: t, X: 1, Y: 1, Top: check.TileHeight, Radius: scene.Side() * 0.9}}
	return render(nil, shapes, func(scene.Shape) Style { return Shown }, width, 1)
}

// render draws shapes in an SVG width pixels wide; without a run it leaves
// out the position labels.
func render(run *notation.Run, shapes []scene.Shape, style func(scene.Shape) Style, width, margin float64) string {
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
	if run != nil {
		cols, rows := run.Board()
		for x := 0; x <= cols; x++ {
			grow(labelAt(x, 0))
		}
		for y := 0; y <= rows; y++ {
			grow(labelAt(0, y))
		}
	}
	scale := (width - 2*margin) / (maxX - minX)
	height := (maxY-minY)*scale + 2*margin
	c := draw.NewCanvas(width, math.Ceil(height))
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
					color, step = "#36383d", 1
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
			if !pc.tileTop(g, it.shape, it.top) {
				pc.tileDrawing(g, it.shape.Elem, it.top)
			}
		}
		if it.shape.Kind == scene.Ground {
			pc.cells(run)
		}
	}
	pc.badges(run, shapes, style)
	if run != nil {
		pc.labels(run) // last, so tiles at the back do not hide them
	}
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

// cells draws the positions on the base plates like the plates look: a white
// hole in a gray or green ring, and a line between plates. In the even columns
// that line runs through the holes, which are cut in half at the outer edge.
func (pc *picture) cells(run *notation.Run) {
	root := pc.doc.Doc.Root
	rings := root.Add("g", draw.Attrs{"stroke": "none"})
	lines := root.Add("g", draw.Attrs{"stroke": "#8c8c8c", "stroke-width": "1"})
	holes := root.Add("g", draw.Attrs{"fill": "white", "stroke": "#a8a8a8", "stroke-width": "0.6"})
	side := scene.Side()
	cols, rows := run.Board()
	for x := 1; x <= cols; x++ {
		for y := 0; y <= rows; y++ {
			upper, lower := run.OnBoard(x, y)
			if !upper && !lower {
				continue
			}
			cx, cz := scene.Center(x, y)
			// the part of a hexagon that is on a plate
			part := func(radius float64) string {
				pts := hexagon(cx, cz, radius, 0)
				for i := range pts {
					if !upper {
						pts[i][2] = math.Max(pts[i][2], cz)
					}
					if !lower {
						pts[i][2] = math.Min(pts[i][2], cz)
					}
				}
				return pc.points(pts)
			}
			ring := "#d0d0d0"
			if draw.Green(x, y) {
				ring = "#b8d45a"
			}
			rings.Add("polygon", draw.Attrs{"points": part(side * 0.9), "fill": ring})
			holes.Add("polygon", draw.Attrs{"points": part(side * 0.55)})
		}
	}
	x0, z0 := scene.Center(1, 1)
	x1, _ := scene.Center(cols, 1)
	_, z1 := scene.Center(1, rows)
	x0, x1, z0, z1 = x0-side, x1+side, z0-scene.Flat/2, z1+scene.Flat/2
	line := func(a, b [3]float64) {
		ax, ay := pc.pt(a)
		bx, by := pc.pt(b)
		lines.Add("line", draw.Attrs{"x1": f(ax), "y1": f(ay), "x2": f(bx), "y2": f(by)})
	}
	for p := notation.PlateCols; p < cols; p += notation.PlateCols {
		a, _ := scene.Center(p, 1)
		b, _ := scene.Center(p+1, 1)
		line([3]float64{(a + b) / 2, 0, z0}, [3]float64{(a + b) / 2, 0, z1})
	}
	for q := notation.PlateRows; q < rows; q += notation.PlateRows {
		_, z := scene.Center(2, q)
		line([3]float64{x0, 0, z}, [3]float64{x1, 0, z})
	}
}

// badge size in pixels
const badgeW, badgeH = 34.0, 22.0

// badges writes at the foot of every new tower how many large height tiles
// (a gray badge) and small ones (a black badge) it has.
func (pc *picture) badges(run *notation.Run, shapes []scene.Shape, style func(scene.Shape) Style) {
	type key struct{ x, y, level int }
	type tower struct {
		large, small, pillars int
		bottom                float64
	}
	towers := map[key]*tower{}
	var keys []key
	for i := range shapes {
		s := &shapes[i]
		if s.Kind != scene.Height || s.Elem == nil || style(*s) != New {
			continue
		}
		k := key{s.X, s.Y, s.Elem.Level}
		t := towers[k]
		if t == nil {
			t = &tower{bottom: s.Bottom}
			towers[k] = t
			keys = append(keys, k)
		}
		t.bottom = math.Min(t.bottom, s.Bottom)
		switch n := notation.HeightOf(s.Elem.Elem); {
		case n == 1:
			t.small++
		case strings.Contains(s.Elem.Elem, "L"):
			t.pillars++
		default:
			t.large += int(n / 2)
		}
	}
	root := pc.doc.Doc.Root
	var placed [][4]float64 // boxes to keep free: left, top, right, bottom
	// the new blocks themselves, so badges do not cover them
	for _, s := range shapes {
		if s.Elem == nil || s.Kind == scene.Level || style(s) != New {
			continue
		}
		cx, cz := scene.Center(s.X, s.Y)
		b := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, h := range []float64{s.Bottom, s.Top} {
			for _, p := range hexagon(cx, cz, s.Radius, h*scene.Unit) {
				x, y := pc.pt(p)
				b = [4]float64{math.Min(b[0], x), math.Min(b[1], y), math.Max(b[2], x), math.Max(b[3], y)}
			}
		}
		placed = append(placed, b)
	}
	// the position labels too: they are what one counts by
	if run != nil {
		keep := func(x, y int) {
			px, py := pc.pt(labelAt(x, y))
			placed = append(placed, [4]float64{px - 6, py - 8, px + 6, py + 8})
		}
		cols, rows := run.Board()
		for x := 1; x <= cols; x++ {
			keep(x, 0)
		}
		for y := 1; y <= rows; y++ {
			keep(0, y)
		}
	}
	free := func(x, y float64) bool {
		for _, o := range placed {
			if x-badgeW/2 < o[2] && o[0] < x+badgeW/2 && y-badgeH/2 < o[3] && o[1] < y+badgeH/2 {
				return false
			}
		}
		return true
	}
	badge := func(x, y float64, n int, fill, text string) {
		placed = append(placed, [4]float64{x - badgeW/2, y - badgeH/2, x + badgeW/2, y + badgeH/2})
		w, h, in := badgeW/2, badgeH/2, badgeW/2-badgeH*0.35
		pts := fmt.Sprintf("%s,%s %s,%s %s,%s %s,%s %s,%s %s,%s", f(x-w), f(y), f(x-in), f(y-h), f(x+in), f(y-h),
			f(x+w), f(y), f(x+in), f(y+h), f(x-in), f(y+h))
		g := root.Add("g", nil)
		g.Add("polygon", draw.Attrs{"points": pts, "fill": fill, "stroke": "white", "stroke-width": "1.5"})
		g.Add("text", draw.Attrs{"x": f(x), "y": f(y + 5.5), "fill": text, "font-family": "Arial, sans-serif",
			"font-size": "16", "font-weight": "bold", "text-anchor": "middle"}).CData(strconv.Itoa(n))
	}
	type kind struct {
		n          int
		fill, text string
	}
	// the badges of a tower form a small diagonal stack, each next one up and
	// to the left; first is the position of the first badge
	const stepX, stepY = -12.0, -(badgeH - 2)
	fits := func(first [2]float64, n int) bool {
		for i := 0; i < n; i++ {
			if !free(first[0]+float64(i)*stepX, first[1]+float64(i)*stepY) {
				return false
			}
		}
		return true
	}
	for _, k := range keys {
		t := towers[k]
		var list []kind
		for _, b := range []kind{{t.large, "#9a9a9a", "#222"}, {t.small, "#2f3136", "white"}, {t.pillars, "#70a000", "white"}} {
			if b.n > 0 {
				list = append(list, b)
			}
		}
		cx, cz := scene.Center(k.x, k.y)
		y0 := t.bottom * scene.Unit
		lx, ly := pc.pt([3]float64{cx - scene.Side(), y0, cz})
		rx, _ := pc.pt([3]float64{cx + scene.Side(), y0, cz})
		fx, fy := pc.pt([3]float64{cx, y0, cz + scene.Flat/2})
		span := float64(len(list)-1) * -stepX
		// left of the tower's foot, else right of it, else in front of it
		cands := [][2]float64{
			{lx - badgeW/2 - 3, ly + 2},
			{rx + badgeW/2 + 3 + span, ly + 2},
			{fx + span/2, fy + badgeH/2 + 3},
		}
		first := cands[0]
		for _, c := range cands {
			if fits(c, len(list)) {
				first = c
				break
			}
		}
		for fits(first, len(list)) == false {
			first[0] -= badgeW + 2
		}
		for i, b := range list {
			badge(first[0]+float64(i)*stepX, first[1]+float64(i)*stepY, b.n, b.fill, b.text)
		}
	}
}

func f(v float64) string { return fmt.Sprintf("%.1f", v) }

// labelAt is the place of a label: a row label (x is 0) is level with the
// position in column 1, and the column labels (y is 0) are on one line.
func labelAt(x, y int) [3]float64 {
	cx, _ := scene.Center(x, 1)
	_, cz := scene.Center(1, y)
	return [3]float64{cx, 0, cz}
}

// labels writes the column and row labels of the positions.
func (pc *picture) labels(run *notation.Run) {
	t := pc.doc.Doc.Root.Add("g", draw.Attrs{"font-family": "Arial, sans-serif", "font-size": "15", "fill": "#555", "text-anchor": "middle"})
	label := func(x, y int, s string) {
		px, py := pc.pt(labelAt(x, y))
		t.Add("text", draw.Attrs{"x": fmt.Sprintf("%.1f", px), "y": fmt.Sprintf("%.1f", py+4)}).CData(s)
	}
	cols, rows := run.Board()
	for x := 1; x <= cols; x++ {
		label(x, 0, hexgrid.Chr(x))
	}
	for y := 1; y <= rows; y++ {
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
