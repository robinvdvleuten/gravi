package draw

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
)

var (
	reEntity = regexp.MustCompile(`^&#(x\w\w|\d+?);`)
	reTrunc  = regexp.MustCompile(`(\.\d)\d+([, ])`)
)

// n formats a number like Perl's string interpolation.
func n(f float64) string { return perl.FmtNum(f) }

// f1 formats a number with one decimal like sprintf("%.1f").
func f1(f float64) string { return fmt.Sprintf("%.1f", f) }

// pint is Perl's int(): truncation toward zero.
func pint(f float64) float64 { return math.Trunc(f) }

// trunc shortens numbers in a path string to one decimal (gravi's s/(\.\d)\d+([, ])/$1$2/g).
func trunc(s string) string { return reTrunc.ReplaceAllString(s, "$1$2") }

// Canvas draws tiles, rails and marbles onto an SVG document (gravi's Draw object).
type Canvas struct {
	Doc        *Document
	ScreenX    float64
	ScreenY    float64
	Relative   bool
	size       float64
	width3     float64
	middleX    []float64
	middleY    []float64
	cornerX    [3][]float64
	cornerY    [3][]float64
	smallWidth float64
	marbleID   string
	railStyled bool
}

// NewCanvas creates a canvas for a picture of the given pixel size.
func NewCanvas(width, height float64) *Canvas {
	c := &Canvas{ScreenX: 800, ScreenY: 600, marbleID: "marble000"}
	c.Doc = NewDocument(n(width), n(height))
	c.Doc.Root.Add("rect", Attrs{"width": "100%", "height": "100%", "fill": "white"})
	c.defs()
	return c
}

func (c *Canvas) svg() *Element { return c.Doc.Root }

func (c *Canvas) defs() {
	defs := c.svg().Add("defs", nil)
	grad := func(name, from, to string) {
		g := defs.Add("linearGradient", Attrs{"id": name, "x1": "0", "y1": "0", "x2": "0", "y2": "1"})
		g.Add("stop", Attrs{"offset": "0%", "style": Style("stop-color", from)})
		g.Add("stop", Attrs{"offset": "100%", "style": Style("stop-color", to)})
	}
	grad("mygreen", "#70a000", "#70a000")
	grad("green_yminus", "#d2d265", "#ffffff")
	grad("green_yplus", "#ffffff", "#d2d265")
	grad("gray_yminus", "#d5d5d5", "#ffffff")
	grad("gray_yplus", "#ffffff", "#d5d5d5")
	for _, s := range []string{"path.tile {stroke: black; fill: none}", "polygon.tile {stroke: black; fill: none}",
		"line.tile {stroke: black; fill: none}", "text.text {font-family: Arial; text-anchor: middle}"} {
		c.svg().Add("style", nil).CData(s)
	}
}

// SetSize sets the height of a tile in pixels.
func (c *Canvas) SetSize(size float64) {
	w3 := size * math.Sqrt(1.0/3)
	mx := []float64{0, 0.75, 0.75, 0, -0.75, -0.75}
	my := []float64{-0.5, -0.25, 0.25, 0.5, 0.25, -0.25}
	cx := []float64{-0.5, 0.5, 1., 0.5, -0.5, -1.}
	cy := []float64{-0.5, -0.5, 0., 0.5, 0.5, 0.}
	for i := range mx {
		mx[i] *= w3
		cx[i] *= w3
		my[i] *= size
		cy[i] *= size
	}
	c.size = size
	c.width3 = w3
	c.middleX, c.middleY = mx, my
	c.cornerX = [3][]float64{cx, {cx[2], cx[3], cx[4], cx[5]}, {cx[0], cx[1], cx[2], cx[5]}}
	c.cornerY = [3][]float64{cy, {cy[2], cy[3], cy[4], cy[5]}, {cy[0], cy[1], cy[2], cy[5]}}
	c.smallWidth = 0.05 * size
}

// centerPos returns the SVG coordinates of the center of a board position.
func (c *Canvas) centerPos(posx, posy float64) (float64, float64) {
	x := c.size + 1.5*c.width3*(posx-0.5)
	y := c.size * (posy + 0.5)
	if perl.Mod(int(pint(posx)), 2) == 0 {
		y += 0.5 * c.size
	}
	return x, y
}

func (c *Canvas) cp(x, y int) (float64, float64) { return c.centerPos(float64(x), float64(y)) }

// toPos is to_position for a direction that may be "M" (stay).
func toPos(x, y int, dir string, length int) (int, int) {
	if dir == "M" || dir == "" && false {
		return x, y
	}
	return hexgrid.ToPosition(x, y, perl.Int(dir), length)
}

func m6(d int) int { return perl.Mod(d, 6) }

// Green tells whether position (x, y) is a green position of a base plate;
// the others are white.
func Green(x, y int) bool {
	if x%2 != 0 {
		return y%5 == 1
	}
	return y%5 == 3
}

