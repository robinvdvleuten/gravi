package draw

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
	"github.com/robinvdvleuten/knikkerbaan/internal/perl"
	"github.com/robinvdvleuten/knikkerbaan/sim"
)

const speed = 20.0

var reTruncSpace = regexp.MustCompile(`(\.\d)\d+ `)

// dirNum returns a numeric direction value and whether it is "M" or empty.
func dirVal(v catalog.Val) string {
	if !v.Def {
		return ""
	}
	return v.S
}

// generatePath turns a marble path into SVG motion paths with start times and
// durations (gravi's generate_path).
func (c *Canvas) generatePath(xyz []sim.Point) ([]float64, []float64, []string) {
	pts := append([]sim.Point(nil), xyz...)
	if last := pts[len(pts)-1]; perl.Num(dirVal(last.Dir)) >= 0 {
		pts = append(pts, last)
	}
	x0, y0 := c.cp(pts[0].X, pts[0].Y)
	sym0 := pts[0].Sym
	if off, ok := catalog.Offsets[sym0]; ok {
		if sym0 == "M" {
			off *= 2
		}
		d := m6(perl.Int(dirVal(pts[0].Dir)))
		dx, dy := 2*c.middleX[d], 2*c.middleY[d]
		x0 += off * dx
		y0 += off * dy
	}
	var paths []string
	var starts, lengths []float64
	path := "M 0 0"
	var start float64
	startSet := false
	for i := 0; i < len(pts); i++ {
		if !startSet {
			start = pts[i].Time
			startSet = true
		}
		p := pts[i]
		sym, dir := p.Sym, dirVal(p.Dir)
		if !perl.True(sym) {
			break
		}
		x, y := c.cp(p.X, p.Y)
		switch {
		case sym == "xH":
			path += c.helixPath(x-x0, y-y0, perl.Int(dir), perl.Int(p.Detail.S), false)
		case sym == "xQ":
			d := perl.Int(dir)
			d2 := m6(d - 1)
			off := 0.18
			r := 0.33 * c.width3
			r3 := 3 * r
			dx, dy := c.middleX[m6(d)], c.middleY[m6(d)]
			dx2, dy2 := c.middleX[d2], c.middleY[d2]
			x1, y1 := x-off*dx-x0, y-off*dy-y0
			x2, y2 := x-off*dx2-x0, y-off*dy2-y0
			x3, y3 := x-dx2-x0, y-dy2-y0
			path += " A " + n(r3) + " " + n(r3) + " 0 0 1 " + n(x2) + " " + n(y2) + " A " + n(r) + " " + n(r) + " 1 1 0 " + n(x1) + " " + n(y1) +
				" A " + n(r3) + " " + n(r3) + " 0 0 1 " + n(x3) + " " + n(y3)
		case dir == "M":
			path += " L " + n(x-x0) + " " + n(y-y0)
		case perl.Num(dir) < 0 || dir == "":
			balls := int(-perl.Num(dir))
			if balls == 0 {
				balls = 1
			}
			prev := func(k int) string {
				j := i - k
				if j < 0 {
					j += len(pts)
				}
				return dirVal(pts[j].Dir)
			}
			ds := prev(1)
			if ds == "M" {
				ds = prev(2)
			}
			d := m6(perl.Int(ds) + 3)
			frac := 1.0
			if sym == "xA" {
				frac = -3 * catalog.RBall
			}
			if sym == "xZ" {
				frac = 3 * catalog.RBall
			}
			if sym == "e" || sym == "xT" {
				frac = 4 * catalog.RBall * float64(perl.Mod(balls-1, 3))
				if sym == "xT" {
					frac += catalog.Offsets["xT"]
					d = (d + 1) % 6
				}
			} else if sym == "M" {
				frac = 4 * catalog.RBall * float64(balls)
			} else if sym == "Z" {
				d = (2*balls + balls/3) % 6
				frac = 3 * catalog.RBall
			}
			dx, dy := c.middleX[d], c.middleY[d]
			xto, yto := x-x0+frac*dx, y-y0+frac*dy
			path += " L " + n(xto) + " " + n(yto)
			path = reTruncSpace.ReplaceAllString(path, "$1 ")
			paths = append(paths, path)
			starts = append(starts, start/speed)
			lengths = append(lengths, (p.Time-start)/speed)
			path = " M " + n(xto) + " " + n(yto)
			startSet = false
		case regexp.MustCompile(`x?[a-w]$`).MatchString(sym):
			if i+1 >= len(pts) {
				i = len(pts)
				break
			}
			nx, ny := c.cp(pts[i+1].X, pts[i+1].Y)
			d := perl.Int(dir)
			if sym == "c" || sym == "d" {
				d = m6(d - perl.Int(catalog.Rails[sym].Special))
			}
			d = m6(d)
			dx, dy := c.middleX[d], c.middleY[d]
			nx = nx - x0 - dx
			ny = ny - y0 - dy
			switch sym {
			case "c", "d":
				r := 1.5 * c.width3
				flip := 1
				if perl.Int(catalog.Rails[sym].Special) > 0 {
					flip = 0
				}
				path += " A " + n(r) + " " + n(r) + " 0 0 " + strconv.Itoa(flip) + " " + n(nx) + " " + n(ny)
			case "xt":
				path += " l " + n(dx) + " " + n(dy)
				out := m6(perl.Int(dirVal(pts[i+1].Dir)))
				dx, dy = c.middleX[out], c.middleY[out]
				path += " l " + n(dx) + " " + n(dy)
			case "t":
				dx, dy = 0.5*dx, 0.5*dy
				path += " L " + n(nx-dx) + " " + n(ny-dy)
				path += " l " + n(dx) + " " + n(dy)
			default:
				path += " L " + n(nx) + " " + n(ny)
			}
		case sym == "V":
			path += spiralPath(x-x0, y-y0, 0.2*c.size, 2.5, perl.Num(dir))
		case !regexp.MustCompile(`^[ADMZ]$|^xT$`).MatchString(sym):
			out := ""
			if i+1 < len(pts) {
				out = dirVal(pts[i+1].Dir)
				if pts[i+1].Sym == "t" {
					out = strconv.Itoa(m6(perl.Int(out) + 3))
				}
			}
			if !regexp.MustCompile(`^\d$`).MatchString(out) {
				out = dir
			}
			o := m6(perl.Int(out))
			dx, dy := c.middleX[o], c.middleY[o]
			x += dx - x0
			y += dy - y0
			diff := perl.Mod(perl.Int(out)-perl.Int(dir)-3, 6)
			if diff%3 == 0 {
				path += " L " + n(x) + " " + n(y)
				if sym == "Q" || sym == "F" {
					path += " L " + n(x-2*dx) + " " + n(y-2*dy) + " L " + n(x) + " " + n(y)
				}
			} else {
				f := 1.5
				if diff%2 != 0 {
					f = 0.5
				}
				r := f * c.width3
				flip := 1
				if diff < 3 {
					flip = 0
				}
				path += " A " + n(r) + " " + n(r) + " 0 0 " + strconv.Itoa(flip) + " " + n(x) + " " + n(y)
			}
		}
	}
	if len(paths) == 0 {
		paths = append(paths, path)
		starts = append(starts, start/speed)
		end := pts[len(pts)-1].Time
		if end == 0 && len(pts) > 1 {
			end = pts[len(pts)-2].Time
		}
		lengths = append(lengths, (end-start)/speed)
	}
	return starts, lengths, paths
}

