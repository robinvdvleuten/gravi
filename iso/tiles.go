package iso

import (
	"math"

	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/scene"
)

// Colors of the tile pictures, after photos of the real parts.
const (
	green      = "#7cc242"
	grooveEdge = "#7d8894"
	grooveFill = "#bfc8d1"
	steel      = "#b8bcc4"
)

// tile draws the top of a tile block like the real part looks: white with
// grooves, and the green parts of special tiles. It returns false for tiles
// it does not know; those get gravi's drawing.
type tile struct {
	pc     *picture
	g      *draw.Element
	cx, cz float64 // center
	r      float64 // corner radius
	top    float64 // height of the top in meters
	o      int     // orientation
}

func (pc *picture) tileTop(g *draw.Element, s *scene.Shape, top float64) bool {
	cx, cz := scene.Center(s.X, s.Y)
	t := &tile{pc: pc, g: g, cx: cx, cz: cz, r: s.Radius, top: top, o: perl.Int(s.Elem.Orient.S)}
	if parts := draw.TileParts(s.Elem.Elem); parts != "" {
		ok := true
		for i := 0; i+1 < len(parts); i += 2 {
			d := t.o + int(parts[i+1]-'0')
			switch parts[i] {
			case 'a':
				t.arc(d, d+1)
			case 'A':
				t.arc(d+4, d+6)
			case 'I':
				t.straight(d, d+3)
			case 'S':
				t.lever(d)
			case 'C': // the funnel of a vortex, drawn below
			default:
				ok = false // tunnels and helix parts
			}
		}
		if s.Elem.Elem == "V" || s.Elem.Elem == "xV" {
			t.vortex()
		}
		return ok
	}
	switch s.Elem.Elem {
	case "A": // launch pad: three exits and a green three-armed lever
		for _, d := range []int{0, 2, 4} {
			t.half(t.o + d)
		}
		t.launcher()
	case "M": // magnetic cannon: a groove between two walls, a magnet in it
		t.straight(t.o, t.o+3)
		t.cannon()
	case "xG": // basic tile: a white frame
		t.insert("#f4f4f4", 0.75)
	case "Z": // landing: a flat green insert with three ways in
		t.insert(green, 0.82)
		for _, d := range []int{0, 2, 4} {
			t.half(t.o + d)
		}
	case "G": // catcher: green insert with a high wall at the back
		t.insert(green, 0.82)
		t.half(t.o)
		t.wall(t.o + 3)
	case "D": // freefall: a green dome with a hole the marble drops into
		t.insert(green, 0.82)
		t.half(t.o)
		t.dome()
	case "P": // splash: three bumps that send a marble three ways
		t.insert(green, 0.82)
		for _, d := range []int{1, 3, 5} {
			t.half(t.o + d)
		}
		for _, d := range []int{0, 2, 4} {
			t.bump(t.o + d)
		}
	default:
		return false
	}
	return true
}

// at returns the point at distance dist from the center in direction d
// (0 is up on the board, then clockwise), height h above the top.
func (t *tile) at(d float64, dist, h float64) [3]float64 {
	a := (-90 + 60*d) * math.Pi / 180
	return [3]float64{t.cx + dist*math.Cos(a), t.top + h, t.cz + dist*math.Sin(a)}
}

func (t *tile) apothem() float64 { return t.r * math.Sqrt(3) / 2 }

// groove draws a track along points on the top.
func (t *tile) groove(ps [][3]float64) {
	w := 0.012 * t.pc.scale
	for _, st := range []struct {
		color string
		width float64
	}{{grooveEdge, w}, {grooveFill, w * 0.7}} {
		t.g.Add("polyline", draw.Attrs{"points": t.pc.points(ps), "fill": "none", "stroke": st.color,
			"stroke-width": f(st.width), "stroke-linecap": "butt", "stroke-linejoin": "round"})
	}
}

