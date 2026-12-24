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

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/inventory"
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
	// The arch of the magnetic cannon needs a unit more: a level 5 units
	// above it rests on the arch (found building De Grote Tocht).
	MinClearanceCannon = 6.0

	// Depth of the track of a rail below the top of a transparent level when
	// the rail runs under it: the smallest in gravi's tested example runs. A
	// rail over a level never dips below its top (found building De
	// Kettingreactie, where the edge of the level pushed a rail up).
	RailUnderLevel = 5.0

	// Positions a marble rolls on one height before it must drop again (a
	// rail counts as one position): the longest stretches in the runs of
	// Ravensburger's construction plan booklets (t_basic_*, t_vertical_*).
	// On its last stretch, to a landing or into a cannon, a marble may slow
	// down and roll longer.
	MaxFlat    = 4
	MaxFlatEnd = 7
	// From the launch pad a marble rolled through 5 to 7 curves on one height
	// before it stopped (testdata/built/1-launch-pad).
	MaxFlatLaunch = 5

	// Height a marble from a magnetic cannon climbs before its first bend. On
	// a level rail it flew out of the wide track of a curve each time
	// (testdata/built/4-cannon); in Ravensburger's plans it climbs 6 or more.
	MinCannonClimb = 6.0

	// Height a short rail bridges easily. Ravensburger's plans go to 5, but
	// a short rail with 5 did not reach when building De Grote Tocht.
	MaxShortDrop = 4.0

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
	"room under a level for a magnetic cannon: at least 6 units",
	"a rail runs over a transparent level or at least 5 units below its top",
	"a board has no more empty base plates than base plates with tiles",
	"the last row of the even columns is only half on the base plates",
	"a marble rolls at most 4 positions on one height before it drops, 7 on its last stretch",
	"from the launch pad a marble rolls at most 5 positions on one height",
	"out of a catcher a marble must roll down a rail before it comes to a switch",
	"a short rail bridges 4 units easily, 5 only just",
	"the first bend after a magnetic cannon must be the wide track of a curve, 6 units above the cannon",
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
			color := c.color(id)
			if pt.Z > limit {
				c.add(Error, "uphill", from.X, from.Y, "%smarble %d: %s from %s (height %s) to %s (height %s) goes up higher than the marble can come (at most %s)",
					color, id, catalog.Label(pt.Sym), c.pos(from.X, from.Y), perl.FmtNum(from.Z), c.pos(pt.X, pt.Y), perl.FmtNum(pt.Z), perl.FmtNum(limit))
			} else {
				c.add(Info, "uphill", from.X, from.Y, "%smarble %d: %s from %s rolls %s units up to %s; it needs enough speed",
					color, id, catalog.Label(pt.Sym), c.pos(from.X, from.Y), perl.FmtNum(pt.Z-from.Z), c.pos(pt.X, pt.Y))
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
				catalog.Label(from.Sym), c.pos(from.X, from.Y), perl.FmtNum(from.Z), catalog.Label(to.Sym), c.pos(to.X, to.Y), perl.FmtNum(to.Z))
		}
	}
}