// Board draws the base plates with coordinate labels (gravi's board).
func (c *Canvas) Board(boardY, boardX int, fill bool, excl [][2]int, text string) {
	size := math.Trunc(math.Min(c.ScreenX/float64(6*boardX+1), c.ScreenY/float64(5*boardY+3)))
	c.SetSize(size)
	scale := []float64{1., 14. / 15., 0.5}
	hgy := []*Element{
		c.svg().Add("g", Attrs{"id": "board_hex_gy0,", "stroke": "none", "fill": "url(#gray_yminus)"}),
		c.svg().Add("g", Attrs{"id": "board_hex_gy1,", "stroke": "none", "fill": "url(#gray_plus)"}),
		c.svg().Add("g", Attrs{"id": "board_hex_gy2,", "stroke": "none", "fill": "white"}),
	}
	hgn := []*Element{
		c.svg().Add("g", Attrs{"id": "board_hex_gn0,", "stroke": "none", "fill": "url(#green_yminus)"}),
		c.svg().Add("g", Attrs{"id": "board_hex_gn1,", "stroke": "none", "fill": "url(#green_yplus)"}),
		c.svg().Add("g", Attrs{"id": "board_hex_gn2,", "stroke": "none", "fill": "white"}),
	}
	tg := c.svg().Add("g", Attrs{"id": "board_txt", "font-family": "Arial", "text-anchor": "middle"})
	for x := 1; x <= 6*boardX; x++ {
		y := 0.0
		if x%2 == 0 {
			y = -0.5
		}
		xx := x
		if c.Relative {
			xx = (x-1)%6 + 1
		}
		chr := strconv.Itoa(xx)
		if xx >= 10 {
			chr = string(rune(x + 87))
		}
		if !fill {
			c.putText(float64(x), y, chr, nil, tg)
		}
	}
	for y := 1; y <= 5*boardY; y++ {
		yy := y
		if c.Relative {
			yy = (y-1)%5 + 1
		}
		chr := strconv.Itoa(yy)
		if yy >= 10 {
			chr = string(rune(y + 87))
		}
		if !fill {
			c.putText(0, float64(y), chr, nil, tg)
			c.putText(float64(6*boardX+1), float64(y), chr, nil, tg)
		}
	}
	if text != "" {
		c.putText(float64(3*boardX), float64(5*boardY)+0.5, text, nil, tg)
	}
	for lay := 0; lay < 3; lay++ {
		for x := 1; x <= 6*boardX; x++ {
			for y := 0; y <= 5*boardY; y++ {
				shape := 0
				s := hgy[lay]
				if Green(x, y) {
					s = hgn[lay]
				}
				if x%2 != 0 {
					if y == 0 {
						continue
					}
				} else {
					if y == 0 {
						shape = 1
					}
					if y == 5*boardY {
						shape = 2
					}
				}
				c.putHexagon2(x, y, scale[lay], s, shape)
				if fill && shape == 0 {
					c.putText(float64(x), float64(y), hexgrid.Num2Pos(x, y, c.Relative, true), nil, tg)
				}
			}
		}
	}
	for _, e := range excl {
		x, y := 6*e[0], 5*e[1]
		x0, y0 := c.cp(x-5, y-4)
		x1, y1 := c.cp(x, y)
		x0, y0 = x0-c.width3, y0-0.5*c.size
		x1 = x1 + c.width3
		if e[0] > 1 {
			x0 += 0.1 * c.size
		}
		if e[0] < boardX {
			x1 -= 0.1 * c.size
		}
		pts := fmt.Sprintf("%s,%s %s,%s %s,%s %s,%s ", f1(x0), f1(y0), f1(x0), f1(y1), f1(x1), f1(y1), f1(x1), f1(y0))
		c.svg().Add("polygon", Attrs{"points": pts, "style": Style("fill", "white", "stroke", "none"), "class": "tile"})
	}
}

func (c *Canvas) putHexagon2(posx, posy int, rel float64, g *Element, shape int) {
	if shape > 2 {
		shape = 0
	}
	x, y := c.cp(posx, posy)
	var pts strings.Builder
	for i := range c.cornerX[shape] {
		fmt.Fprintf(&pts, "%s,%s ", n(pint(x+rel*c.cornerX[shape][i])), n(pint(y+rel*c.cornerY[shape][i])))
	}
	g.Add("polygon", Attrs{"points": pts.String()})
}

// putText writes text centered at a position; attrs with an empty value are removed.
func (c *Canvas) putText(posx, posy float64, text string, attrs Attrs, g *Element) {
	x, y := c.centerPos(posx, posy)
	if g == nil {
		g = c.svg()
	}
	rel := math.Min(c.ScreenX, c.ScreenY) / 600
	y += 5 * rel
	a := Attrs{"font-size": n(12 * rel)}
	for k, v := range attrs {
		a[k] = v
		if !perl.True(v) {
			delete(a, k)
		}
	}
	a["x"] = n(pint(x))
	a["y"] = n(pint(y))
	g.Add("text", a).RawData(textEscaper.Replace(text))
}

// textEscaper escapes the characters XML does not allow in text. It leaves
// other characters as they are, like gravi does with its direction arrows.
var textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// Tile draws one element (gravi's draw_tile).
func (c *Canvas) Tile(elem string, x, y, z int, orient, detail catalog.Val) {
	o := perl.Int(orient.S)
	switch elem {
	case "A":
		c.putStart(x, y, o)
	case "Z":
		c.putLanding(x, y, o)
	case "xS":
		c.putSpinner(x, y)
	case "M":
		c.putCannon(x, y, o)
	case "K", "Q":
		c.putHexagon(x, y, 0, "", 0, 0)
		c.putThroughLine(x, y, o, 0.3)
		c.putThroughLine(x, y, o+3, 0.3)
		c.putText(float64(x), float64(y), elem, Attrs{"class": "text"}, nil)
	case "xA":
		c.putZipline(x, y, (o+3)%6)
	case "xZ":
		c.putZipline(x, y, o)
	case "H":
		c.putHammer(x, y, o)
	case "J":
		c.putJumper(x, y, o)
	case "xH":
		c.putSpiral(x, y, o, perl.Int(detail.S))
	case "G":
		c.putCatcher(x, y, o)
	case "P":
		c.putSplash(x, y, o)
	case "N":
		c.putVolcano(x, y, o)
	case "D":
		c.putDrop(x, y, o)
	case "xB":
		c.putBridgeTile(x, y, o)
	case "xF":
		c.putLift(x, y, o, detail.S)
	case "xK":
		c.putCatapult(x, y, o)
	case "xQ":
		c.putLooptile(x, y, o)
	case "xT":
		c.putTipTube(x, y, o)
	case "xD":
		c.putDipper(x, y, o, detail.S)
	case "O":
		c.putCircle(x, y, 0.2, 0, 0, 0, nil)
	case "B":
		c.putHexagon(x, y, 1, "", 1, o)
	case "e":
		c.putCircle(x, y, 1./6., 0, 0, 0, nil)
		c.putThroughLine(x, y, o+3, catalog.TwoBy3)
	case "^", "=":
		c.putTransparentPlane(x, y, elem)
	case "1", "+", "L", "xL":
		color := "gray"
		if elem == "+" {
			color = "black"
		}
		c.putHexagon(x, y, .76, Style("fill", color), 0, 0)
		if strings.Contains(elem, "L") {
			c.putHexagon(x, y, .5, Style("fill", "url(#mygreen)"), 0, 0)
		}
	case "xG":
		c.putBasicTile(x, y, o)
	default:
		if elem == "E" && !perl.True(detail.S) {
			c.putHexagon(x, y, 1, "", 2, o)
			return
		}
		c.putTile(x, y, z, elem, o, detail.S)
	}
}

