package iso

import (
	"fmt"
	"math"
	"sort"

	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/scene"
)

// Colors of the tile pictures, after photos of the real parts.
const (
	white      = "#f6f6f6"
	green      = "#86cc3f"
	grooveEdge = "#8f99a3"
	grooveFill = "#cfd5db"
	steel      = "#c4c8ce"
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
	tracks []track // grooves, drawn together by flush
}

type track struct {
	pts   [][3]float64
	width float64 // meters
}

func (pc *picture) tileTop(g *draw.Element, s *scene.Shape, top float64) bool {
	cx, cz := scene.Center(s.X, s.Y)
	t := &tile{pc: pc, g: g, cx: cx, cz: cz, r: s.Radius, top: top, o: perl.Int(s.Elem.Orient.S)}
	if parts := draw.TileParts(s.Elem.Elem); parts != "" {
		ok := true
		lever := -1
		for i := 0; i+1 < len(parts); i += 2 {
			d := t.o + int(parts[i+1]-'0')
			switch parts[i] {
			case 'a':
				t.arc(d, d+1)
			case 'A':
				t.arc(d+4, d+6)
			case 'I':
				if s.Elem.Elem == "V" || s.Elem.Elem == "xV" {
					t.half(d)
				} else {
					t.straight(d, d+3)
				}
			case 'S':
				lever = d
			case 'C': // the funnel of a vortex, drawn below
			default:
				ok = false // tunnels and helix parts
			}
		}
		t.flush()
		if s.Elem.Elem == "V" || s.Elem.Elem == "xV" {
			t.vortex()
		}
		if s.Elem.Elem == "Y" || s.Elem.Elem == "wY" {
			t.disc()
		}
		if lever >= 0 {
			t.fin(lever)
		}
		return ok
	}
	switch s.Elem.Elem {
	case "A": // launch pad: a green plate holding three marbles over three exits
		for _, d := range []int{0, 2, 4} {
			t.half(t.o + d)
		}
		t.flush()
		t.launcher()
	case "M": // magnetic cannon: a high ring around a magnet in the groove
		t.straight(t.o, t.o+3)
		t.flush()
		t.cannon()
	case "xG": // basic tile: a white frame around a hole
		t.insert("#b4b9bf")
	case "Z": // landing: a flat green insert
		t.insert(green)
		t.polygon(t.hex(t.r*0.5, 0.0006), "#9bd65a", up)
	case "G": // catcher: green insert with a rim around its back
		t.insert(green)
		t.catcher()
	case "D": // freefall: a green hood with the hole the marble drops into
		t.insert(green)
		t.half(t.o)
		t.flush()
		t.hood()
	case "P": // splash: a raised green hump with three ways down
		t.insert(green)
		t.splash()
	default:
		return false
	}
	return true
}

var up = [3]float64{0, 1, 0}

// at returns the point at distance dist from the center in direction d
// (0 is up on the board, then clockwise), height h above the top.
func (t *tile) at(d float64, dist, h float64) [3]float64 {
	a := (-90 + 60*d) * math.Pi / 180
	return [3]float64{t.cx + dist*math.Cos(a), t.top + h, t.cz + dist*math.Sin(a)}
}

func (t *tile) apothem() float64 { return t.r * math.Sqrt(3) / 2 }

// groove adds a track along points on the top.
func (t *tile) groove(ps [][3]float64) { t.tracks = append(t.tracks, track{ps, 0.015}) }

// flush draws the tracks: all edges first, so that tracks that cross or
// merge share one channel, and cut off at the edges of the tile.
func (t *tile) flush() {
	if len(t.tracks) == 0 {
		return
	}
	t.pc.clips++
	id := fmt.Sprintf("tile%d", t.pc.clips)
	cp := t.g.Add("clipPath", draw.Attrs{"id": id})
	cp.Add("polygon", draw.Attrs{"points": t.pc.points(t.hex(t.r, 0))})
	g := t.g.Add("g", draw.Attrs{"clip-path": "url(#" + id + ")"})
	for pass := 0; pass < 2; pass++ {
		for _, tr := range t.tracks {
			color, w := grooveEdge, tr.width*t.pc.scale
			if pass == 1 {
				color, w = grooveFill, w*0.78
			}
			g.Add("polyline", draw.Attrs{"points": t.pc.points(tr.pts), "fill": "none", "stroke": color,
				"stroke-width": f(w), "stroke-linecap": "butt", "stroke-linejoin": "round"})
		}
	}
	t.tracks = nil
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
	if d2-d1 == 1 {
		t.tracks = append(t.tracks, track{ps, 0.009}) // the short tight curve
		return
	}
	t.groove(ps)
}