// flat finds marbles rolling too far on one height: without a drop they lose
// their speed and stop halfway. A stretch starts where a marble drops (down a
// rail, into a catcher or vortex), is pushed, or starts.
func (c *checker) flat(s *sim.Sim) {
	for id, p := range s.Paths {
		if len(p) < 2 {
			continue
		}
		n, start, prev, toSwitch := 0, p[0], p[0], false
		end := func(last sim.Point, final bool) {
			// A switch needs more speed than a catcher gives: next to one it
			// stopped the marble (found building De Grote Tocht). Curves are
			// fine (testdata/built/6-catcher).
			if start.Sym == "G" && toSwitch {
				c.add(Warning, "catcher", start.X, start.Y, "%smarble %d comes slowly out of the catcher at %s and rolls into a switch without dropping: it may stop there; let a rail run down from the catcher",
					c.color(id), id, c.pos(start.X, start.Y))
				return
			}
			limit := MaxFlat
			if final {
				limit = MaxFlatEnd
				if start.Sym == "A" {
					limit = MaxFlatLaunch
				}
			}
			if n > limit {
				c.add(Warning, "flat", start.X, start.Y, "%smarble %d rolls %d positions on height %s from %s to %s without dropping, more than %d: it may stop halfway",
					c.color(id), id, n, perl.FmtNum(start.Z), c.pos(start.X, start.Y), c.pos(last.X, last.Y), limit)
			}
		}
		for _, q := range p[1:] {
			if _, ok := catalog.Rails[q.Sym]; ok {
				continue
			}
			if q.X == prev.X && q.Y == prev.Y { // falls or stops where it is
				if q.Z < prev.Z {
					end(prev, false)
					n, start, toSwitch = 0, q, false
				}
				prev = q
				continue
			}
			// a rail counts as one position: its smooth track keeps the speed
			if q.Z != prev.Z {
				end(prev, false)
				n, start, toSwitch = 0, q, false
			} else {
				n++
				toSwitch = toSwitch || q.Sym == "S"
			}
			prev = q
		}
		end(prev, true)
	}
}

// dirTo returns the direction from a to b on one line, or -1.
func dirTo(a, b sim.Point) int {
	for d := 0; d < 6; d++ {
		for l := 1; l <= 6; l++ {
			if x, y := hexgrid.ToPosition(a.X, a.Y, d, l); x == b.X && y == b.Y {
				return d
			}
		}
	}
	return -1
}

// cannons looks at the first bend after a magnetic cannon. The marble comes so
// fast that it flies out of the narrow track of a curve, and out of the wide
// one too unless it climbs first.
func (c *checker) cannons(s *sim.Sim) {
	for id, p := range s.Paths {
		if len(p) < 3 || p[0].Sym != "M" {
			continue
		}
		var pts []sim.Point // positions the marble passes, rails left out
		for _, q := range p {
			if _, ok := catalog.Rails[q.Sym]; ok {
				continue
			}
			if len(pts) > 0 && q.X == pts[len(pts)-1].X && q.Y == pts[len(pts)-1].Y {
				break // it falls or stops: slow again
			}
			pts = append(pts, q)
		}
		for i := 2; i < len(pts); i++ {
			in, out := dirTo(pts[i-2], pts[i-1]), dirTo(pts[i-1], pts[i])
			if in < 0 || out < 0 || in == out {
				continue
			}
			b := pts[i-1]
			climb := b.Z - p[0].Z
			switch turn := (out - in + 6) % 6; {
			case turn == 2 || turn == 4:
				c.add(Warning, "cannon", b.X, b.Y, "%smarble %d from the magnetic cannon at %s takes a sharp bend at %s first: it comes too fast and flies out; use the wide track of a curve",
					c.color(id), id, c.pos(p[0].X, p[0].Y), c.pos(b.X, b.Y))
			case climb <= 0:
				c.add(Warning, "cannon", b.X, b.Y, "%smarble %d from the magnetic cannon at %s does not climb before its first bend at %s: it comes too fast and flies out; let a rail run up %s units from the cannon",
					c.color(id), id, c.pos(p[0].X, p[0].Y), c.pos(b.X, b.Y), perl.FmtNum(MinCannonClimb))
			case climb < MinCannonClimb:
				c.add(Hint, "cannon", b.X, b.Y, "%smarble %d from the magnetic cannon at %s climbs only %s units before its first bend at %s, less than the %s in Ravensburger's plans: it may fly out",
					c.color(id), id, c.pos(p[0].X, p[0].Y), perl.FmtNum(climb), c.pos(b.X, b.Y), perl.FmtNum(MinCannonClimb))
			}
			break
		}
	}
}