func (t *tile) straight(d1, d2 int) {
	t.groove([][3]float64{t.at(float64(d1), t.apothem(), 0), t.at(float64(d2), t.apothem(), 0)})
}

// half is a track from the edge in direction d to the center.
func (t *tile) half(d int) {
	t.groove([][3]float64{t.at(float64(d), t.apothem(), 0), t.at(0, 0, 0)})
}

// arc is a curved track from edge d1 to edge d2; for neighboring edges it
// turns around their common corner, else around the next cell between them.
func (t *tile) arc(d1, d2 int) {
	var c [3]float64
	var rad float64
	if d2-d1 == 1 {
		c, rad = t.at(float64(d1)+0.5, t.r, 0), t.r/2
	} else {
		c, rad = t.at(float64(d1)+1, 2*t.apothem(), 0), 1.5*t.r
	}
	p1, p2 := t.at(float64(d1), t.apothem(), 0), t.at(float64(d2), t.apothem(), 0)
	a1 := math.Atan2(p1[2]-c[2], p1[0]-c[0])
	a2 := math.Atan2(p2[2]-c[2], p2[0]-c[0])
	for a2-a1 > math.Pi {
		a2 -= 2 * math.Pi
	}
	for a1-a2 > math.Pi {
		a2 += 2 * math.Pi
	}
	var ps [][3]float64
	for i := 0; i <= 12; i++ {
		a := a1 + (a2-a1)*float64(i)/12
		ps = append(ps, [3]float64{c[0] + rad*math.Cos(a), t.top, c[2] + rad*math.Sin(a)})
	}
	t.groove(ps)
}

// polygon draws a filled polygon of scene points.
func (t *tile) polygon(ps [][3]float64, fill string, n [3]float64) {
	t.g.Add("polygon", draw.Attrs{"points": t.pc.points(ps), "fill": shade(fill, n), "stroke": "#333",
		"stroke-width": "0.5", "stroke-linejoin": "round"})
}

// ring returns n points on a circle around center point c.
func (t *tile) ring(c [3]float64, rad float64, n int) [][3]float64 {
	var ps [][3]float64
	for k := 0; k < n; k++ {
		a := 2 * math.Pi * float64(k) / float64(n)
		ps = append(ps, [3]float64{c[0] + rad*math.Cos(a), c[1], c[2] + rad*math.Sin(a)})
	}
	return ps
}

// prism draws an upright prism with the base outline ps and height h.
func (t *tile) prism(ps [][3]float64, h float64, fill string) {
	up := func(p [3]float64) [3]float64 { return [3]float64{p[0], p[1] + h, p[2]} }
	var top [][3]float64
	for k, p := range ps {
		q := ps[(k+1)%len(ps)]
		n := unit([3]float64{q[2] - p[2], 0, -(q[0] - p[0])})
		if facing(n) {
			t.polygon([][3]float64{p, q, up(q), up(p)}, fill, n)
		}
		top = append(top, up(p))
	}
	t.polygon(top, fill, [3]float64{0, 1, 0})
}

// insert draws the inner part of a basic tile, in color, size times the tile.
func (t *tile) insert(color string, size float64) {
	var ps [][3]float64
	for k := 0; k < 6; k++ {
		ps = append(ps, t.at(float64(k)+0.5, t.r*size, 0.0005))
	}
	if color == green {
		t.polygon(ps, color, [3]float64{0, 1, 0})
		return
	}
	t.polygon(ps, "#c9cdd2", [3]float64{0, 1, 0}) // the hole of a basic tile
}

func (t *tile) launcher() {
	var ps [][3]float64
	for k := 0; k < 3; k++ {
		d := float64(t.o + 2*k + 1)
		ps = append(ps, t.at(d-0.25, t.r*0.62, 0), t.at(d+0.25, t.r*0.62, 0), t.at(d+1, t.r*0.22, 0))
	}
	t.prism(ps, 0.006, green)
	x, y := t.pc.pt(t.at(0, 0, 0.006))
	t.g.Add("circle", draw.Attrs{"cx": f(x), "cy": f(y), "r": f(0.0045 * t.pc.scale), "fill": "#d42a2a", "stroke": "#333", "stroke-width": "0.5"})
}

