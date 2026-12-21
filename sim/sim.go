// Package sim moves marbles through a marble run, tile by tile.
//
// It is a port of the marble movement in Game::MarbleRun::Draw by Wolfgang
// Friebel (https://github.com/wofr06/marblerun, GPL-3.0): do_run,
// get_moving_marbles, move_marbles, tile_rule, update_marble, next_dir and
// path_length. The rules and their quirks are kept, so traces match gravi.
package sim

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/notation"
)

type val = catalog.Val

var (
	v = catalog.V
	u = catalog.U
)

// Tile is the simulation view of a tile (gravi's $self->{tiles}{id}).
type Tile struct {
	Key    string
	Sym    string
	X, Y   int
	Z      float64
	Orient val
	Detail val
	Level  int
	Balls  string // ":id o dir color" entries of marbles resting on the tile
	State  val    // switch state (gravi reuses this slot as a start time)
	order  int
}

// rail is a rail between two tiles with its reverse direction.
type rail struct {
	elem   string
	dir    int
	t1, t2 string
	l1, l2 int
	detail val
	rev    int
}

// marble is a moving marble:
// id, tile, rail, x, y, z, dir in, dir out, time, color, len.
type marble struct {
	id     int
	tile   string
	rail   val
	x, y   int
	z      float64
	dirIn  val
	dirOut val
	time   float64
	color  string
	length float64
}

// Point is one step of a marble path, used for animations.
type Point struct {
	Sym    string
	X, Y   int
	Z      float64
	Dir    val // direction, "M" for middle, negative when the marble stopped
	Detail val
	Time   float64
}

// Event is a stop of a marble.
type Event struct {
	Marble int
	Color  string
	Tile   string
	X, Y   int
}

// Sim holds the state of one simulation.
type Sim struct {
	tiles   map[string]*Tile
	keys    []string // deterministic iteration order (gravi uses hash order)
	rails   []*rail
	rules   map[string][]catalog.Rule
	ticks   float64
	Paths   [][]Point // per marble
	Stops   []Event
	Endless []int // marbles still rolling after MaxMoves moves, as in a closed loop
	Initial []InitialMarble
	trace   []traceLine
}

// InitialMarble is a marble as placed before the run starts.
type InitialMarble struct {
	ID    int
	Tile  string
	Dir   int
	Color string
}

type traceLine struct {
	marble int
	text   string
}

// New prepares a simulation of run (gravi's do_run without moving).
func New(run *notation.Run) *Sim {
	s := &Sim{tiles: map[string]*Tile{}, rules: map[string][]catalog.Rule{}}
	for k, r := range catalog.Rules {
		s.rules[k] = append([]catalog.Rule(nil), r...)
	}
	byID := map[int]*Tile{}
	for i, t := range run.Tiles {
		st := &Tile{Key: strconv.Itoa(t.ID), Sym: t.Elem, X: t.X, Y: t.Y, Z: float64(t.Z), Orient: t.Orient, Detail: t.Detail, Level: t.Level, order: i}
		s.tiles[st.Key] = st
		byID[t.ID] = st
	}
	// finish lines are tiles one step beyond the tile they start from
	for i, r := range run.Rails {
		if r.Elem != "e" {
			continue
		}
		from := byID[r.From]
		if from == nil {
			continue
		}
		x, y := hexgrid.ToPosition(from.X, from.Y, r.Dir, 1)
		key := "e" + strconv.Itoa(i+1)
		s.tiles[key] = &Tile{Key: key, Sym: "e", X: x, Y: y, Z: from.Z, Orient: v(strconv.Itoa(r.Dir)), Detail: r.Detail, Level: from.Level, order: len(run.Tiles) + i}
	}
	for k := range s.tiles {
		s.keys = append(s.keys, k)
	}
	sort.Slice(s.keys, func(i, j int) bool { return s.tiles[s.keys[i]].order < s.tiles[s.keys[j]].order })
	for id, m := range run.Marbles {
		t := byID[m.Tile]
		if t == nil {
			continue
		}
		t.Balls = fmt.Sprintf(":%do%d%s", id, m.Dir, m.Color) + t.Balls
		s.Initial = append(s.Initial, InitialMarble{id, t.Key, m.Dir, m.Color})
	}
	for _, r := range run.Rails {
		if !r.To.Def {
			continue
		}
		t1, t2 := byID[r.From], byID[perl.Int(r.To.S)]
		if t1 == nil || t2 == nil {
			continue
		}
		rl := &rail{elem: r.Elem, dir: r.Dir, t1: t1.Key, t2: t2.Key, l1: t1.Level, l2: t2.Level, detail: r.Detail}
		switch r.Elem {
		case "t":
			rl.rev = rl.dir
		case "c", "d":
			if r.Elem == "c" {
				rl.rev = (rl.dir + 2) % 6
			} else {
				rl.rev = (rl.dir + 4) % 6
			}
			// lower end point has to come first
			if s.tiles[rl.t1].Z > s.tiles[rl.t2].Z {
				rl.t1, rl.t2 = rl.t2, rl.t1
				rl.dir, rl.rev = rl.rev, rl.dir
				if rl.elem == "c" {
					rl.elem = "d"
				} else {
					rl.elem = "c"
				}
			}
		case "xt":
			rl.rev = (perl.Int(r.Detail.S) + 3) % 6
		default:
			rl.rev = (rl.dir + 3) % 6
		}
		s.rails = append(s.rails, rl)
	}
	return s
}

