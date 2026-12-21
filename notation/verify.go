package notation

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/internal/perl"
)

var reNoRail = regexp.MustCompile(`\d+|^[+^=BEOR]|^z\+`)

// noRailConnection reports whether an element cannot be a rail end point.
func noRailConnection(elem string) bool {
	return elem == "" || reNoRail.MatchString(elem)
}

// zcand is a possible rail end: index into the rules and its height.
type zcand struct {
	idx int
	z   float64
}

var (
	reXL       = regexp.MustCompile(`^x?L`)
	reWallRail = regexp.MustCompile(`x[sml]`)
)

// verifyRailEndpoints checks that rails start and end on tiles that accept
// them, and picks the end tile when several are stacked (gravi's verify_rail_endpoints).
func (p *parser) verifyRailEndpoints(data []*entry) {
	tpos := map[string]map[int]int{}
	level := 0
	for i, t := range data {
		if t.kind == "line" {
			p.line = t.num
		} else if t.kind == "level" {
			level = t.num
		}
		if t.id == 0 || noRailConnection(t.kind) {
			continue
		}
		z := t.z
		pos := p.num2pos(t.x, t.y)
		if m, ok := tpos[pos]; ok {
			if j, ok := m[z]; ok && !strings.HasPrefix(data[j].kind, "k") {
				p.error("At %1 level %2 (%3) is already a tile %4", pos, level, z, data[j].kind)
			}
		}
		if reXL.MatchString(t.kind) {
			z -= 14
		}
		if tpos[pos] == nil {
			tpos[pos] = map[int]int{}
		}
		tpos[pos][z] = i
	}
	for _, t := range data {
		if t.kind == "line" {
			p.line = t.num
		}
		if t.id == 0 || noRailConnection(t.kind) {
			continue
		}
		for _, r := range t.items {
			if r.marble {
				continue
			}
			from := p.num2pos(t.x, t.y)
			to := p.num2pos(r.x2, r.y2)
			if r.sym == "e" {
				if _, ok := tpos[to]; ok {
					name, _ := catalog.Name("e")
					p.error("Already a tile at end point of %1", name)
				}
				continue
			}
			zFrom := railConnection(t, r, 0)
			for k := range zFrom {
				zFrom[k] += float64(t.z)
			}
			var zTo []zcand
			reverse := 3
			switch r.sym {
			case "t":
				reverse = 0
			case "c":
				reverse = 2
			case "d":
				reverse = 4
			case "xt":
				reverse = 3 + perl.Int(r.detail.S) - perl.Int(r.dir.S)
			}
			// gravi autovivifies the position while looking it up
			if tpos[to] == nil {
				tpos[to] = map[int]int{}
			}
			keys := make([]int, 0, len(tpos[to]))
			for z := range tpos[to] {
				keys = append(keys, z)
			}
			sort.Ints(keys)
			wallBest := -1
			for _, z := range keys {
				i := tpos[to][z]
				if r.isWall {
					// gravi compares the pillar with itself here, so any pillar of the
					// stack matches and Perl's hash order decides. We take the pillar
					// at the height of the pillar the wall starts from (deviation, see DEVIATIONS.md).
					ind := data[i]
					if reXL.MatchString(ind.kind) && abs(z+14-ind.z) <= 1 {
						if wallBest < 0 || abs(ind.z-t.z) < abs(data[wallBest].z-t.z) {
							wallBest = i
						}
					}
					continue
				}
				for _, zz := range railConnection(data[i], r, reverse) {
					zTo = append(zTo, zcand{i, zz + float64(data[i].z)})
				}
			}
			if wallBest >= 0 {
				ind := data[wallBest]
				r.target = v(strconv.Itoa(ind.id))
				zTo = []zcand{{wallBest, float64(ind.z + 14)}}
			}
			chr := "?"
			if t.dir.Def {
				chr = string(rune(97 + perl.Int(t.dir.S)))
			}
			if len(zFrom) == 0 {
				toChr := "?"
				if r.dir.Def {
					toChr = string(rune(97 + perl.Int(r.dir.S)))
				}
				p.error("No connection between tile %1 at %2 orientation %3 and rail %4%5", t.kind, from, chr, r.sym, toChr)
			}
			if len(zTo) == 0 {
				railDir := perl.Mod(perl.Int(r.dir.S)+reverse, 6)
				p.error("No connection to a tile from %1 at %2 orientation %3 and rail %4%5", t.kind, from, chr, r.sym, string(rune(97+railDir)))
			}
			p.resolveZ(t, r, zFrom, zTo, from, data)
		}
	}
}