var tileParts = map[string]string{
	"Straight Tile": "I0", "C": "a1A0", "wC": "a1A0", "I": "H0I0", "S": "A0A2S0", "T": "H0A0",
	"U": "H0A0A2S0", "V": "I0C0I3C1", "W": "A0I0A2", "wW": "A0I0A2", "X": "I0I1", "wX": "I0I1",
	"wJ": "I0I1", "Y": "A0A2", "wY": "A0A2", "wB": "a0a2a4", "xC": "a0a2a4", "xI": "a1I0a4",
	"xV": "I0I2I4C0C1", "wD": "a4A3", "xW": "A0I0A3", "xX": "I0I2I4", "xY": "A0I0a1", "yI": "A1I0",
	"yW": "A2I0A5", "yX": "A0A1a2", "yY": "A2I0a4", "yC": "A0A3", "wA": "A0A3",
}

func (c *Canvas) putTile(x, y, z int, elem string, orientIn int, detail string) {
	thickness := 1 / 6.
	c.putHexagon(x, y, 0, "", 0, 0)
	parts, ok := tileParts[elem]
	if !ok {
		parts = "T0"
	}
	for i := 0; i+1 < len(parts); i += 2 {
		typ := parts[i]
		o2 := int(parts[i+1] - '0')
		orient := (orientIn + o2) % 6
		switch typ {
		case 'a':
			c.putArc(x, y, 1, orient)
		case 'A':
			c.putArc(x, y, 2, orient)
		case 'C':
			r := 0.0
			var style map[string]string
			if o2 == 0 {
				r = 0.5 - thickness
			}
			if o2 == 1 {
				r = 7. / 60
				style = map[string]string{"fill": "#d5d5d5"}
			}
			c.putCircle(x, y, r, 0, 0, 0, style)
		case 'I':
			frac := 0.0
			if elem == "V" || elem == "xV" {
				frac = thickness
			}
			c.putThroughLine(x, y, orient, frac)
		case 'S':
			scale := 0.0
			if elem == "U" {
				scale = catalog.TwoBy3
			}
			c.putLever(x, y, z, orient, detail, scale)
		case 'T':
			c.putText(float64(x), float64(y), elem, Attrs{"class": "text"}, nil)
		case 'H':
			c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)", "fill-opacity", "0.8"), 0, 0)
		}
	}
	if strings.HasPrefix(elem, "w") {
		c.putText(float64(x), float64(y), catalog.DirChr[m6(orientIn)], Attrs{"class": "text"}, nil)
	}
}

// Rail draws a rail or wall from (x1,y1) to (x2,y2) (gravi's draw_rail).
func (c *Canvas) Rail(elem string, x1, y1, x2, y2, dir int, detail catalog.Val) {
	if !c.railStyled {
		w := "stroke-width: " + n(c.smallWidth)
		w2 := "stroke-width: " + n(3*c.smallWidth)
		c.svg().Add("style", nil).CData("line.rail {stroke: black; " + w + "}")
		c.svg().Add("style", nil).CData("line.wall {stroke: lightblue; " + w2 + "}")
		c.railStyled = true
	}
	class := "rail"
	switch elem {
	case "c", "d":
		inc := 1
		if elem == "c" {
			inc = -1
		}
		xc, yc := hexgrid.ToPosition(x1, y1, dir+3+inc, 1)
		c.putArc(xc, yc, 2, dir-inc-2)
		return
	case "xt":
		d := perl.Int(detail.S)
		xc, yc := hexgrid.ToPosition(x1, y1, d+3, 1)
		dx1, dy1 := c.middleX[m6(d)], c.middleY[m6(d)]
		xm, ym := c.cp(xc, yc)
		dx2, dy2 := c.middleX[m6(dir)], c.middleY[m6(dir)]
		xm, _ = strconv.ParseFloat(f1(xm), 64)
		ym, _ = strconv.ParseFloat(f1(ym), 64)
		c.svg().Add("line", Attrs{"x1": n(pint(xm + dx1)), "y1": n(pint(ym + dy1)), "x2": n(pint(xm)), "y2": n(pint(ym)), "class": class})
		c.svg().Add("line", Attrs{"x1": n(pint(xm)), "y1": n(pint(ym)), "x2": n(pint(xm - dx2)), "y2": n(pint(ym - dy2)), "class": class})
		return
	}
	fx1, fy1 := c.cp(x1, y1)
	dx, dy := c.middleX[m6(dir)], c.middleY[m6(dir)]
	fx2, fy2 := c.cp(x2, y2)
	if regexp.MustCompile(`x[sml]`).MatchString(elem) {
		class = "wall"
	}
	if elem == "t" {
		fx1 = fx1 + 2.5*dx
		fy1 = fy1 + 2.5*dy
	}
	r := func(f float64) float64 { v, _ := strconv.ParseFloat(f1(f), 64); return v }
	fx1, fy1, fx2, fy2 = r(fx1), r(fy1), r(fx2), r(fy2)
	c.svg().Add("line", Attrs{"x1": n(pint(fx1 - dx)), "y1": n(pint(fy1 - dy)), "x2": n(pint(fx2 + dx)), "y2": n(pint(fy2 + dy)), "class": class})
}