func (s *Sim) say(marbleID int, format string, a ...interface{}) {
	line := fmt.Sprintf(format, a...)
	if marbleID >= 0 {
		s.trace = append(s.trace, traceLine{marbleID, line})
	}
}

// TilesWithBalls returns the tiles with marbles resting on them, ordered by
// tile id (gravi uses hash order here).
func (s *Sim) TilesWithBalls() []*Tile {
	var out []*Tile
	for _, k := range s.keys {
		if t := s.tiles[k]; strings.Contains(t.Balls, "o") {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, ea := strconv.Atoi(out[i].Key)
		b, eb := strconv.Atoi(out[j].Key)
		if ea != nil || eb != nil {
			return ea == nil && eb != nil
		}
		return a < b
	})
	return out
}

// Tiles returns the simulation tiles by key.
func (s *Sim) Tiles() map[string]*Tile { return s.tiles }

func num(f float64) string { return perl.FmtNum(f) }

func dirStr(d val) string { return d.S }

var reLift = regexp.MustCompile(`(^\d)([a-f])`)

// liftRule builds the rule gravi installs for a lifter with the given detail.
func liftRule(detail string) (catalog.Rule, bool) {
	m := reLift.FindStringSubmatch(detail)
	if m == nil {
		return catalog.Rule{}, false
	}
	n, _ := strconv.Atoi(m[1])
	return catalog.Rule{v("xF"), v("0"), v(strconv.Itoa(int(m[2][0]) - 97)), v("0"), v(strconv.Itoa(7 * (n - 1))),
		v(strings.Repeat("o0", 3*(n-1))), v("o0"), u}, true
}

var (
	reMarbleDir = regexp.MustCompile(`\d+o(.).$`)
	reNumR      = regexp.MustCompile(`(\d?)o.`)
	reCondPart  = regexp.MustCompile(`(\d?)o(.)`)
)