// railConnection returns the heights (relative to the tile) at which rail r
// can connect to tile t, or nil (gravi's rail_connection).
func railConnection(t *entry, r *item, reverse int) []float64 {
	tile := t.kind
	var zFrom []float64
	railDir := perl.Mod(perl.Int(r.dir.S)+reverse, 6)
	tileDirDef := t.dir.Def
	tileDir := perl.Int(t.dir.S)
	if reXL.MatchString(tile) || strings.Contains(tile, "|") {
		if reWallRail.MatchString(r.sym) || strings.Contains(tile, "|") {
			zFrom = []float64{0}
		}
		return zFrom
	}
	type kase struct {
		dir string
		z   float64
	}
	var cases []kase
	if tile == "xH" {
		if reDigitsOnly.MatchString(t.detail.S) {
			in := perl.Mod(perl.Int(t.detail.S), 6)
			cases = []kase{{strconv.Itoa(perl.Mod(2*in-1, 6)), float64(in)}}
		}
	} else if tile == "xF" {
		if m := regexp.MustCompile(`(\d)([a-f])`).FindStringSubmatch(t.detail.S); m != nil {
			out := int(m[2][0]) - 97
			if out != 0 {
				n, _ := strconv.Atoi(m[1])
				cases = []kase{{strconv.Itoa(perl.Mod(out-tileDir, 6)), float64(7 * (n - 1))}}
			}
		}
	} else if tile != "J" {
		if c1, ok := catalog.Conn1[tile]; ok {
			for _, e := range c1 {
				for _, d := range e.Dirs {
					cases = append(cases, kase{d, perl.Num(e.Z)})
				}
			}
		}
	}
	if tileDirDef {
		for _, d := range catalog.Conn0[tile] {
			if railDir == perl.Mod(perl.Int(d)+tileDir, 6) {
				zFrom = []float64{0}
				break
			}
		}
	}
	for _, c := range cases {
		d := c.dir
		if d == "detail" {
			if t.detail.S == "" {
				d = "-97"
			} else {
				d = strconv.Itoa(int(t.detail.S[0]) - 97)
			}
		}
		if tileDirDef && regexp.MustCompile(`\d+`).MatchString(d) && railDir == perl.Mod(perl.Int(d)+tileDir, 6) {
			zFrom = append(zFrom, c.z)
		}
	}
	return zFrom
}