// putHexagon draws a hexagon; shape 1 is a balcony, shape 2 a double balcony.
func (c *Canvas) putHexagon(posx, posy int, rel float64, style string, shape, orient int) {
	x, y := c.cp(posx, posy)
	if rel == 0 {
		rel = 1.
	}
	if shape != 0 {
		rel = 0.75
	}
	rel2 := 0.5
	if style == "" {
		if shape != 0 {
			style = Style("stroke", "lightblue", "fill", "lightblue", "opacity", "0.50")
		} else {
			style = Style("fill", "white")
		}
	}
	dy := 0.5 * rel * c.size
	dx := rel * c.width3
	dx2 := 0.5 * dx
	mx := x - dx2
	my := y + dy
	single := n(dx2) + ",-" + n(dy) + " l-" + n(dx2) + ",-" + n(dy)
	double := n(-dx)
	sw := c.smallWidth
	if shape == 1 {
		dx3 := dx2 - sw
		dy3 := dy - 2*sw
		dlx := dx + sw
		dly := 4 * sw
		single = n(dx3) + " -" + n(dy3) + " l" + n(dlx) + " 0 l0 -" + n(dly) + " l-" + n(dlx) + " 0 l-" + n(dx3) + " -" + n(dy3)
	} else if shape == 2 {
		dx3 := dx2 - 2*sw
		dy3 := c.size * (1 - 0.95*rel)
		double = "-" + n(dx3) + " 0 l0 -" + n(dy3) + " l" + n(dx3) + " 0 l" + n(dx2) + " -" + n(dy) + " l-" + n(dx2) + " -" + n(dy) + " l-" + n(dx) + " 0\n\t\t\tl-" +
			n(dx2) + " " + n(dy) + " l" + n(dx2) + " " + n(dy) + " l" + n(dx3) + " 0 l0 " + n(dy3) + " l-" + n(dx3)
	}
	hex := "M" + n(mx) + " " + n(my) + " l" + n(dx) + " 0 l" + single + " l" + double + " 0 l-" + n(dx2) + " " + n(dy) + " Z"
	attrs := Attrs{}
	angle := 60 * orient
	if shape != 0 {
		dy = 0.5 * rel2 * c.size
		dx = rel2 * c.width3
		dx2 = 0.5 * dx
		mx = x - dx2
		my = y - dy
		hole := func() string {
			return " M" + n(mx) + " " + n(my) + " l" + n(dx) + " 0 l" + n(dx2) + " " + n(dy) + " l-" + n(dx2) + " " + n(dy) + " l-" + n(dx) + " 0 l-" + n(dx2) + " -" + n(dy) + " Z"
		}
		hex += hole()
		my -= c.size
		if shape == 2 {
			hex += hole()
		}
		if shape == 1 {
			angle = 60 * ((orient + 5) % 6)
		}
		xs, ys := f1(x), f1(y)
		x, _ = strconv.ParseFloat(xs, 64)
		y, _ = strconv.ParseFloat(ys, 64)
		attrs["transform"] = "rotate(" + strconv.Itoa(angle) + ", " + xs + ", " + ys + ")"
	}
	hex = trunc(hex)
	attrs["d"] = hex
	attrs["style"] = style
	attrs["class"] = "tile"
	c.svg().Add("path", attrs)
	if shape == 1 {
		mx = x + 1.5*c.width3 - 1.5*sw
		my = y - 1.5*sw
		dlx := 0.37 * c.size
		dlx2 := sw
		dly := 3 * dlx2
		dly2 := 0.5 * dly
		clip := "M" + n(mx) + " " + n(my) + " l0 " + n(dly) + " l-" + n(dlx) + " 0 l-" + n(dlx2) + " -" + n(dly2) + " l" + n(dlx2) + " -" + n(dly2) + " Z"
		clip = trunc(clip)
		a := Attrs{"d": clip, "style": Style("stroke", "url(#mygreen)", "fill", "url(#mygreen)"), "class": "tile"}
		if t, ok := attrs["transform"]; ok {
			a["transform"] = t
		}
		c.svg().Add("path", a)
	}
}

func (c *Canvas) putArc(posx, posy, size, orient int) {
	x, y := c.cp(posx, posy)
	r := 0.5 * c.width3
	if size == 2 {
		r += c.width3
		orient += 4
	}
	x1 := x + c.middleX[m6(orient)]
	y1 := y + c.middleY[m6(orient)]
	x2 := x + c.middleX[m6(size+orient)]
	y2 := y + c.middleY[m6(size+orient)]
	c.svg().Add("path", Attrs{"d": fmt.Sprintf("M%s %s A%s %s 0 0 0 %s %s", f1(x1), f1(y1), f1(r), f1(r), f1(x2), f1(y2)), "class": "tile"})
}

// putCircle draws a circle; offX/offY move it relative to direction dir.
func (c *Canvas) putCircle(xm, ym int, r, offX, offY float64, dir int, styleIn map[string]string) {
	x, y := c.cp(xm, ym)
	if offX != 0 || offY != 0 {
		x1, y1 := c.cp(hexgrid.ToPosition(xm, ym, dir, 1))
		dx, dy := x1-x, y1-y
		x, y = x-offY*dx-offX*dy, y-offY*dy+offX*dx
	}
	style := map[string]string{"stroke": "black", "fill": "none"}
	for k, v := range styleIn {
		style[k] = v
	}
	r *= c.size
	c.svg().Add("circle", Attrs{"cx": f1(x), "cy": f1(y), "r": f1(r), "style": StyleMap(style)})
}

func (c *Canvas) putThroughLine(posx, posy, orient int, fraction float64) {
	x, y := c.cp(posx, posy)
	dx := c.middleX[m6(orient)]
	dy := c.middleY[m6(orient)]
	x1, x2, y1, y2 := x+dx, x-dx, y+dy, y-dy
	if fraction != 0 {
		x2 = x1 + (x2-x1)*fraction
		y2 = y1 + (y2-y1)*fraction
	}
	c.svg().Add("line", Attrs{"x1": f1(x1), "y1": f1(y1), "x2": f1(x2), "y2": f1(y2), "class": "tile"})
}