// getMovingMarbles starts marbles waiting on start tiles whose condition holds.
func (s *Sim) getMovingMarbles(marbles []*marble) []*marble {
	const xTDelay = 0.8
	const samePosDelay = 90.0
	for _, id := range s.keys {
		t := s.tiles[id]
		if !perl.True(t.Balls) {
			continue
		}
		if t.Sym == "xF" {
			if r, ok := liftRule(t.Detail.S); ok && len(s.rules["xF"]) > 0 {
				s.rules["xF"][0] = r
			}
		}
		if perl.Num(t.State.S) > s.ticks {
			continue
		}
		tDir := perl.Int(t.Orient.S)
		for _, rule := range s.rules[t.Sym] {
			if !rule.Result().Def || !strings.Contains(rule.Result().S, "o") {
				continue
			}
			dirs := map[string]int{}
			for _, part := range strings.Split(t.Balls, ":") {
				if !perl.True(part) {
					continue
				}
				m := reMarbleDir.FindStringSubmatch(part)
				md := ""
				if m != nil {
					md = m[1]
				}
				if md == "M" {
					dirs["M"]++
				} else {
					dirs[strconv.Itoa(perl.Mod(perl.Int(md)-tDir, 6))]++
				}
			}
			match := true
			cond := rule.Cond().S
			numR := 1
			if m := reNumR.FindStringSubmatch(cond); m != nil && perl.True(m[1]) {
				numR, _ = strconv.Atoi(m[1])
			}
			for _, m := range reCondPart.FindAllStringSubmatch(cond, -1) {
				n := 1
				if perl.True(m[1]) {
					n, _ = strconv.Atoi(m[1])
				}
				c, ok := dirs[m[2]]
				if !ok || c < n || (t.Sym == "M" && c != n) {
					match = false
				}
			}
			if !match {
				continue
			}
			inc := 1.0
			res := rule.Result().S
			dir := perl.Mod(perl.Int(res[len(res)-1:])+tDir, 6)
			ds := strconv.Itoa(dir)
			if t.Sym == "xT" {
				dirIn := strconv.Itoa(perl.Mod(dir-1, 6))
				t.Balls = strings.ReplaceAll(t.Balls, "o"+dirIn, "o"+ds)
				t.Balls = regexp.MustCompile(`^(:[^:]+)(:[^:]+)(:[^:]+)`).ReplaceAllString(t.Balls, "$3$2$1")
			}
			reTake := regexp.MustCompile(`:(\d+)o` + ds + `(.)`)
			for {
				loc := reTake.FindStringSubmatchIndex(t.Balls)
				if loc == nil {
					break
				}
				numS := t.Balls[loc[2]:loc[3]]
				color := t.Balls[loc[4]:loc[5]]
				t.Balls = t.Balls[:loc[0]] + t.Balls[loc[1]:]
				if t.Sym == "xT" {
					inc += xTDelay
					s.ticks += xTDelay
				}
				n, _ := strconv.Atoi(numS)
				var keep []*marble
				for _, m := range marbles {
					if m.id != n {
						keep = append(keep, m)
					}
				}
				marbles = keep
				s.say(n, "%d: start marble at xy=%d,%d t=%s %s (%s)", n, t.X, t.Y, num(s.ticks+inc),
					catalog.Colors[strings.ToUpper(color)], catalog.DirChr[dir])
				length := 0.5
				if off, ok := catalog.Offsets[t.Sym]; ok {
					length -= off
				}
				marbles = append(marbles, &marble{id: n, tile: id, x: t.X, y: t.Y, z: t.Z,
					dirOut: v(ds), time: s.ticks + inc, color: color, length: length})
				if rule.DirOut().S != "" {
					inc += samePosDelay
				}
				left := strings.Count(t.Balls, "o"+ds)
				if t.Sym == "xT" {
					numR--
				}
				if left == 0 || left < numR {
					break
				}
			}
		}
	}
	return marbles
}

// MaxMoves ends a simulation whose marbles keep rolling, as in a closed loop
// of curves, where gravi would run forever.
const MaxMoves = 100000