// splashes finds sides of a splash that lead nowhere: the splash sends a
// marble out on any of its three sides.
func (c *checker) splashes() {
	for _, t := range c.run.Tiles {
		if t.Elem != "P" {
			continue
		}
		o := perl.Int(t.Orient.S)
		for k := 0; k < 6; k += 2 {
			d := (o + k) % 6
			if c.leadsOn(t, d) {
				continue
			}
			c.add(Warning, "splash", t.X, t.Y, "the splash at %s can send a marble %s, where nothing takes it",
				c.pos(t.X, t.Y), dirName[d])
		}
	}
}

// edges finds tiles on half a position: in the even columns the last row of
// the lowest base plates is cut in half, so a tile there hangs over the edge.
// None of gravi's tested runs has one.
func (c *checker) edges() {
	seen := map[[2]int]bool{}
	for _, t := range c.run.Tiles {
		p := [2]int{t.X, t.Y}
		if t.Level != 0 || t.Elem == "B" || t.Elem == "E" || seen[p] { // balconies hang on walls
			continue
		}
		if upper, lower := c.run.OnBoard(t.X, t.Y); upper != lower {
			seen[p] = true
			c.add(Warning, "edge", t.X, t.Y, "%s at %s hangs over the edge of the base plates: there is only half a position; move the run or add a base plate",
				catalog.Label(t.Elem), c.pos(t.X, t.Y))
		}
	}
}

// plates finds a board with more empty base plates than plates with tiles:
// a typo in a position or a base plate line ("_ 1 2112") puts tiles far from
// the rest, and the pictures and booklets grow with the board.
func (c *checker) plates() {
	used := map[[2]int]bool{}
	var far notation.Tile
	for _, t := range c.run.Tiles {
		p := [2]int{(t.X - 1) / 6, (t.Y - 1) / 5}
		used[p] = true
		if p[0]+p[1] > (far.X-1)/6+(far.Y-1)/5 {
			far = t
		}
	}
	if all := inventory.BasePlates(c.run); all-len(used) > len(used) {
		c.add(Warning, "board", far.X, far.Y, "the board needs %d base plates, but tiles stand on only %d of them: check the position of %s at %s and the base plate lines",
			all, len(used), catalog.Label(far.Elem), c.pos(far.X, far.Y))
	}
}

var dirName = []string{"up", "up right", "down right", "down", "down left", "up left"}

// leadsOn tells whether a marble leaving tile t in direction d rolls on: a
// rail starts there, or a tile lies next to it at the same height.
func (c *checker) leadsOn(t notation.Tile, d int) bool {
	for _, r := range c.run.Rails {
		if r.From == t.ID && r.Dir == d {
			return true
		}
		if r.To.Def && perl.Int(r.To.S) == t.ID {
			if from := c.byID[r.From]; from != nil && dirTo(sim.Point{X: t.X, Y: t.Y}, sim.Point{X: from.X, Y: from.Y}) == d {
				return true
			}
		}
	}
	x, y := hexgrid.ToPosition(t.X, t.Y, d, 1)
	for _, o := range c.at[[2]int{x, y}] {
		if !o.height && o.Z == t.Z && o.Level == t.Level {
			return true
		}
	}
	return false
}

func (c *checker) color(id int) string {
	if id < len(c.run.Marbles) {
		return catalog.Colors[c.run.Marbles[id].Color] + " "
	}
	return ""
}

// Severity of a finding.
type Severity int

const (
	Info Severity = iota
	Hint          // may well work, but look at it when building
	Warning
	Error
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Hint:
		return "hint"
	}
	return "info"
}