func (c *Canvas) putTransparentPlane(posx, posy int, elem string) {
	num := 3
	if elem == "=" {
		num = 2
	}
	x0, y0 := c.cp(posx, posy)
	dy := c.size / 2.
	small := 0.46
	dx2 := dy / math.Sqrt(3)
	dx := 2 * dx2
	ldx := small * dx
	ldx2 := small * dx2
	ldy := small * dy
	m0x := x0 - dx2
	m0y := y0 + float64(2*num-1)*dy
	m1x := m0x + (dx2 - ldx2)
	m1y := m0y - 2*dy + ldy
	offX := dx + dx2
	smallhex := "l" + n(ldx) + " 0 l" + n(ldx2) + " " + n(ldy) + " l-" + n(ldx2) + " " + n(ldy) + " l-" + n(ldx) + " 0 l-" + n(ldx2) + " -" + n(ldy) + " Z"
	holes := ""
	if elem == "^" {
		for x := -2; x <= 2; x++ {
			for yy := 0; yy <= 4; yy++ {
				mx := m1x + float64(x)*offX
				extra := 0.0
				if abs(x) == 1 {
					extra = dy
				}
				my := m1y - 2*float64(yy)*dy + extra
				if (abs(x) >= 1 && yy == 0) || (abs(x) == 2 && yy == 4) {
					continue
				}
				holes += " M" + n(mx) + " " + n(my) + " " + smallhex
			}
		}
	} else {
		for x := -1; x <= 1; x++ {
			for yy := 0; yy <= 2; yy++ {
				mx := m1x + float64(x)*offX
				extra := 0.0
				if abs(x) == 1 {
					extra = dy
				}
				my := m1y - 2*float64(yy)*dy + extra
				if x != 0 && yy == 0 {
					continue
				}
				holes += " M" + n(mx) + " " + n(my) + " " + smallhex
			}
		}
	}
	rep := func(s string, k int) string { return strings.Repeat(s, k) }
	plane := rep("l"+n(dx)+",0 l"+n(dx2)+" -"+n(dy)+" ", num)
	plane += rep("l-"+n(dx2)+" -"+n(dy)+" l"+n(dx2)+" -"+n(dy)+" ", num-1)
	plane += rep("l-"+n(dx2)+" -"+n(dy)+" l-"+n(dx)+" 0 ", num)
	plane += rep("l-"+n(dx2)+" "+n(dy)+" l-"+n(dx)+" 0 ", num-1)
	plane += rep("l-"+n(dx2)+" "+n(dy)+" l"+n(dx2)+" "+n(dy)+" ", num)
	plane += rep("l"+n(dx)+",0 l"+n(dx2)+","+n(dy)+" ", num-1)
	plane = trunc(plane)
	holes = trunc(holes)
	c.svg().Add("path", Attrs{"d": "M" + n(m0x) + " " + n(m0y) + " " + plane + " Z" + holes,
		"style": Style("stroke", "lightblue", "fill", "lightblue", "opacity", "0.5")})
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func (c *Canvas) putLever(x, y, z, orient int, detail string, scale float64) {
	if scale == 0 {
		scale = 1.
	}
	xc, yc := float64(x), float64(y)-0.3*scale
	xl, yl := c.centerPos(xc, yc)
	f := c.size / 600. * scale
	q, lg, r, ly, lx := 50*f, 45*f, 22.5*f, 375*f, 10*f
	q2 := 2 * q
	q4 := 2 * q2
	lg2 := 2 * lg
	l0x := xl - lg2 - q2
	l0y := yl - math.Sqrt(0.8*math.Pow(r, 2))
	l1y := yl + math.Sqrt(0.8*math.Pow(r, 2))
	l2x := xl + q2 + lg2
	dxBez := q2 + lg2 - 0.5*lx
	dyBez := ly - q
	angle := 60 * ((orient + 3) % 6)
	rot := 0
	if perl.True(detail) {
		rot = -15
		if detail == "+" {
			rot = 15
		}
	}
	xm, ym := c.cp(x, y)
	g := c.svg().Add("g", Attrs{"id": "lever" + strconv.Itoa(x) + strconv.Itoa(y) + strconv.Itoa(z),
		"style": Style("fill", "url(#mygreen)"), "transform": "rotate(" + strconv.Itoa(angle) + ", " + n(xm) + ", " + n(ym) + ")"})
	d := "M" + n(l0x) + " " + n(l1y) + " A" + n(r) + " " + n(r) + " 0 0 1 " + n(l0x) + " " + n(l0y) + " l" + n(lg2) + " -" + n(lg) +
		"\n\t\tq" + n(q2) + " -" + n(q) + " " + n(q4) + " 0 l" + n(lg2) + " " + n(lg) + " A" + n(r) + " " + n(r) + " 0 0 1 " + n(l2x) + " " + n(l1y) +
		"\n\t\tc-" + n(dxBez) + " " + n(q) + " -" + n(dxBez) + " " + n(yc) + " -" + n(dxBez) + " " + n(ly) + " l-" + n(lx) + " 0" +
		"\n\t\tc0 -" + n(ly) + " -" + n(q2) + " -" + n(dyBez) + " -" + n(dxBez) + " -" + n(ly)
	g.Add("path", Attrs{"d": d, "transform": "rotate(" + strconv.Itoa(rot) + ", " + n(xm) + ", " + n(l1y) + ")"})
}

func (c *Canvas) putLooptile(x, y, orient int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	dy0 := 0.1
	dx0 := -dy0 / math.Sqrt(3)
	c.putCircle(x, y, 1/3., dx0, dy0, orient, nil)
	c.putThroughLine(x, y, orient, 0.275)
	c.putThroughLine(x, y, orient+1, 0.275)
}

func (c *Canvas) putZipline(x, y, dir int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	r := 0.05
	c.putThroughLine(x, y, dir, 0.7)
	c.putMiddleBar(x, y, dir, r, 2/3.+r, "", "", false)
	c.putCircle(x, y, r, 0, 0.3, dir, nil)
}

func (c *Canvas) putHammer(x, y, orient int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	style := Style("stroke", "lightgray", "stroke-width", n(0.03*c.size))
	c.putArrows(x, y, orient, 1/12., 1/16., style)
	c.putCircle(x, y, 1/3., 0, 0, 0, nil)
	c.putMarble(float64(x), float64(y), 0, 0, strconv.Itoa(orient), "S", 0.125, -1)
	twoThirds := 2 / 3.
	c.putMiddleBar(x, y, orient, 0.05, twoThirds+0.05, "", "", false)
	c.putMiddleBar(x, y, orient, 0.075, 1/3., "url(#mygreen)", "", false)
	c.putMiddleBar(x, y, orient, 0.025, 1/6., "url(#mygreen)", "", false)
	c.putThroughLine(x, y, orient, 1/6.)
	c.putThroughLine(x, y, orient+3, 1/6.)
}

func (c *Canvas) putJumper(x, y, dir int) {
	c.putHexagon(x, y, 1, Style("fill", "url(#mygreen)"), 0, 0)
	style := Style("stroke", "white", "stroke-width", n(0.07*c.size))
	c.putArrows(x, y, dir, 0.23, 0.1, style)
	c.putMiddleBar(x, y, dir, 0.125, 1, "", "none", true)
	c.putThroughLine(x, y, dir, 1.)
}

func (c *Canvas) putArrows(x, y, dir int, offset, size float64, style string) {
	x1, y1 := c.cp(x, y)
	d2 := (dir + 2) % 6
	cx, cy := 2*c.cornerX[0][d2], 2*c.cornerY[0][d2]
	dx, dy := size*cx, size*cy
	xd, yd := 0.67*size*cy, -0.67*size*cx
	for _, i := range []float64{-1., 0.5, 2.} {
		for _, j := range []float64{-1, 1} {
			xa, ya := x1+j*cx*offset+i*dy+dx-xd, y1+j*cy*offset+dy-yd-i*dx
			dx1, dy1 := xd-dx, yd-dy
			dx2, dy2 := -dx-xd, -dy-yd
			dx3, dy3 := -dx2, -dy2
			s := fmt.Sprintf("M%s %s l%s %s l%s %s l%s %s", f1(xa), f1(ya), f1(dx1), f1(dy1), f1(dx2), f1(dy2), f1(dx3), f1(dy3))
			c.svg().Add("path", Attrs{"d": s, "style": style})
		}
	}
}

func (c *Canvas) putCannon(x, y, orient int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putHexagon(x, y, 0.6, Style("fill", "url(#mygreen)"), 0, 0)
	c.putThroughLine(x, y, orient, 0.2)
	c.putThroughLine(x, y, orient+3, 0.2)
	c.putMiddleBar(x, y, orient, catalog.RBall, 0.8, "", "none", false)
}

func (c *Canvas) putMiddleBar(x, y, dir int, offset, length float64, fill, stroke string, rot90 bool) {
	if fill == "" {
		fill = "white"
	}
	if stroke == "" {
		stroke = "black"
	}
	x1, y1 := c.cp(x, y)
	d2 := m6(dir + 2)
	cx, cy := 2*c.cornerX[0][d2], 2*c.cornerY[0][d2]
	if rot90 {
		cx, cy = 2*c.middleX[m6(dir)], 2*c.middleY[m6(dir)]
	}
	dx, dy := length*cx, length*cy
	xd, yd := 2*offset*cy, -2*offset*cx
	xl, yl := x1-dx/2-xd/2, y1-dy/2-yd/2
	// Perl multiplies integral values as integers, so an integral length times
	// a zero direction component gives an integer 0 whose negation is not -0.
	dxm, dym := -dx, -dy
	if length == math.Trunc(length) {
		if dx == 0 {
			dxm = 0
		}
		if dy == 0 {
			dym = 0
		}
	}
	s := fmt.Sprintf("M%s %s l%s %s l%s %s l%s %s l%s %s Z", f1(xl), f1(yl), f1(xd), f1(yd), f1(dx), f1(dy), f1(-xd), f1(-yd), f1(dxm), f1(dym))
	c.svg().Add("path", Attrs{"d": s, "style": Style("fill", fill, "stroke", stroke)})
}

func (c *Canvas) putArcOrBezier(xm, ym, dir int, offset, length, r float64, closed, bezier bool) {
	dir = m6(dir)
	d2 := (dir + 2) % 6
	z := ""
	if closed {
		z = "z"
	}
	x, y := c.cp(xm, ym)
	dx1 := offset * c.middleX[dir]
	dy1 := offset * c.middleY[dir]
	x, y = x+dx1, y+dy1
	dx := length * c.cornerX[0][d2]
	dy := length * c.cornerY[0][d2]
	x1, y1 := x-dx, y-dy
	x2, y2 := x+dx, y+dy
	if bezier {
		dq1 := (x2+x1)/2. - r*dx1
		dq2 := (y2+y1)/2. - r*dy1
		c.svg().Add("path", Attrs{"d": fmt.Sprintf("M%s %s Q%s %s %s %s %s", f1(x1), f1(y1), f1(dq1), f1(dq2), f1(x2), f1(y2), z), "class": "tile"})
		return
	}
	r *= c.size
	c.svg().Add("path", Attrs{"d": fmt.Sprintf("M%s %s A%s %s 0 0 0 %s %s %s", f1(x1), f1(y1), f1(r), f1(r), f1(x2), f1(y2), z), "class": "tile"})
}

// incString is Perl's magic string increment for ids like marble009.
func incString(s string) string {
	b := []byte(s)
	for i := len(b) - 1; i >= 0; i-- {
		switch {
		case b[i] >= '0' && b[i] < '9', b[i] >= 'a' && b[i] < 'z', b[i] >= 'A' && b[i] < 'Z':
			b[i]++
			return string(b)
		case b[i] == '9':
			b[i] = '0'
		case b[i] == 'z':
			b[i] = 'a'
		case b[i] == 'Z':
			b[i] = 'A'
		default:
			return string(b)
		}
	}
	return "1" + string(b)
}

// putMarble draws a marble; with id >= 0 it is grouped for animation.
func (c *Canvas) putMarble(xm, ym, offX, offY float64, dir, color string, r float64, id int) *Element {
	mID := c.marbleID
	if id >= 0 {
		mID = "radial" + strconv.Itoa(id)
	}
	if !perl.True(color) {
		color = "S"
	}
	color = catalog.SRGB[color]
	if r == 0 {
		r = catalog.RBall
	}
	r *= c.size
	x, y := c.centerPos(xm, ym)
	if offX != 0 || offY != 0 {
		tx, ty := toPos(int(xm), int(ym), dir, 1)
		x1, y1 := c.cp(tx, ty)
		dx, dy := x1-x, y1-y
		x, y = x+offY*dx-offX*dy, y+offY*dy+offX*dx
	}
	xs, ys, rs := f1(x), f1(y), f1(r)
	xr, _ := strconv.ParseFloat(xs, 64)
	yr, _ := strconv.ParseFloat(ys, 64)
	rr, _ := strconv.ParseFloat(rs, 64)
	g := c.svg()
	if id >= 0 {
		g = c.svg().Add("g", Attrs{"id": "marble" + strconv.Itoa(id)})
	}
	g.Add("circle", Attrs{"cx": xs, "cy": ys, "r": rs, "style": Style("fill", color)})
	t := g.Add("radialGradient", Attrs{"id": mID, "gradientUnits": "userSpaceOnUse", "cx": xs, "cy": ys, "r": rs,
		"fy": n(yr - 0.4*rr), "fx": n(xr - 0.4*rr)})
	t.Add("stop", Attrs{"style": Style("stop-color", "#fff")})
	t.Add("stop", Attrs{"style": Style("stop-color", "#fff"), "stop-opacity": "0", "offset": "0.25"})
	t.Add("stop", Attrs{"style": Style("stop-color", "#000"), "stop-opacity": "0", "offset": "0.25"})
	t.Add("stop", Attrs{"style": Style("stop-color", "#000"), "stop-opacity": "0.7", "offset": "1"})
	g.Add("circle", Attrs{"cx": xs, "cy": ys, "r": rs, "style": Style("fill", "url(#"+mID+")")})
	if id < 0 {
		c.marbleID = incString(mID)
	}
	return g
}

func (c *Canvas) putBridgeTile(x, y, orient int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putThroughLine(x, y, orient, 1)
	for _, o := range [][2]float64{{-0.2, -0.3}, {0.2, -0.3}} {
		c.putMarble(float64(x), float64(y), o[0], o[1], strconv.Itoa(orient), "", 0, -1)
	}
}

func (c *Canvas) putCatapult(x, y, orient int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putThroughLine(x, y, orient, 0.3)
	c.putThroughLine(x, y, orient+3, 0.3)
	for _, o := range [][2]float64{{-0.2, -0.3}, {-0.2, 0.3}, {0.2, -0.3}, {0.2, 0.3}} {
		c.putMarble(float64(x), float64(y), o[0], o[1], strconv.Itoa(orient), "", 0, -1)
	}
	c.putText(float64(x), float64(y), "xK", Attrs{"class": "text"}, nil)
}

func (c *Canvas) putLift(x, y, orient int, detail string) {
	rTube := 0.14
	rBtn := 0.1 * c.size
	offBtn := 0.36
	out := orient
	if m := regexp.MustCompile(`([a-f])`).FindStringSubmatch(detail); m != nil {
		out = int(m[1][0]) - 97
	}
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putCircle(x, y, rTube, 0, 0, 0, nil)
	c.putThroughLine(x, y, orient, 0.5-rTube)
	c.putThroughLine(x, y, out, 0.5-rTube)
	cx, cy := c.cp(x, y)
	cx += 2 * offBtn * c.cornerX[0][(orient+5)%6]
	cy += 2 * offBtn * c.cornerY[0][(orient+5)%6]
	c.svg().Add("circle", Attrs{"cx": n(cx), "cy": n(cy), "r": n(rBtn), "style": Style("fill", "url(#mygreen)")})
}

func (c *Canvas) putDipper(x, y, orient int, detail string) {
	c.putHexagon(x, y, 0, "", 0, 0)
	length := 0.25
	r := 0.7 * c.width3
	xc, yc := c.cp(x, y)
	dx := c.middleX[m6(orient-1)]
	dy := c.middleY[m6(orient-1)]
	x1, x2, y1, y2 := xc+dx, xc-dx, yc+dy, yc-dy
	x2 = x1 + (x2-x1)*length
	y2 = y1 + (y2-y1)*length
	x3 := pint(xc + 0.5*c.middleX[m6(orient+3)])
	y3 := pint(yc + 0.5*c.middleY[m6(orient+3)])
	dx = c.middleX[m6(orient+1)]
	dy = c.middleY[m6(orient+1)]
	x4, x5, y4, y5 := xc+dx, xc-dx, yc+dy, yc-dy
	x5 = x4 + (x5-x4)*length
	y5 = y4 + (y5-y4)*length
	s := fmt.Sprintf("M%s %s L%s %s A%s %s 0 0 1 %s %s A%s %s 0 0 1 L%s %s L%s %s",
		f1(x1), f1(y1), f1(x2), f1(y2), f1(r), f1(r), f1(x3), f1(y3), f1(r), f1(r), f1(x5), f1(y5), f1(x4), f1(y4))
	c.svg().Add("path", Attrs{"d": s, "class": "tile"})
	c.putSmallLever(x, y, orient+3, detail)
}

func (c *Canvas) putSmallLever(x, y, orient int, detail string) {
	f := c.size / 600.
	r, short, long, shift := 65*f, 4*f, 380*f, 170*f
	sin45 := 1. / math.Sqrt(2.)
	x0, y0 := c.cp(x, y)
	x1, y1 := x0-r*sin45, y0+r*sin45-shift
	x2 := x0 + r*sin45
	y3 := y1 + r
	x4, y4 := x0+short/2., y1+long-r*(1+sin45)
	x5 := x0 - short/2.
	y5 := y4 - r
	angle := 60 * ((orient + 3) % 6)
	rot := 0
	if perl.True(detail) {
		rot = -15
		if detail == "+" {
			rot = 15
		}
	}
	g := c.svg().Add("g", Attrs{"id": "small lever" + strconv.Itoa(x) + strconv.Itoa(y), "style": Style("fill", "url(#mygreen)"),
		"transform": "rotate(" + strconv.Itoa(angle) + ", " + n(x0) + ", " + n(y0) + ")"})
	d := "M" + n(x1) + " " + n(y1) + " A" + n(r) + " " + n(r) + " 0 1 1 " + n(x2) + " " + n(y1) + " C" + n(x0) + " " + n(y3) + " " + n(x4) + " " + n(y4) + " " + n(x4) + " " + n(y4) +
		" L" + n(x5) + ", " + n(y4) + " C" + n(x5) + " " + n(y5) + " " + n(x0) + " " + n(y3) + " " + n(x1) + " " + n(y1)
	g.Add("path", Attrs{"d": d, "transform": "rotate(" + strconv.Itoa(rot) + ", " + n(x0) + ", " + n(y1) + ")"})
}

func (c *Canvas) putSpiral(x, y, orient, elems int) {
	thickness := 0.1
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putCircle(x, y, 0.5-thickness, 0, 0, 0, map[string]string{"fill": "url(#mygreen)"})
	c.putThroughLine(x, y, orient, thickness)
	in := m6(orient + 2*elems - 1)
	c.putThroughLine(x, y, in, thickness)
	xc, yc := c.cp(x, y)
	c.svg().Add("path", Attrs{"d": c.helixPath(xc, yc, (in+3)%6, elems, true), "class": "tile"})
}

func (c *Canvas) putTipTube(x, y, dir int) {
	c.putHexagon(x, y, 0, "", 0, 0)
	length := 0.67
	offset := 0.13
	style := map[string]string{"fill": "url(#mygreen)", "stroke": "none"}
	x1, y1 := c.cp(x, y)
	cx, cy := 2*c.middleX[m6(dir)], 2*c.middleY[m6(dir)]
	dx, dy := length*cx, length*cy
	xd, yd := 2*offset*cy, 2*offset*cx
	xl, yl := x1-dx/2-xd/2, y1-dy/2+yd/2
	// gravi negates yd after using it in a division, which turns an integral
	// value into a Perl integer: its negation is never -0
	nyd := -yd
	if yd == 0 {
		nyd = 0
	}
	s := fmt.Sprintf("M%s %s l%s %s l%s %s l%s %s l%s %s Z", f1(xl), f1(yl), f1(xd), f1(nyd), f1(dx), f1(dy), f1(-xd), f1(yd), f1(-dx), f1(-dy))
	c.svg().Add("path", Attrs{"d": s, "style": StyleMap(style)})
	c.putCircle(x, y, offset, 0., length/2, dir, style)
	c.putThroughLine(x, y, dir, 1./6.)
	c.putThroughLine(x, y, dir-1, 0.37)
}

func (c *Canvas) putBasicTile(x, y, orient int) {
	thickness := (1 - catalog.TwoBy3) / 2.
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "white"), 0, 0)
	c.putThroughLine(x, y, orient, thickness)
	c.putThroughLine(x, y, orient+2, thickness)
	c.putThroughLine(x, y, orient+4, thickness)
}