// polygon draws a filled polygon of scene points, shaded for normal n.
func (t *tile) polygon(ps [][3]float64, fill string, n [3]float64) {
	t.g.Add("polygon", draw.Attrs{"points": t.pc.points(ps), "fill": shade(fill, n), "stroke": "#444",
		"stroke-width": "0.6", "stroke-linejoin": "round"})
}

// facet draws a piece of a curved surface: outlined in its own color, so
// the pieces join without lines between them.
func (t *tile) facet(ps [][3]float64, fill string, n [3]float64) {
	c := shade(fill, n)
	t.g.Add("polygon", draw.Attrs{"points": t.pc.points(ps), "fill": c, "stroke": c, "stroke-width": "0.6", "stroke-linejoin": "round"})
}

// hex returns the corners of a hexagon of corner radius rad, h above the top.
func (t *tile) hex(rad, h float64) [][3]float64 {
	var ps [][3]float64
	for k := 0; k < 6; k++ {
		ps = append(ps, t.at(float64(k)+0.5, rad, h))
	}
	return ps
}

// ring returns n points on a circle of radius rad around point c.
func ring(c [3]float64, rad float64, n int) [][3]float64 {
	var ps [][3]float64
	for k := 0; k < n; k++ {
		a := 2 * math.Pi * float64(k) / float64(n)
		ps = append(ps, [3]float64{c[0] + rad*math.Cos(a), c[1], c[2] + rad*math.Sin(a)})
	}
	return ps
}

func raise(p [3]float64, h float64) [3]float64 { return [3]float64{p[0], p[1] + h, p[2]} }

// wall draws upright quads from the line ps up by h, back ones first; closed
// joins the last point to the first.
func (t *tile) wall(ps [][3]float64, h float64, fill string, closed bool) {
	type quad struct {
		pts   [][3]float64
		n     [3]float64
		depth float64
	}
	var qs []quad
	for k := range ps {
		if k == len(ps)-1 && !closed {
			break
		}
		p, q := ps[k], ps[(k+1)%len(ps)]
		n := unit([3]float64{q[2] - p[2], 0, -(q[0] - p[0])})
		if !facing(n) {
			n = [3]float64{-n[0], 0, -n[2]} // the inside of a wall shows
		}
		qs = append(qs, quad{[][3]float64{p, q, raise(q, h), raise(p, h)}, n, depth((p[0]+q[0])/2, (p[2]+q[2])/2)})
	}
	sort.SliceStable(qs, func(i, j int) bool { return qs[i].depth < qs[j].depth })
	for _, q := range qs {
		t.facet(q.pts, fill, q.n)
	}
}

// prism draws an upright prism with base outline ps and height h.
func (t *tile) prism(ps [][3]float64, h float64, fill string) {
	t.wall(ps, h, fill, true)
	var top [][3]float64
	for _, p := range ps {
		top = append(top, raise(p, h))
	}
	t.polygon(top, fill, up)
}

// marble draws a marble with its center at p.
func (t *tile) marble(p [3]float64, color string) {
	x, y := t.pc.pt(p)
	rad := 0.00625 * t.pc.scale
	t.g.Add("circle", draw.Attrs{"cx": f(x), "cy": f(y), "r": f(rad), "fill": color, "stroke": "#333", "stroke-width": "0.6"})
	t.g.Add("circle", draw.Attrs{"cx": f(x - rad*0.35), "cy": f(y - rad*0.35), "r": f(rad * 0.3), "fill": "white", "fill-opacity": "0.7"})
}

// insert draws the inner part of a basic tile in color: a green insert, or
// the hole of a basic tile.
func (t *tile) insert(color string) {
	t.polygon(t.hex(t.r*0.8, 0.0003), color, up)
}

// launcher draws the plate of a launch pad: round pockets with a marble over
// each exit.
func (t *tile) launcher() {
	const h = 0.007
	var ps [][3]float64
	for k := 0; k < 3; k++ {
		e := float64(t.o + 2*k) // an exit
		// a pocket bites into the plate toward the exit
		c := t.at(e, t.r*0.62, 0)
		for i := 0; i <= 6; i++ {
			a := (-90+60*e)*math.Pi/180 + math.Pi + (float64(i)/6-0.5)*math.Pi*1.1
			ps = append(ps, [3]float64{c[0] + 0.3*t.r*math.Cos(a), t.top, c[2] + 0.3*t.r*math.Sin(a)})
		}
		ps = append(ps, t.at(e+1, t.r*0.8, 0))
	}
	t.prism(ps, h, "#9ad94a")
	// the marbles wait in the pockets
	colors := []string{"#d42a2a", "#2f8a3a", "#2a62c9"}
	for k := 0; k < 3; k++ {
		t.marble(t.at(float64(t.o+2*k), t.r*0.62, h), colors[k])
	}
	x, y := t.pc.pt(t.at(0, 0, h))
	t.g.Add("circle", draw.Attrs{"cx": f(x), "cy": f(y), "r": "2", "fill": "#2f5a12"})
}

