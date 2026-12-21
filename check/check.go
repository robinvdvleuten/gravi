// Package check adds physical checks that gravi does not do: marbles rolling
// uphill over rails, rails with a height difference outside their range,
// rails running through other tiles, tiles without head room under a
// transparent level, and marbles stepping down from one tile to the next.
//
// Heights are in gravi's units: a small height tile is 1 unit (5 mm), a large
// one 2 units. The dimensions below are assumptions, chosen so that none of
// the tested example runs shipped with gravi raise a finding; they are listed
// in the Assumptions variable so the report can show them.
package check

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// Dimensions used by the checks, in height units of 5 mm.
var (
	TileHeight   = 2.0 // a tile is about as thick as a large height tile
	MarbleHeight = 2.5 // marble diameter (12.5 mm)
	RailBelow    = 1.0 // rail structure below the marble track

	// Room between the bottom of a tile and the bottom of a transparent level
	// above it. These are the smallest values found in the tested example runs
	// shipped with gravi (wf_track6: curves with 5 units, wf_track1/3/6: catchers with 4).
	MinClearance        = 5.0
	MinClearanceCatcher = 4.0

	// Height a marble gains from the ramp of the launch pad and from the slope
	// inside a catcher, used when checking that a marble never ends higher than
	// it started.
	LaunchPadLift = 2.0
	CatcherLift   = 1.0
)

// Assumptions describes the dimensions in words.
var Assumptions = []string{
	"height unit = 5 mm (small height tile); large height tile = 2 units",
	"tile thickness = 2 units, marble diameter = 2.5 units, rail body 1 unit below the track",
	"room under a level: at least 5 units, 4 for a catcher (tightest tested examples)",
	"a marble from the launch pad can climb at most 2 units above the pad, from a catcher 1 unit",
}

// energy follows each marble: a marble that starts on a launch pad (or rolls
// out of a catcher) cannot get higher than where it started, because there is
// nothing to push it up. Climbs below that limit need speed and are reported
// as warnings. Marbles pushed by a cannon, hammer, splash or volcano are not checked.
func (c *checker) energy(s *sim.Sim) {
	pushers := map[string]bool{"M": true, "H": true, "P": true, "N": true, "xK": true, "F": true, "J": true, "xF": true, "yM": true, "zM": true}
	for id, p := range s.Paths {
		if len(p) < 2 {
			continue
		}
		limit := math.Inf(1)
		startSym := p[0].Sym
		if startSym == "A" || startSym == "kA" || startSym == "zA" {
			limit = p[0].Z + LaunchPadLift
		}
		for i := 1; i < len(p); i++ {
			pt := p[i]
			if pushers[pt.Sym] {
				limit = math.Inf(1)
			}
			if pt.Sym == "G" {
				limit = pt.Z + CatcherLift
			}
			if _, isRail := catalog.Rails[pt.Sym]; !isRail || pt.Sym == "e" || pt.Sym == "u" || pt.Sym == "v" {
				continue
			}
			from := p[i-1]
			if pt.Z <= from.Z {
				continue
			}
			color := ""
			if id < len(c.run.Marbles) {
				color = catalog.Colors[c.run.Marbles[id].Color] + " "
			}
			if pt.Z > limit {
				c.add(Error, "uphill", from.X, from.Y, "%smarble %d: %s from %s (height %s) to %s (height %s) goes up higher than the marble can come (at most %s)",
					color, id, name(pt.Sym), c.pos(from.X, from.Y), perl.FmtNum(from.Z), c.pos(pt.X, pt.Y), perl.FmtNum(pt.Z), perl.FmtNum(limit))
			} else {
				c.add(Info, "uphill", from.X, from.Y, "%smarble %d: %s from %s rolls %s units up to %s; it needs enough speed",
					color, id, name(pt.Sym), c.pos(from.X, from.Y), perl.FmtNum(pt.Z-from.Z), c.pos(pt.X, pt.Y))
			}
		}
	}
}

// steps finds marbles rolling from a tile straight onto the next tile one
// unit lower. gravi lets them, but real tiles next to each other must be
// equally high: the small step brakes or stops the marble. A height
// difference is bridged with a rail.
func (c *checker) steps(s *sim.Sim) {
	seen := map[[4]int]bool{}
	for _, p := range s.Paths {
		for i := 1; i < len(p); i++ {
			from, to := p[i-1], p[i]
			if _, ok := catalog.Rails[from.Sym]; ok {
				continue
			}
			if _, ok := catalog.Rails[to.Sym]; ok || from.Z-to.Z != 1 {
				continue
			}
			adjacent := false
			for d := 0; d < 6; d++ {
				if x, y := hexgrid.ToPosition(from.X, from.Y, d, 1); x == to.X && y == to.Y {
					adjacent = true
				}
			}
			k := [4]int{from.X, from.Y, to.X, to.Y}
			if !adjacent || seen[k] {
				continue
			}
			seen[k] = true
			c.add(Warning, "step", from.X, from.Y, "%s at %s (height %s) and %s at %s (height %s) are not equally high; use a rail between them",
				name(from.Sym), c.pos(from.X, from.Y), perl.FmtNum(from.Z), name(to.Sym), c.pos(to.X, to.Y), perl.FmtNum(to.Z))
		}
	}
}

// Severity of a finding.
type Severity int

const (
	Info Severity = iota
	Warning
	Error
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	}
	return "info"
}

// Finding is a problem found in a run.
type Finding struct {
	Severity Severity
	Code     string // uphill, rail-height, collision, headroom, step
	X, Y     int
	Message  string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s: %s", f.Severity, f.Message)
}

type tile struct {
	notation.Tile
	height bool // height tile, pillar or similar
}