func (c *Canvas) putSpinner(x, y int) {
	thickness := (1 - catalog.TwoBy3) / 2.
	c.putHexagon(x, y, 0, "", 0, 0)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "white"), 0, 0)
	for o := 0; o < 6; o++ {
		c.putThroughLine(x, y, o, thickness)
	}
	c.putCircle(x, y, 0.4, 0, 0, 0, map[string]string{"fill": "url(#mygreen)"})
	c.putCircle(x, y, 0.1, 0, 0, 0, map[string]string{"fill": "url(#mygreen)"})
	cx, cy := c.cp(x, y)
	r := 7. / 60. * c.size
	x2, y2 := cx-r, cy-0.375*c.size
	x3, y3 := cx+r, cy-0.375*c.size
	style := Style("stroke", "black", "fill", "none")
	s := fmt.Sprintf("M%s %s A%s %s 0 0 0 %s %s", f1(x2), f1(y2), f1(r), f1(r), f1(x3), f1(y3))
	c.svg().Add("path", Attrs{"d": s, "style": style})
	for _, a := range []int{60, 120, 180, 240, 300} {
		c.svg().Add("path", Attrs{"d": s, "transform": "rotate(" + strconv.Itoa(a) + ", " + n(cx) + ", " + n(cy) + ")", "style": style})
	}
}