func (t *tile) cannon() {
	side := float64(t.o) + 1.5 // across the groove
	for _, s := range []float64{-1, 1} {
		off := t.at(side, s*t.r*0.42, 0)
		dx, dz := off[0]-t.cx, off[2]-t.cz
		a, b := t.at(float64(t.o), t.apothem()*0.7, 0.005), t.at(float64(t.o+3), t.apothem()*0.7, 0.005)
		a[0], a[2], b[0], b[2] = a[0]+dx, a[2]+dz, b[0]+dx, b[2]+dz
		for _, fc := range boxFaces(a, b, 0.01, 0.005) {
			t.polygon(fc.pts, "#f4f4f4", fc.normal)
		}
	}
	a, b := t.at(float64(t.o), 0.004, 0.005), t.at(float64(t.o+3), 0.004, 0.005)
	for _, fc := range boxFaces(a, b, 0.01, 0.012) {
		t.polygon(fc.pts, green, fc.normal)
	}
	for _, d := range []int{t.o + 3} {
		for i := 1; i <= 2; i++ {
			x, y := t.pc.pt(t.at(float64(d), 0.0125*float64(i)-0.003, 0.00625))
			t.g.Add("circle", draw.Attrs{"cx": f(x), "cy": f(y), "r": f(0.00625 * t.pc.scale), "fill": steel, "stroke": "#555", "stroke-width": "0.5"})
		}
	}
}

func (t *tile) vortex() {
	c := t.at(0, 0, 0.0005)
	for _, st := range []struct {
		rad  float64
		fill string
	}{{0.8, "#e9ecef"}, {0.6, "#d8dde2"}, {0.4, "#c4cad0"}, {0.2, "#3a3d42"}} {
		t.polygon(t.ring(c, t.r*st.rad, 32), st.fill, [3]float64{0, 1, 0})
	}
}

func (t *tile) lever(d int) {
	ps := [][3]float64{t.at(float64(d+3), t.r*0.15, 0), t.at(float64(d)-0.35, t.r*0.6, 0), t.at(float64(d)+0.35, t.r*0.6, 0)}
	t.prism(ps, 0.004, green)
}

// wall is the high wall of a catcher around the side in direction d.
func (t *tile) wall(d int) {
	const h = 0.03
	var segs [][2][3]float64
	for i := 0; i < 8; i++ {
		a1, a2 := float64(d)-1+2*float64(i)/8, float64(d)-1+2*float64(i+1)/8
		segs = append(segs, [2][3]float64{t.at(a1, t.r*0.72, 0), t.at(a2, t.r*0.72, 0)})
	}
	// back segments first
	for pass := 0; pass < 2; pass++ {
		for _, s := range segs {
			p, q := s[0], s[1]
			n := unit([3]float64{q[2] - p[2], 0, -(q[0] - p[0])})
			if facing(n) == (pass == 1) {
				t.polygon([][3]float64{p, q, {q[0], q[1] + h, q[2]}, {p[0], p[1] + h, p[2]}}, green, n)
			}
		}
	}
}

func (t *tile) dome() {
	c := t.at(0, 0, 0)
	t.prism(t.ring(c, t.r*0.5, 24), 0.008, green)
	x, y := t.pc.pt(t.at(float64(t.o), t.r*0.12, 0.008))
	t.g.Add("ellipse", draw.Attrs{"cx": f(x), "cy": f(y), "rx": f(0.006 * t.pc.scale), "ry": f(0.004 * t.pc.scale), "fill": "#2a2c30"})
}

func (t *tile) bump(d int) {
	t.prism(t.ring(t.at(float64(d), t.r*0.45, 0), t.r*0.18, 12), 0.006, green)
}