// cannon draws the magnetic cannon: a green ramp with its magnet in the
// groove, a white arch over it from side to side, and a steel marble at
// the back.
func (t *tile) cannon() {
	o := float64(t.o)
	a, b := t.at(o, 0.004, 0.003), t.at(o+3, 0.012, 0.003)
	for _, fc := range boxFaces(a, b, 0.006, 0.013) {
		t.polygon(fc.pts, green, fc.normal)
	}
	t.marble(t.at(o+3, 0.013, 0.0125), steel)
	// the arch: a half ring across the track, seen as a thick band
	arch := func(shift float64) [][3]float64 {
		var ps [][3]float64
		for i := 0; i <= 16; i++ {
			an := math.Pi * float64(i) / 16
			p := t.at(o+1.5, t.r*0.72*math.Cos(an), 0.016*math.Sin(an))
			q := t.at(o, shift, 0)
			ps = append(ps, [3]float64{p[0] + q[0] - t.cx, p[1], p[2] + q[2] - t.cz})
		}
		return ps
	}
	w := 0.006 * t.pc.scale
	for _, sh := range []float64{-0.003, 0.003} {
		ps := t.pc.points(arch(sh))
		t.g.Add("polyline", draw.Attrs{"points": ps, "fill": "none", "stroke": "#444", "stroke-width": f(w + 1.2), "stroke-linecap": "butt"})
		t.g.Add("polyline", draw.Attrs{"points": ps, "fill": "none", "stroke": white, "stroke-width": f(w), "stroke-linecap": "butt"})
	}
}

// vortex draws the white bowl with the hole in its middle.
func (t *tile) vortex() {
	c := t.at(0, 0, 0.0003)
	t.polygon(ring(c, t.r*0.78, 36), "#f8f8f8", up)
	for _, st := range []struct {
		rad  float64
		fill string
	}{{0.62, "#eef0f2"}, {0.46, "#e2e5e8"}, {0.32, "#d3d7db"}} {
		t.g.Add("polygon", draw.Attrs{"points": t.pc.points(ring(c, t.r*st.rad, 36)), "fill": st.fill, "stroke": "none"})
	}
	t.polygon(ring(c, t.r*0.2, 24), "#3c3f44", up)
}

// fin draws the green lever of a switch: a fan, wide at the back where the
// two curves part, narrowing to a point toward their common entry, edge d.
func (t *tile) fin(d int) {
	e := float64(d)
	tip := t.at(e, t.r*0.45, 0)
	var ps [][3]float64
	curve := func(p1, c, p2 [3]float64) {
		for i := 0; i <= 8; i++ {
			u := float64(i) / 8
			var q [3]float64
			for j := range q {
				q[j] = (1-u)*(1-u)*p1[j] + 2*u*(1-u)*c[j] + u*u*p2[j]
			}
			ps = append(ps, q)
		}
	}
	left, right := t.at(e+2.1, t.r*0.72, 0), t.at(e+3.9, t.r*0.72, 0)
	curve(tip, t.at(e+1.2, t.r*0.15, 0), left)
	for i := 1; i < 8; i++ {
		ps = append(ps, t.at(e+2.1+1.8*float64(i)/8, t.r*0.78, 0))
	}
	curve(right, t.at(e-1.2, t.r*0.15, 0), tip)
	t.prism(ps, 0.007, green)
}

// disc draws the round disc on a 2-in-1 between its two curves.
func (t *tile) disc() {
	t.prism(ring(t.at(float64(t.o+3), t.r*0.4, 0), t.r*0.2, 20), 0.0012, white)
}