// Run moves all marbles until none can move any more (gravi's move_marbles),
// or until MaxMoves moves were made.
func (s *Sim) Run() {
	var marbles []*marble
	s.ticks = 0
	for moves := 0; ; moves++ {
		marbles = s.getMovingMarbles(marbles)
		if len(marbles) == 0 {
			break
		}
		if moves == MaxMoves {
			for _, m := range marbles {
				s.Endless = append(s.Endless, m.id)
			}
			break
		}
		m := marbles[0]
		for _, x := range marbles[1:] {
			if x.time < m.time {
				m = x
			}
		}
		s.ticks = m.time
		if !m.dirOut.Def {
			s.say(m.id, "%d: marble path finished or paused", m.id)
			var keep []*marble
			for _, x := range marbles {
				if x.id != m.id {
					keep = append(keep, x)
				}
			}
			marbles = keep
			if len(marbles) == 0 {
				break
			}
			continue
		}
		mDir := m.dirOut.S
		tID := m.tile
		t := s.tiles[tID]
		tName := t.Sym
		firstRuleOut := func(sym string) string {
			if r := s.rules[sym]; len(r) > 0 {
				return r[0].DirOut().S
			}
			return ""
		}
		var out *rail
		for _, r := range s.rails {
			if r.t1 == tID && mDir == strconv.Itoa(r.dir) {
				out = r
				break
			}
		}
		if m.z != t.Z || firstRuleOut(tName) == "F" {
			out = nil
		}
		if out != nil {
			s.say(-1, "%d: rail out %s found, dir %d", m.id, out.elem, out.dir)
			s.updateMarble(m, out.t2, v(strconv.Itoa(out.rev)), out)
		} else {
			var in *rail
			for _, r := range s.rails {
				if r.t2 == tID && mDir == strconv.Itoa(r.rev) {
					in = r
					break
				}
			}
			if in != nil {
				tName = s.tiles[in.t2].Sym
				if firstRuleOut(tName) == "F" {
					in = nil
				}
			}
			if in != nil {
				s.say(-1, "%d: rail in %s found, dir %d", m.id, in.elem, in.rev)
				s.updateMarble(m, in.t1, v(strconv.Itoa(in.dir)), in)
			} else {
				dirV := mDir
				if tName == "F" {
					dirV = strconv.Itoa(perl.Mod(perl.Int(dirV)+3, 6))
				}
				d := 1
				if tName == "xK" {
					d = 2
				}
				x, y := m.x, m.y
				if dirV != "M" {
					x, y = hexgrid.ToPosition(m.x, m.y, perl.Int(dirV), d)
				}
				z := m.z
				if tName == "xK" {
					z += perl.Num(s.rules[tName][0].ZOut().S)
					dirV = "M"
				}
				next := s.tileRule(x, y, z, dirV)
				if next != "" {
					nt := s.tiles[next]
					s.say(-1, "%d: next tile %s, xyz=%d %d %s, dir %s", m.id, nt.Sym, nt.X, nt.Y, num(nt.Z), nt.Orient.S)
					newDir := m.dirOut
					if m.dirOut.S != "M" {
						newDir = v(strconv.Itoa(perl.Mod(perl.Int(m.dirOut.S)+3, 6)))
					}
					if tName == "F" {
						newDir = m.dirOut
					}
					s.updateMarble(m, next, newDir, nil)
				} else {
					s.say(m.id, "%d: no connection xyz=%d %d %s dir %s", m.id, x, y, num(z), dirV)
					s.Stops = append(s.Stops, Event{m.id, m.color, tName, x, y})
					s.say(m.id, "STOP %s %d %d", tName, y, x)
					s.addPoint(m.id, Point{t.Sym, t.X, t.Y, t.Z, v(dirV), t.Detail, s.ticks})
					m.dirOut = u
				}
			}
		}
		s.ticks = m.time
	}
}

func (s *Sim) addPoint(id int, p Point) {
	for len(s.Paths) <= id {
		s.Paths = append(s.Paths, nil)
	}
	s.Paths[id] = append(s.Paths[id], p)
}

var reRange = regexp.MustCompile(`(\d+)-(\d+)`)

// tileRule finds the tile at (x, y) a marble at height z coming from dir enters.
func (s *Sim) tileRule(x, y int, z float64, dir string) string {
	for _, id := range s.keys {
		t := s.tiles[id]
		if _, ok := s.rules[t.Sym]; !ok {
			continue
		}
		if t.X != x || t.Y != y {
			continue
		}
		tileZ := t.Z
		if t.Sym == "xH" && dir != "M" {
			tileZ += perl.Num(t.Detail.S)
			in := spiralDir(perl.Int(t.Orient.S), perl.Int(t.Detail.S))
			if perl.Int(dir) != (in+3)%6 {
				continue
			}
		} else if t.Sym == "xF" {
			if r, ok := liftRule(t.Detail.S); ok && len(s.rules["xF"]) > 0 {
				s.rules["xF"][0] = r
			}
		}
		for _, r := range s.rules[t.Sym] {
			if dir == "M" {
				if r.DirIn().S != "M" {
					continue
				}
				if !strings.Contains(r.Cond().S, "o") && math.Abs(perl.Num(r.Cond().S)) > math.Abs(z-tileZ) {
					continue
				}
			} else if reRange.MatchString(r.ZOut().S) {
				// gravi parses the range but does not use it
			} else if perl.Num(r.ZOut().S) < 0 {
				if tileZ-z < perl.Num(r.ZOut().S) {
					continue
				}
			} else {
				zin := z
				if reDigitsOnly.MatchString(r.ZIn().S) {
					zin = z - perl.Num(r.ZIn().S)
				}
				if zin != tileZ && zin != tileZ+1 {
					continue
				}
			}
			return id
		}
	}
	return ""
}

var reDigitsOnly = regexp.MustCompile(`^\d+$`)

func spiralDir(dir, elems int) int { return perl.Mod(dir+2*elems-1, 6) }

var reRailLetter = regexp.MustCompile(`[a-w]$`)