// resolveZ picks the end tile of a rail among stacked candidates (gravi's resolve_z).
func (p *parser) resolveZ(tFrom *entry, r *item, from []float64, to []zcand, tpos string, data []*entry) {
	if tFrom.kind == "xH" {
		from = append(from, float64(tFrom.z)+perl.Num(tFrom.detail.S))
	}
	if len(from) == 0 || len(to) == 0 {
		return
	}
	rsym := r.sym
	rdir := string(rune(97 + perl.Int(r.dir.S)))
	if len(to) == 1 {
		r.target = v(strconv.Itoa(data[to[0].idx].id))
	}
	if len(to) == 1 || r.target.Def {
		return
	}
	sort.Float64s(from)
	sort.SliceStable(to, func(i, j int) bool { return to[i].z < to[j].z })
	spec := catalog.Rails[rsym]
	zlow, zhigh := float64(spec.ZMin), float64(spec.ZMax)
	if _, ok := catalog.Rails[rsym]; !ok {
		zlow, zhigh = 0, 10
	}
	idMin := to[0].idx
	idStrict, idStrictSet := 0, false
	zmin := absf(to[0].z - from[0])
	zstrict := 999.0
	ok := 0
	var sb strings.Builder
	for _, z := range from {
		if len(to) > 1 || len(from) > 1 {
			sb.WriteString(loc("rail %1 from %2(z=%3)", rsym+rdir, tFrom.kind, z))
		}
		for _, t := range to {
			d := data[t.idx]
			if noRailConnection(d.kind) {
				continue
			}
			xyz := strconv.Itoa(d.y) + "," + strconv.Itoa(d.x) + ",z=" + strconv.Itoa(d.z)
			sb.WriteString(loc(" to %1(%2)", d.kind, xyz))
			zdiff := absf(z - t.z)
			if zdiff <= zmin {
				zmin = zdiff
				idMin = t.idx
			}
			if zdiff <= zstrict && zdiff >= zlow && zdiff <= zhigh {
				zstrict = zdiff
				idStrict, idStrictSet = t.idx, true
				sb.WriteString(" ok,")
				ok++
			}
		}
	}
	s := strings.TrimSuffix(sb.String(), ",")
	if ok > 1 {
		p.warnf(" ### ambig: %1\n", s)
	}
	if ok == 0 {
		p.warnf(" ### no connection found: %1\n", s)
	}
	zdiff := zmin
	if zstrict != 999 && zstrict != 0 {
		zdiff = zstrict
	}
	id := idMin
	if idStrictSet && idStrict != 0 {
		id = idStrict
	}
	r.target = v(strconv.Itoa(data[id].id))
	d := data[id]
	if ok > 1 {
		p.warnf(" ### %1(z=%2) taken\n", d.kind, d.z)
	}
	if zdiff < zlow {
		p.warnf("Warning: height difference %1 from z=%4 at %5 for rail %2 at %3 maybe too small\n",
			zdiff/2, rsym, tpos, float64(d.z)/2, p.num2pos(d.x, d.y))
	}
	if zdiff > zhigh {
		p.warnf("Warning: height difference %1 from z=%4 at %5 for rail %2 at %3 maybe too large\n",
			zdiff/2, rsym, tpos, float64(d.z)/2, p.num2pos(d.x, d.y))
	}
}

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// ConnectionHeights returns the heights above its base at which a rail
// leaving in direction railDir (0..5, absolute) can connect to a tile.
func ConnectionHeights(t Tile, railSym string, railDir int) []float64 {
	e := &entry{kind: t.Elem, x: t.X, y: t.Y, z: t.Z, detail: t.Detail, dir: t.Orient}
	return railConnection(e, &item{sym: railSym, dir: v(strconv.Itoa(railDir))}, 0)
}

// ReverseDir returns the direction of a rail seen from its end tile.
func ReverseDir(railSym string, dir int, detail Val) int {
	switch railSym {
	case "t":
		return dir
	case "c":
		return perl.Mod(dir+2, 6)
	case "d":
		return perl.Mod(dir+4, 6)
	case "xt":
		return perl.Mod(perl.Int(detail.S)+3, 6)
	}
	return perl.Mod(dir+3, 6)
}

// RailEnds returns the heights at which a rail meets its two tiles, choosing
// among the possible connection heights the pair that fits the rail best.
func RailEnds(t1, t2 Tile, r Rail) (float64, float64) {
	o1 := ConnectionHeights(t1, r.Elem, r.Dir)
	o2 := ConnectionHeights(t2, r.Elem, ReverseDir(r.Elem, r.Dir, r.Detail))
	if len(o1) == 0 {
		o1 = []float64{0}
	}
	if len(o2) == 0 {
		o2 = []float64{0}
	}
	spec := catalog.Rails[r.Elem]
	best1, best2, bestBad := 0.0, 0.0, math.Inf(1)
	for _, a := range o1 {
		for _, b := range o2 {
			z1, z2 := float64(t1.Z)+a, float64(t2.Z)+b
			d := math.Abs(z1 - z2)
			bad := math.Max(0, float64(spec.ZMin)-d) + math.Max(0, d-float64(spec.ZMax))
			if bad < bestBad {
				best1, best2, bestBad = z1, z2, bad
			}
		}
	}
	return best1, best2
}