func (c *Canvas) putStart(x, y, orient int) {
	c.putBasicTile(x, y, orient)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	c.putCircle(x, y, 0.125, 0, 0, 0, nil)
	c.putCircle(x, y, 0.02, 0, 0, 0, map[string]string{"fill": "black"})
	sign := float64(1 - 2*(orient%2))
	cx, cy := c.cp(x, y)
	r := 7. / 60. * c.size
	x1, y1 := cx-sign*r, cy-sign*0.3*c.size
	x2, y2 := cx-sign*r, cy-sign*0.25*c.size
	x3, y3 := cx+sign*r, cy-sign*0.25*c.size
	x4, y4 := cx+sign*r, cy-sign*0.3*c.size
	s := fmt.Sprintf("M%s %s L%s %s A%s %s 0 0 0 %s %s L%s %s", f1(x1), f1(y1), f1(x2), f1(y2), f1(r), f1(r), f1(x3), f1(y3), f1(x4), f1(y4))
	c.svg().Add("path", Attrs{"d": s, "fill": "white"})
	c.svg().Add("path", Attrs{"d": s, "fill": "white", "transform": "rotate(120, " + n(cx) + ", " + n(cy) + ")"})
	c.svg().Add("path", Attrs{"d": s, "fill": "white", "transform": "rotate(240, " + n(cx) + ", " + n(cy) + ")"})
}