type checker struct {
	run      *notation.Run
	relative bool
	byID     map[int]*tile
	at       map[[2]int][]*tile
	out      []Finding
}

func (c *checker) pos(x, y int) string { return hexgrid.Num2Pos(x, y, c.relative, false) }

func (c *checker) add(s Severity, code string, x, y int, format string, a ...interface{}) {
	c.out = append(c.out, Finding{s, code, x, y, fmt.Sprintf(format, a...)})
}

func name(sym string) string {
	if n, ok := catalog.Name(sym); ok {
		return n
	}
	return sym
}

// Run checks a run. The simulation (already run) tells in which direction
// marbles use the rails; it may be nil.
func Run(run *notation.Run, s *sim.Sim, relative bool) []Finding {
	c := &checker{run: run, relative: relative || run.SizeX > 35 || run.SizeY > 35,
		byID: map[int]*tile{}, at: map[[2]int][]*tile{}}
	for _, t := range run.Tiles {
		tt := &tile{Tile: t, height: notation.IsHeight(t.Elem)}
		c.byID[t.ID] = tt
		c.at[[2]int{t.X, t.Y}] = append(c.at[[2]int{t.X, t.Y}], tt)
	}
	c.rails()
	c.headroom()
	if s != nil {
		c.energy(s)
		c.steps(s)
	}
	sort.SliceStable(c.out, func(i, j int) bool { return c.out[i].Severity > c.out[j].Severity })
	return c.out
}

var straight = map[string]bool{"s": true, "m": true, "l": true, "a": true, "b": true, "g": true, "q": true, "u": true, "v": true}

func (c *checker) rails() {
	for _, r := range c.run.Rails {
		if !r.To.Def || r.Elem == "e" || r.Elem == "xb" || r.Elem == "xs" || r.Elem == "xm" || r.Elem == "xl" || r.Elem == "u" || r.Elem == "v" {
			continue
		}
		t1, t2 := c.byID[r.From], c.byID[perl.Int(r.To.S)]
		if t1 == nil || t2 == nil {
			continue
		}
		z1, z2 := notation.RailEnds(t1.Tile, t2.Tile, r)
		spec := catalog.Rails[r.Elem]
		diff := math.Abs(z1 - z2)
		if spec.ZMax > 0 && (diff < float64(spec.ZMin) || diff > float64(spec.ZMax)) {
			c.add(Warning, "rail-height", t1.X, t1.Y, "%s from %s to %s has a height difference of %s units, outside its range %d..%d",
				name(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), perl.FmtNum(diff), spec.ZMin, spec.ZMax)
		}
		if !straight[r.Elem] || spec.Length < 2 {
			continue
		}
		// positions the rail passes over
		for k := 1; k < spec.Length; k++ {
			x, y := hexgrid.ToPosition(t1.X, t1.Y, r.Dir, k)
			zr := z1 + (z2-z1)*float64(k)/float64(spec.Length)
			bottom := zr - RailBelow + TileHeight // the track runs at the tile surface
			top := zr + TileHeight + MarbleHeight
			for _, o := range c.at[[2]int{x, y}] {
				if o.Elem == "^" || o.Elem == "=" || o.Elem == "xL" {
					continue // levels are checked separately; rails run through tunnel pillars
				}
				var oTop, oBottom float64
				if o.height {
					oTop, oBottom = float64(o.Z), float64(o.Z)-notation.HeightOf(o.Elem)
				} else {
					oBottom, oTop = float64(o.Z), float64(o.Z)+TileHeight
				}
				if oTop > bottom && oBottom < top {
					c.add(Error, "collision", x, y, "%s from %s to %s runs through %s at %s (rail at height %s, %s from %s to %s)",
						name(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), name(o.Elem), c.pos(x, y),
						perl.FmtNum(zr), name(o.Elem), perl.FmtNum(oBottom), perl.FmtNum(oTop))
					break
				}
			}
		}
	}
}

// headroom checks tiles and rails below transparent levels.
func (c *checker) headroom() {
	for _, p := range c.run.Tiles {
		if p.Elem != "^" && p.Elem != "=" {
			continue
		}
		radius := 2
		if p.Elem == "=" {
			radius = 1
		}
		plateBottom := float64(p.Z) - 1
		cover := hexgrid.Footprint(p.X, p.Y, radius)
		for _, t := range c.run.Tiles {
			if t.Level >= p.Level || !cover[[2]int{t.X, t.Y}] {
				continue
			}
			if t.Elem == "B" || t.Elem == "E" {
				continue // balconies hang on walls
			}
			if notation.IsHeight(t.Elem) {
				if float64(t.Z) > plateBottom {
					c.add(Error, "headroom", t.X, t.Y, "%s at %s reaches height %d, above the bottom of level %d (%s)",
						name(t.Elem), c.pos(t.X, t.Y), t.Z, p.Level, perl.FmtNum(plateBottom))
				}
				continue
			}
			if float64(t.Z) >= plateBottom {
				continue // above the level (balconies), not below it
			}
			need := MinClearance
			if t.Elem == "G" {
				need = MinClearanceCatcher
			}
			if room := plateBottom - float64(t.Z); room < need {
				c.add(Warning, "headroom", t.X, t.Y, "%s at %s (height %d) has %s units of room under level %d; the tightest tested example has %s: check that a marble fits",
					name(t.Elem), c.pos(t.X, t.Y), t.Z, perl.FmtNum(room), p.Level, perl.FmtNum(need))
			}
		}
	}
}

// Summary formats findings for printing.
func Summary(f []Finding) []string {
	var out []string
	for _, x := range f {
		out = append(out, x.String())
	}
	return out
}

var _ = strconv.Itoa