// helixPath draws the path over a spiral (gravi's helix_path).
func (c *Canvas) helixPath(x, y float64, dir, elems int, hide bool) string {
	thickness := 0.1
	out := m6(dir + 4 - 2*elems)
	length := 0.4
	d1 := m6(dir + 3)
	d2 := m6(dir + 2)
	d3 := m6(dir + 1)
	d4 := m6(out + 2)
	d5 := m6(out + 1)
	d6 := m6(out)
	dx1 := c.middleX[d1] * (1 - 2*thickness)
	dy1 := c.middleY[d1] * (1 - 2*thickness)
	dx2 := length * c.middleX[d2]
	dy2 := length * c.middleY[d2]
	dx3 := length * c.cornerX[0][d3]
	dy3 := length * c.cornerY[0][d3]
	dx4 := length * c.cornerX[0][d4]
	dy4 := length * c.cornerY[0][d4]
	dx5 := length * c.middleX[d5]
	dy5 := length * c.middleY[d5]
	dx6 := c.middleX[d6] * (1 - 2*thickness)
	dy6 := c.middleY[d6] * (1 - 2*thickness)
	x1, y1 := x+dx1, y+dy1
	if dir > 600 && !hide {
		x1, y1 = x, y
	}
	x2, y2 := x+dx2, y+dy2
	x3, y3 := x-dx3, y-dy3
	x4, y4 := x-dx4, y-dy4
	x5, y5 := x+dx5, y+dy5
	x6, y6 := x+dx6, y+dy6
	r := 0.21 * c.size
	r2 := 0.4 * c.size
	lm := "L"
	if hide {
		lm = "M"
	}
	pt := func(a, b float64) string { return n(a) + " " + n(b) }
	path := lm + " " + pt(x1, y1) + " A " + pt(r2, r2) + " 0 0 1 " + pt(x2, y2)
	if elems <= 3 {
		path += lm + " " + pt(x2, y2) + " A " + pt(r, r) + " 1 0 0 " + pt(x5, y5)
	}
	if elems > 3 {
		path += lm + " " + pt(x2, y2) + " A " + pt(r, r) + " 1 1 0 " + pt(x3, y3)
	}
	if !hide {
		for i := 0; i < (elems-4)/3; i++ {
			path += lm + " " + pt(x3, y3) + " A " + pt(r, r) + " 1 1 0 " + pt(x4, y4)
			path += lm + " " + pt(x4, y4) + " A " + pt(r, r) + " 1 0 0 " + pt(x3, y3)
		}
		flip := 1
		if elems%3 == 1 {
			flip = 0
		}
		if elems > 3 {
			path += lm + " " + pt(x3, y3) + " A " + pt(r, r) + " 1 " + strconv.Itoa(flip) + " 0 " + pt(x5, y5)
		}
	}
	if elems <= 3 || !hide {
		path += lm + " " + pt(x5, y5) + " A " + pt(r2, r2) + " 0 0 1 " + pt(x6, y6)
	}
	return path
}