// updateMarble moves a marble onto a tile, optionally over a rail (gravi's update_marble).
func (s *Sim) updateMarble(m *marble, tileID string, dir val, r *rail) {
	t := s.tiles[m.tile]
	path := func() []Point {
		if m.id < len(s.Paths) {
			return s.Paths[m.id]
		}
		return nil
	}
	if p := path(); p == nil || (p[len(p)-1].Dir.S != "M" && perl.Num(p[len(p)-1].Dir.S) < 0) {
		s.say(m.id, "%d: start marble at %s", m.id, num(s.ticks))
		s.addPoint(m.id, Point{t.Sym, t.X, t.Y, t.Z, m.dirOut, t.Detail, s.ticks})
	}
	t = s.tiles[tileID]
	s.say(m.id, "%d: to %s xyz=%d %d %s dir %s", m.id, t.Sym, t.X, t.Y, num(t.Z), dirStr(m.dirOut))
	if r != nil {
		m.rail = v(r.elem)
		length := math.Min(float64(catalog.Rails[r.elem].Length-1), 1)
		if r.elem == "u" || r.elem == "v" {
			length /= 2
			t.X, t.Y = hexgrid.ToPosition(t.X, t.Y, perl.Int(dir.S), 2)
			dir = v("M")
		}
		m.time += 10 * length
		s.ticks = m.time
		if r.elem == "t" {
			m.dirOut = v(strconv.Itoa(perl.Mod(perl.Int(m.dirOut.S)+3, 6)))
		}
		s.addPoint(m.id, Point{r.elem, t.X, t.Y, t.Z, m.dirOut, t.Detail, s.ticks})
	}
	m.tile = tileID
	m.rail = u
	m.x, m.y, m.z = t.X, t.Y, t.Z
	m.dirIn = dir
	m.dirOut = s.nextDir(m)
	newDir := m.dirIn
	if m.dirIn.S != "M" {
		newDir = v(strconv.Itoa(perl.Mod(perl.Int(m.dirIn.S)-3, 6)))
	} else if t.Sym == "xH" {
		newDir = v(strconv.Itoa(perl.Int(t.Orient.S) + 2*perl.Int(t.Detail.S) + 2 + 600))
	}
	if t.Sym == "xH" {
		if p := path(); len(p) > 0 && reRailLetter.MatchString(p[len(p)-1].Sym) {
			p[len(p)-1].Z += perl.Num(t.Detail.S)
		}
	}
	s.addPoint(m.id, Point{t.Sym, t.X, t.Y, t.Z, newDir, t.Detail, s.ticks})
	if !m.dirOut.Def {
		balls := 0
		entry := fmt.Sprintf(":%do%s%s", m.id, m.dirIn.S, m.color)
		if t.Sym == "M" {
			balls = strings.Count(t.Balls, "o"+dir.S)
			t.Balls = entry + t.Balls
		} else {
			balls = strings.Count(t.Balls, ":")
			t.Balls += entry
		}
		s.addPoint(m.id, Point{t.Sym, t.X, t.Y, t.Z, v(strconv.Itoa(-1 - balls)), t.Detail, s.ticks})
	}
	length := s.pathLength(tileID, dir, m.dirOut)
	m.time += 10 * length
	s.ticks = m.time
}

// pathLength is the length of the path over a tile in tiles (gravi's path_length).
func (s *Sim) pathLength(tID string, in, out val) float64 {
	t := s.tiles[tID]
	lens := map[string]float64{"A": 0.25, "M": 2 * catalog.RBall,
		"N": 11./24. + catalog.RBall, "P": 5./12. + catalog.RBall, "Q": 3,
		"Z": 0.5, "xA": 0.7, "xK": 2.5, "xS": 0.125, "xT": 0.5, "xZ": 0.7}
	if !perl.True(out.S) {
		return 0.5
	}
	if in.S == "M" || out.S == "M" {
		return 0.5
	}
	pi := 3.1416
	piBySqrt3 := pi / math.Sqrt(3.)
	d := perl.Num(t.Detail.S)
	switch t.Sym {
	case "xB":
		lens["xB"] = 1 + 0.5*d
	case "xH":
		lens["xH"] = 2*pi*0.4/3. + 2*pi*0.21*d/3.
	case "xQ":
		lens["xQ"] = 2*pi*0.33 + 0.6
	}
	if l, ok := lens[t.Sym]; ok {
		return l
	}
	diff := math.Abs(perl.Num(in.S) - perl.Num(out.S))
	switch diff {
	case 3:
		return 1
	case 2, 4:
		return piBySqrt3 / 2.
	case 1, 5:
		return piBySqrt3 / 3.
	}
	return 0
}