// Finding is a problem found in a run.
type Finding struct {
	Severity Severity
	Code     string // uphill, rail-height, collision, headroom, step, flat, catcher, steep, cannon, splash, board, edge, unproven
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
		c.flat(s)
		c.cannons(s)
		c.unproven(s)
	}
	c.splashes()
	c.plates()
	c.edges()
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
				catalog.Label(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), perl.FmtNum(diff), spec.ZMin, spec.ZMax)
		} else if r.Elem == "s" && diff > MaxShortDrop {
			c.add(Hint, "steep", t1.X, t1.Y, "%s from %s to %s bridges %s units, the most it can: it may not reach; use a longer rail or two rails",
				catalog.Label(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), perl.FmtNum(diff))
		}
		if !straight[r.Elem] || spec.Length < 2 {
			continue
		}
		c.railLevels(*t1, *t2, r, z1, z2, spec.Length)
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
						catalog.Label(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), catalog.Label(o.Elem), c.pos(x, y),
						perl.FmtNum(zr), catalog.Label(o.Elem), perl.FmtNum(oBottom), perl.FmtNum(oTop))
					break
				}
			}
		}
	}
}

// radius of the transparent levels.
func radius(elem string) int {
	if elem == "=" {
		return 1
	}
	return 2
}

// railLevels finds a transparent level in the way of a rail: the rail climbs
// from below the level to a tile on it and hits its edge, or it runs under the
// level without room for a marble.
func (c *checker) railLevels(t1, t2 tile, r notation.Rail, z1, z2 float64, length int) {
	// The rail hangs between the edges of its two tiles, half a position from
	// their centers.
	at := func(pos float64) float64 { return z1 + (z2-z1)*(pos-0.5)/float64(length-1) }
	for _, p := range c.run.Tiles {
		if p.Elem != "^" && p.Elem != "=" {
			continue
		}
		cover := hexgrid.Footprint(p.X, p.Y, radius(p.Elem))
		for k := 1; k < length; k++ {
			x, y := hexgrid.ToPosition(t1.X, t1.Y, r.Dir, k)
			if !cover[[2]int{x, y}] {
				continue
			}
			a, b := at(float64(k)-0.5)-float64(p.Z), at(float64(k)+0.5)-float64(p.Z)
			low, high := min(a, b), max(a, b)
			if low >= 0 || high <= -RailUnderLevel {
				continue
			}
			if high < 0 {
				c.add(Warning, "headroom", x, y, "%s from %s to %s runs %s units below the top of transparent level %d at %s; the tightest tested example has %s: check that a marble fits",
					catalog.Label(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), perl.FmtNum(-high), p.Level, c.pos(x, y), perl.FmtNum(RailUnderLevel))
				break
			}
			c.add(Error, "collision", x, y, "%s from %s to %s hits transparent level %d at %s: raise the rail by %s units there, or let it pass outside the level",
				catalog.Label(r.Elem), c.pos(t1.X, t1.Y), c.pos(t2.X, t2.Y), p.Level, c.pos(x, y), perl.FmtNum(-low))
			break
		}
	}
}

// headroom checks tiles below transparent levels.
func (c *checker) headroom() {
	for _, p := range c.run.Tiles {
		if p.Elem != "^" && p.Elem != "=" {
			continue
		}
		plateBottom := float64(p.Z) - 1
		cover := hexgrid.Footprint(p.X, p.Y, radius(p.Elem))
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
						catalog.Label(t.Elem), c.pos(t.X, t.Y), t.Z, p.Level, perl.FmtNum(plateBottom))
				}
				continue
			}
			if float64(t.Z) >= plateBottom {
				continue // above the level (balconies), not below it
			}
			need := MinClearance
			switch t.Elem {
			case "G":
				need = MinClearanceCatcher
			case "M":
				need = MinClearanceCannon
			}
			if room := plateBottom - float64(t.Z); room < need {
				c.add(Warning, "headroom", t.X, t.Y, "%s at %s (height %d) has %s units of room under level %d; the tightest tested example has %s: check that a marble fits",
					catalog.Label(t.Elem), c.pos(t.X, t.Y), t.Z, perl.FmtNum(room), p.Level, perl.FmtNum(need))
			}
		}
	}
}