// spiralPath draws the path through a vortex (gravi's spiral_path).
func spiralPath(xm, ym, r, turns, dir float64) string {
	pi := 3.1416
	thStep := -2 * pi * 0.1
	b := -r / turns / pi / 2
	oldTh := pi*dir/3 - pi/4
	newTh := oldTh
	endTh := -2*turns*pi + oldTh
	newR := r + b*newTh
	oldR := newR
	newP := [2]float64{xm + newR*math.Cos(newTh), ym + newR*math.Sin(newTh)}
	newSlp := (b*math.Sin(oldTh) + (r+b*newTh)*math.Cos(oldTh)) / (b*math.Cos(oldTh) - (r+b*newTh)*math.Sin(oldTh))
	oldSlp := newSlp
	var sb strings.Builder
	sb.WriteString(" L" + n(newP[0]) + " " + n(newP[1]))
	for oldTh > endTh-thStep {
		oldTh, newTh = newTh, newTh+thStep
		oldR, newR = newR, r-b*newTh
		newP = [2]float64{xm + newR*math.Cos(newTh), ym + newR*math.Sin(newTh)}
		oldSlp, newSlp = newSlp, (b*math.Sin(newTh)+(r+b*newTh)*math.Cos(newTh))/(b*math.Cos(newTh)-(r+b*newTh)*math.Sin(newTh))
		oldIc := -(oldSlp*oldR*math.Cos(oldTh) - oldR*math.Sin(oldTh))
		newIc := -(newSlp*newR*math.Cos(newTh) - newR*math.Sin(newTh))
		x0 := (newIc - oldIc) / (oldSlp - newSlp)
		xc, yc := xm+x0, ym+oldSlp*x0+oldIc
		sb.WriteString(" Q" + n(xc) + " " + n(yc) + " " + n(newP[0]) + " " + n(newP[1]))
	}
	return sb.String()
}

// putBalls draws a marble with its motion animations (gravi's put_Balls).
func (c *Canvas) putBalls(xm, ym int, offset float64, id int, dir, color string, begin, dur []float64, paths []string) {
	if len(paths) == 0 {
		paths = []string{"M 0 0"}
	}
	if !perl.True(dir) {
		dir = "0"
	}
	if !perl.True(color) {
		color = "S"
	}
	g := c.putMarble(float64(xm), float64(ym), 0, offset, dir, color, 0, id)
	for i, p := range paths {
		if p == "" {
			p = "M 0 0"
		}
		d, b := 1.0, 0.0
		if i < len(dur) && dur[i] != 0 {
			d = dur[i]
		}
		if i < len(begin) {
			b = begin[i]
		}
		g.Add("animateMotion", Attrs{"path": p, "dur": n(d), "begin": n(b), "fill": "freeze"})
	}
}