var (
	reDetailSwitch = regexp.MustCompile(`^[+-]$`)
	reDir05        = regexp.MustCompile(`^[0-5]$`)
	reHasDigit     = regexp.MustCompile(`\d`)
	reSingleDigit  = regexp.MustCompile(`^\d$`)
	reZRange       = regexp.MustCompile(`\d+-(\d+)`)
)

// nextDir returns the outgoing direction of a marble on its tile, or
// undefined when the marble stays there (gravi's next_dir).
func (s *Sim) nextDir(m *marble) val {
	t := s.tiles[m.tile]
	tDir := perl.Int(t.Orient.S)
	if t.Sym == "xH" {
		in := spiralDir(tDir, perl.Int(t.Detail.S))
		if m.dirIn.S == "M" || perl.Int(m.dirIn.S) == in {
			return t.Orient
		}
		return u
	}
	rules := s.rules[t.Sym]
	for i := range rules {
		if t.Sym == "xF" {
			if r, ok := liftRule(t.Detail.S); ok {
				rules[i] = r
			}
		}
		rule := rules[i]
		s.say(-1, "%d: rule %s %s -> %s", m.id, rule[0].S, rule[1].S, rule[2].S)
		if rule.Result().Def && reDir05.MatchString(rule.Result().S) {
			if !t.State.Def && t.Detail.Def {
				if reDetailSwitch.MatchString(t.Detail.S) {
					if t.Detail.S == "-" {
						t.State = v("0")
					} else {
						t.State = v("1")
					}
				}
			}
			state := t.State.S
			if !perl.True(state) {
				state = "0"
			}
			if state != rule.Cond().S {
				continue
			}
			t.State = rule.Result()
		}
		din, dout := rule.DirIn().S, rule.DirOut().S
		switch {
		case dout == "M":
			return v("M")
		case din == "M":
			if reDir05.MatchString(dout) {
				return v(strconv.Itoa(perl.Mod(perl.Int(dout)+tDir, 6)))
			}
		case dout == "F" || dout == "R":
			if din == "F" {
				m.z += perl.Num(rule.ZIn().S)
			}
			if reSingleDigit.MatchString(rule.ZOut().S) {
				m.z += perl.Num(rule.ZOut().S) - perl.Num(rule.ZIn().S)
			}
			if dout == "F" {
				return m.dirOut
			}
			return m.dirIn
		case reHasDigit.MatchString(m.dirIn.S) && (din == "F" || (reDir05.MatchString(din) && perl.Int(din) == perl.Mod(perl.Int(m.dirIn.S)-tDir, 6))):
			if mm := reZRange.FindStringSubmatch(rule.ZOut().S); mm != nil {
				m.z += perl.Num(mm[1])
			} else if perl.Num(rule.ZOut().S) > 0 {
				m.z += perl.Num(rule.ZOut().S)
			}
			if reDir05.MatchString(dout) {
				return v(strconv.Itoa(perl.Mod(perl.Int(dout)+tDir, 6)))
			}
		}
	}
	return u
}

// Trace returns the per-marble event lines, grouped by marble id, in the
// same canonical form as the reference tool used to compare with gravi.
func (s *Sim) Trace() []string {
	by := map[int][]string{}
	var ids []int
	for _, l := range s.trace {
		if _, ok := by[l.marble]; !ok {
			ids = append(ids, l.marble)
		}
		text := l.text
		if i := strings.Index(text, ": "); i >= 0 && strings.HasPrefix(text, strconv.Itoa(l.marble)+": ") {
			text = text[i+2:]
		}
		by[l.marble] = append(by[l.marble], text)
	}
	sort.Ints(ids)
	var out []string
	for _, id := range ids {
		// the reference collects stop warnings before the other lines
		for _, t := range by[id] {
			if strings.HasPrefix(t, "STOP ") {
				out = append(out, fmt.Sprintf("%d: %s", id, t))
			}
		}
		for _, t := range by[id] {
			if !strings.HasPrefix(t, "STOP ") {
				out = append(out, fmt.Sprintf("%d: %s", id, t))
			}
		}
	}
	return out
}