func (c *Canvas) putLanding(x, y, orient int) {
	c.putBasicTile(x, y, orient)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	c.putHexagon(x, y, 0.5, Style("fill", "none"), 0, 0)
}

func (c *Canvas) putDrop(x, y, orient int) {
	thickness := catalog.TwoBy3 / 2.
	c.putBasicTile(x, y, orient)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	c.putArcOrBezier(x, y, orient, thickness, 0.3, 3, true, true)
	c.putThroughLine(x, y, orient, thickness)
}

func (c *Canvas) putCatcher(x, y, orient int) {
	c.putBasicTile(x, y, orient)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	c.putArcOrBezier(x, y, orient, catalog.TwoBy3, 0.3, 2., true, true)
	c.putThroughLine(x, y, orient, 0.5)
}

func (c *Canvas) putVolcano(x, y, orient int) {
	c.putBasicTile(x, y, orient+1)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	for _, o := range []int{0, 2, 4} {
		c.putArcOrBezier(x, y, orient+o, -0.3, 0.22, 0.1, false, false)
	}
	c.putThroughLine(x, y, orient, 1/6.)
}

func (c *Canvas) putSplash(x, y, orient int) {
	c.putBasicTile(x, y, orient)
	c.putHexagon(x, y, catalog.TwoBy3, Style("fill", "url(#mygreen)"), 0, 0)
	for _, o := range []int{1, 3, 5} {
		c.putArcOrBezier(x, y, orient+o, catalog.TwoBy3, 1/3., 1/5., false, false)
	}
}

// TileParts returns how gravi draws the tracks of a tile: pairs of a part
// letter (a: small arc, A: large arc, I: straight line, C: circle, H: inner
// hexagon, S: lever) and a direction offset; empty for special tiles.
func TileParts(elem string) string { return tileParts[elem] }