// catcher draws the catcher's wall: high at the back, lower toward the
// front sides, around a bowl that opens to its exit at edge o.
func (t *tile) catcher() {
	o := float64(t.o)
	var ps [][3]float64
	var hs []float64
	// along the insert's edges from the front left corner around the back
	for k := 0; k < 5; k++ {
		c1, c2 := t.at(o+0.5+float64(k), t.r*0.8, 0), t.at(o+1.5+float64(k), t.r*0.8, 0)
		for i := 0; i < 4; i++ {
			u := float64(i) / 4
			ps = append(ps, [3]float64{c1[0] + u*(c2[0]-c1[0]), t.top, c1[2] + u*(c2[2]-c1[2])})
		}
	}
	ps = append(ps, t.at(o+5.5, t.r*0.8, 0))
	for i := range ps {
		hs = append(hs, 0.009*math.Min(1, 2.2*math.Sin(math.Pi*float64(i)/float64(len(ps)-1))))
	}
	type quad struct {
		pts   [][3]float64
		n     [3]float64
		depth float64
	}
	var qs []quad
	for k := 0; k+1 < len(ps); k++ {
		p, q := ps[k], ps[k+1]
		n := unit([3]float64{q[2] - p[2], 0, -(q[0] - p[0])})
		if !facing(n) {
			n = [3]float64{-n[0], 0, -n[2]}
		}
		qs = append(qs, quad{[][3]float64{p, q, raise(q, hs[k+1]), raise(p, hs[k])}, n, depth((p[0]+q[0])/2, (p[2]+q[2])/2)})
	}
	sort.SliceStable(qs, func(i, j int) bool { return qs[i].depth < qs[j].depth })
	for _, q := range qs {
		t.facet(q.pts, green, q.n)
	}
	var rim [][3]float64
	for i, p := range ps {
		rim = append(rim, raise(p, hs[i]))
	}
	t.g.Add("polyline", draw.Attrs{"points": t.pc.points(rim), "fill": "none", "stroke": "#444", "stroke-width": "0.6"})
	t.polygon(ring(t.at(0, 0, 0.0005), t.r*0.35, 24), "#74b733", up) // the bowl
}

// hood draws the hood of a freefall with its opening toward the entry.
func (t *tile) hood() {
	const h = 0.012
	o := float64(t.o)
	ps := [][3]float64{t.at(o+1.5, t.r*0.8, 0), t.at(o+2.5, t.r*0.8, 0), t.at(o+3.5, t.r*0.8, 0), t.at(o+4.5, t.r*0.8, 0),
		t.at(o-1.2, t.r*0.4, 0), t.at(o+1.2, t.r*0.4, 0)}
	t.prism(ps, h, green)
	// the dark opening in the front face
	a, b := ps[4], ps[5]
	mx, mz := (a[0]+b[0])/2, (a[2]+b[2])/2
	ux, uz := (b[0] - a[0]), (b[2] - a[2])
	l := math.Hypot(ux, uz)
	ux, uz = ux/l, uz/l
	var hole [][3]float64
	for i := 0; i <= 12; i++ {
		an := math.Pi * float64(i) / 12
		hole = append(hole, [3]float64{mx + 0.006*math.Cos(an)*ux, t.top + 0.0005 + 0.007*math.Sin(an), mz + 0.006*math.Cos(an)*uz})
	}
	if facing(unit([3]float64{uz, 0, -ux})) || facing(unit([3]float64{-uz, 0, ux})) && false {
		t.polygon(hole, "#24262a", up)
	}
}

// splash draws the raised hump of a splash: high at three corners, with a
// sloping scoop down to each of the three edges between them.
func (t *tile) splash() {
	const h = 0.006
	var top [][3]float64
	type ramp struct {
		pts   [][3]float64
		depth float64
	}
	var ramps []ramp
	var walls [][2][3]float64
	for k := 0; k < 3; k++ {
		e := float64(t.o + 2*k + 1) // a way down
		p1, p2 := t.at(e-0.5, t.r*0.8, 0), t.at(e+0.5, t.r*0.8, 0)
		m := t.at(e, t.r*0.3, 0)
		var c [3]float64
		for i := range c {
			c[i] = 2*m[i] - (p1[i]+p2[i])/2
		}
		var curve [][3]float64
		for i := 0; i <= 10; i++ {
			u := float64(i) / 10
			var q [3]float64
			for j := range q {
				q[j] = (1-u)*(1-u)*p1[j] + 2*u*(1-u)*c[j] + u*u*p2[j]
			}
			curve = append(curve, raise(q, h))
		}
		top = append(top, curve...)
		r := append([][3]float64(nil), curve...)
		r = append(r, p2, t.at(e, t.apothem()*0.92, 0), p1)
		mid := t.at(e, t.r*0.5, 0)
		ramps = append(ramps, ramp{r, depth(mid[0], mid[2])})
		walls = append(walls, [2][3]float64{p2, t.at(e+1.5, t.r*0.8, 0)})
	}
	for _, w := range walls {
		t.wall(w[:], h, green, false)
	}
	center := depth(t.cx, t.cz)
	for _, r := range ramps {
		if r.depth < center {
			t.polygon(r.pts, "#9ad85a", up)
		}
	}
	t.polygon(top, green, up)
	for _, r := range ramps {
		if r.depth >= center {
			t.polygon(r.pts, "#6aa82e", up)
		}
	}
}
