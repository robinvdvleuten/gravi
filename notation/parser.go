package notation

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
	"github.com/robinvdvleuten/knikkerbaan/hexgrid"
	"github.com/robinvdvleuten/knikkerbaan/internal/perl"
)

// dieError aborts processing like gravi's die (messages containing "exit").
type dieError struct{ msg string }

func (d dieError) Error() string { return d.msg }

// planeInfo is gravi's planenum entry: position and type of a transparent level.
type planeInfo struct {
	x, y   int
	set    bool
	typ    int
	hasTyp bool
}

// parser holds the state gravi keeps in $self while parsing.
type parser struct {
	fname    string
	line     int
	warn     int
	relative bool
	out      []string // diagnostics in output order (stderr)
	stdout   []string // informational output (stdout)
}

// loc substitutes %1, %2, ... like Locale::Maketext's gettext style.
func loc(format string, args ...interface{}) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c == '%' && i+1 < len(format) && format[i+1] >= '1' && format[i+1] <= '9' {
			n := int(format[i+1] - '0')
			if n <= len(args) {
				b.WriteString(str(args[n-1]))
			}
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// str stringifies a value like Perl.
func str(a interface{}) string {
	switch x := a.(type) {
	case nil:
		return ""
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case float64:
		return perl.FmtNum(x)
	case Val:
		return x.S
	case fmt.Stringer:
		return x.String()
	}
	return fmt.Sprint(a)
}

var reExit = regexp.MustCompile(`(?i)exit`)

// error reports an error like gravi's error(): counted, with file and line.
func (p *parser) error(format string, args ...interface{}) {
	line := ""
	if p.line != 0 {
		line = loc(" line %1", p.line)
	}
	s := loc(format, args...)
	s += " (file " + p.fname + line + "!)"
	p.warn++
	if reExit.MatchString(s) {
		panic(dieError{"########### " + s})
	}
	p.out = append(p.out, "########### "+s)
}

// warnf adds a plain warning (gravi's warn without the error prefix).
func (p *parser) warnf(format string, args ...interface{}) {
	p.out = append(p.out, strings.TrimSuffix(loc(format, args...), "\n"))
}

func (p *parser) num2pos(x, y int) string { return hexgrid.Num2Pos(x, y, p.relative, false) }

var (
	reRelPos = regexp.MustCompile(`^([0-5]),?([0-6])$`)
	reNumPos = regexp.MustCompile(`^(\d+),(\d+)$`)
	reChrPos = regexp.MustCompile(`(?i)^([\da-z])([\da-z])$`)
)

// getPos parses a position; the first value is the row, the second the column.
func (p *parser) getPos(pos string, relative bool) (int, int) {
	coord := func(c string) int {
		r := rune(strings.ToLower(c)[0])
		if r >= 'a' && r <= 'z' {
			return int(r) - 87
		}
		return int(r - '0')
	}
	if relative {
		if m := reRelPos.FindStringSubmatch(pos); m != nil {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			return a, b
		}
	} else {
		if m := reNumPos.FindStringSubmatch(pos); m != nil {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			return a, b
		}
		if m := reChrPos.FindStringSubmatch(pos); m != nil {
			return coord(m[1]), coord(m[2])
		}
	}
	p.error("Wrong tile position '%1'", pos)
	return 0, 0
}

var headerRes = []struct {
	what string
	re   *regexp.Regexp
}{
	{"name", regexp.MustCompile(`(?i)^\s*(?:name|name)(?:\s+|:\s*|$)(.*)`)},
	{"date", regexp.MustCompile(`(?i)^\s*(?:date|date)(?:\s+|:\s*|$)(.*)`)},
	{"author", regexp.MustCompile(`(?i)^\s*(?:author|author)(?:\s+|:\s*|$)(.*)`)},
	{"source", regexp.MustCompile(`(?i)^\s*(?:source|source)(?:\s+|:\s*|$)(.*)`)},
	{"level", regexp.MustCompile(`(?i)^\s*(?:level|level)(?:\s+|:\s*|$)(.*)`)},
}

// headerLine returns the header type and value of a line, or "" if none.
func headerLine(line string) (string, string, bool) {
	for _, h := range headerRes {
		if m := h.re.FindStringSubmatch(line); m != nil {
			return h.what, m[1], true
		}
	}
	return "", "", false
}

var (
	reLineNo     = regexp.MustCompile(`^(\d+)\s+`)
	reBasePlane  = regexp.MustCompile(`^_\s*(\d+)\D+(\d+)`)
	rePlaneLine  = regexp.MustCompile(`^[^#]*[=^]`)
	rePlanePos   = regexp.MustCompile(`(?i)([0-9a-z]{2}|\d+,\d+)\s+.*([=^])`)
	reDigitsOnly = regexp.MustCompile(`^\d+$`)
)

// planeOff is one entry of plane_lines' offset array.
type planeOff struct {
	x, y, typ int
	set       bool
}

// planeLines finds transparent level lines, inserts missing "Level n" lines and
// moves plane definitions right after their level line (gravi's plane_lines).
func (p *parser) planeLines(lines *[]string) map[int]planeOff {
	off := map[int]planeOff{0: {0, 0, 0, true}}
	relative := false
	p.relative = false
	level, maxLevel, line := 0, 0, 0
	for _, s := range *lines {
		// gravi matches the header against the line including its number,
		// which never matches; keep that behavior.
		if what, value, ok := headerLine(s); ok && what == "level" {
			if perl.Num(value) > float64(maxLevel) {
				maxLevel = perl.Int(value)
			}
		}
	}
	levelPos, added := 0, false
	var row, col, typ int
	origLine := ""
	for i := 0; i < len(*lines); i++ {
		s := (*lines)[i]
		if m := reLineNo.FindStringSubmatch(s); m != nil {
			origLine = m[1]
			s = s[len(m[0]):]
		}
		line++
		what, value, isHdr := headerLine(s)
		if isHdr && what != "level" {
			continue
		}
		if added {
			added = false
			continue
		}
		if m := reBasePlane.FindStringSubmatch(s); m != nil {
			relative = true
			p.relative = true
			if !perl.True(m[2]) {
				continue
			}
			c := 5 * (perl.Int(m[1]) - 1)
			r := 6 * (perl.Int(m[2]) - 1)
			off[0] = planeOff{r, c, 0, true}
			col, row = c, r
			level = 0
			levelPos = 0
		} else if isHdr && what == "level" {
			if !reDigitsOnly.MatchString(value) {
				maxLevel++
				level = maxLevel
			} else {
				level = perl.Int(value)
			}
			if level != 0 {
				levelPos = line
			} else {
				levelPos = 0
			}
		} else if rePlaneLine.MatchString(s) {
			if m := rePlanePos.FindStringSubmatch(s); m != nil {
				if m[2] == "=" {
					typ = 2
				} else {
					typ = 3
				}
				row, col = p.getPos(m[1], relative)
			}
			if levelPos == 0 && typ > 0 {
				maxLevel++
				level = maxLevel
				ins := origLine + " Level " + strconv.Itoa(level)
				*lines = append((*lines)[:line-1], append([]string{ins}, (*lines)[line-1:]...)...)
				added = true
				levelPos = line - 1
			} else if typ > 0 && levelPos < line-1 {
				cur := (*lines)[line-1]
				rest := append([]string{}, (*lines)[:line-1]...)
				rest = append(rest, (*lines)[line:]...)
				rest = append(rest[:levelPos], append([]string{cur}, rest[levelPos:]...)...)
				*lines = rest
			}
			levelPos = 0
			if relative {
				col += off[0].x
				row += off[0].y
			}
			if _, ok := off[level]; !ok {
				off[level] = planeOff{col, row, typ, true}
			}
		}
	}
	return off
}

// planePos is a candidate support for a transparent level: a pure height stack.
type planePos struct{ x, y, z, level int }

// levelHeight computes the height of transparent levels from the height
// stacks below them and adds it to all tiles on that level (gravi's level_height).
func (p *parser) levelHeight(rules []*entry, planes map[int]*planeInfo, h []*planePos) {
	ldone := []int{0}
	levs := make([]int, 0, len(planes))
	for l := range planes {
		levs = append(levs, l)
	}
	sort.Ints(levs)
	for _, lev := range levs {
		pi := planes[lev]
		if !pi.set {
			p.error("Position unknown for level %1", lev)
			return
		}
		x0, y0 := pi.x, pi.y
		delta := pi.typ - 1
		z := 0
		if lev != 0 {
			height := 0
			count := map[int]int{}
			var order []int
			for _, e := range h {
				done := false
				for _, d := range ldone {
					if d == e.level {
						done = true
					}
				}
				if !done {
					continue
				}
				dx := abs(e.x - x0)
				dy := abs(e.y - y0)
				sign := 2*perl.Mod(x0, 2) - 1
				if dy > delta+1-dx || dx > delta || dy > delta {
					continue
				}
				if sign*(e.y-y0) == delta && dx%2 != 0 {
					continue
				}
				if e.z > height {
					height = e.z
				}
				if _, ok := count[e.z]; !ok {
					order = append(order, e.z)
				}
				count[e.z]++
			}
			// most frequent height; gravi breaks ties by hash order, we take the highest
			hmax, hmaxSet := 0, false
			for _, zz := range order {
				if !hmaxSet || count[zz] > count[hmax] || (count[zz] == count[hmax] && zz > hmax) {
					hmax, hmaxSet = zz, true
				}
			}
			hElems := count[height]
			heightSet := true
			if hElems < 3 {
				height, heightSet = hmax, hmaxSet
			}
			hStr := ""
			if heightSet {
				if c, ok := count[height]; ok {
					hElems = c
					hStr = strconv.Itoa(c)
				} else {
					hElems = 0
				}
			} else {
				hElems = 0
			}
			z = height + 1
			if hElems < 3 {
				p.warnf("Only %1 height elements for plane %2 seen\n", hStr, lev)
			}
			for _, e := range h {
				if e.level == lev {
					e.z += z
				}
			}
			if hElems >= 3 {
				ldone = append(ldone, lev)
			}
		}
		for _, e := range rules {
			if e.lvlSet && e.level == lev {
				e.z += z
			}
		}
	}
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

var (
	reTileComment = regexp.MustCompile(`(\s*#.*)`)
	reTrailWS     = regexp.MustCompile(`\s*$`)
	reBlank       = regexp.MustCompile(`^\s*$`)
	reGroundStar  = regexp.MustCompile(`^(\S+)\s+\*`)
	reGroundNum   = regexp.MustCompile(`(\d+)\D+(\d+)`)
	reWall        = regexp.MustCompile(`^(\d?)(x[lms])([a-f])`)
	reBalcony1    = regexp.MustCompile(`^([^wxyz])B`)
	reBalcony2    = regexp.MustCompile(`^B([\da-d])`)
	reHole        = regexp.MustCompile(`^(\d)$|^([a-d])$`)
	reHeight      = regexp.MustCompile(`^([+\dEL]|xL|z[12+]|k[A-Z+2])`)
	reSwitch      = regexp.MustCompile(`^([SU]|xD|zS)([+-]?)`)
	reHelix       = regexp.MustCompile(`xH(\d*)`)
	reSpaceTube   = regexp.MustCompile(`yV([a-f])`)
	reBridge      = regexp.MustCompile(`xB(\d?)(\D)`)
	reLift        = regexp.MustCompile(`xF(.*)([a-f])`)
	reLiftDetail  = regexp.MustCompile(`([2-9]?)([a-f]?)`)
	reTrampoline  = regexp.MustCompile(`^R([a-f]+)`)
	reMixer       = regexp.MustCompile(`(x[MN])([a-f])([a-f])`)
	reReleaser    = regexp.MustCompile(`yR([a-f])([a-f])`)
	reNamedTile   = regexp.MustCompile(`^\|(\S+)\|`)
	reTileSym     = regexp.MustCompile(`^([kwxyz]?[=^A-Za-z])`)
	reOrient      = regexp.MustCompile(`^([a-f])`)
	reNotTile     = regexp.MustCompile(`[a-df-jl-v]`)
	reWallSym     = regexp.MustCompile(`x[lms]`)
	reMarbleItem  = regexp.MustCompile(`^\d*o`)
	reRailSym     = regexp.MustCompile(`^([kwx]?[A-Za-w])`)
	reRailKnown   = regexp.MustCompile(`^([kwx]?[a-egk-nqs-v])`)
	reRailDir     = regexp.MustCompile(`(?i)^(\d*)([a-f])`)
	reAnyChar     = regexp.MustCompile(`^(.)`)
	reMarbleParse = regexp.MustCompile(`^(\d*)o(.)(.)`)
	reDirChar     = regexp.MustCompile(`[a-f]`)
)

// parseRun parses run notation into gravi's intermediate rules (parse_run).
func (p *parser) parseRun(content string) []*entry {
	var rules []*entry
	var comment string
	commentSet := false
	runName, runNameSet := "", false
	planenum := map[int]*planeInfo{}
	var planepos []*planePos
	levelLineSeen := false
	offX, offY := 0, 0
	level := 0
	var numL int
	numLSet := false
	var posL []int
	var numE int
	numESet := false
	var posE []int
	var lastWall *item
	xw, yw := 0, 0
	numWall := 0
	relPos := false
	oldLevel := -1

	var lines []string
	i := 0
	for _, l := range perlSplit(content, reNL) {
		i++
		for _, part := range perlSplit(l, reSemi) {
			lines = append(lines, strconv.Itoa(i)+" "+part)
		}
	}
	offXY := p.planeLines(&lines)
	tid := 1
	push := func(e *entry) { rules = append(rules, e) }
	for _, raw := range lines {
		if oldLevel >= 0 {
			level = oldLevel
		}
		oldLevel = -1
		s := raw
		lineNo := 0
		if m := reLineNo.FindStringSubmatch(s); m != nil {
			lineNo, _ = strconv.Atoi(m[1])
			s = s[len(m[0]):]
		}
		p.line = lineNo
		push(&entry{kind: "line", num: lineNo})
		if reBlank.MatchString(s) {
			continue
		}
		s = reTrailWS.ReplaceAllString(s, "")
		if loc := reTileComment.FindStringSubmatchIndex(s); loc != nil {
			c := s[loc[2]:loc[3]]
			s = s[:loc[0]] + s[loc[1]:]
			if !perl.True(s) {
				comment += c + "\n"
				commentSet = true
				continue
			} else if perl.True(comment) {
				push(&entry{kind: "comment", text: comment})
			}
			comment += c
			push(&entry{kind: "comment", text: comment})
			comment, commentSet = "", false
		} else if perl.True(comment) {
			push(&entry{kind: "comment", text: comment})
			comment, commentSet = "", false
		}
		what, value, isHdr := headerLine(s)
		if !isHdr && lineNo == 1 && firstLineIsName(content, s) {
			what, value, isHdr = "name", s, true
		}
		if isHdr && what == "name" {
			if runNameSet {
				p.error("Redefinition of run name '%1'", runName)
			}
			if !perl.True(value) {
				p.error("Missing run name")
			}
		}
		switch {
		case isHdr && what == "name":
			runName, runNameSet = value, true
			p.stdout = append(p.stdout, loc("Checking marble run '%1'", value))
		case isHdr && what == "level":
			if value == "" {
				p.error("Level number not given")
			}
			goodLevel := level
			lv := value
			if !perl.True(lv) {
				lv = "0"
			}
			if perl.True(lv) {
				if !reDigitsOnly.MatchString(lv) {
					bad := lv
					level = goodLevel
					for planenum[level] != nil {
						level++
					}
					if perl.True(bad) {
						p.error("Wrong level number '%1' becomes level %2", bad, level)
					}
				} else {
					level = perl.Int(lv)
				}
				levelLineSeen = true
				if _, ok := planenum[level]; ok {
					o := offXY[level]
					p.error("Level %1 already seen at %2", level, p.num2pos(o.x, o.y))
				}
				planenum[level] = &planeInfo{}
			} else {
				level = 0
			}
			if len(rules) > 0 && rules[len(rules)-1].kind == "level" {
				rules = rules[:len(rules)-1]
			}
			push(&entry{kind: "level", num: level})
		case isHdr:
			push(&entry{kind: what, text: value})
		case strings.HasPrefix(s, "_") || strings.Contains(s, "*"):
			if strings.HasPrefix(s, "_") {
				s = strings.TrimLeft(s[1:], " \t\n\r\f")
			}
			if m := reGroundStar.FindStringSubmatch(s); m != nil {
				offX, offY = p.getPos(m[1], relPos)
				offXY[0] = planeOff{offX, offY, -3, true}
			} else if m := reGroundNum.FindStringSubmatch(s); m != nil {
				offX = 6 * (perl.Int(m[2]) - 1)
				offY = 5 * (perl.Int(m[1]) - 1)
				offXY[0] = planeOff{offX, offY, 0, true}
				relPos = true
			} else {
				p.error("Incorrect ground plane numbering '%1'", s)
			}
			if level != 0 {
				push(&entry{kind: "level", num: 0})
			}
			level = 0
		case strings.HasPrefix(s, "!"):
			s = strings.TrimLeft(s[1:], " \t\n\r\f")
			if m := reGroundNum.FindStringSubmatch(s); m != nil {
				push(&entry{kind: "exclude", x: perl.Int(m[2]), y: perl.Int(m[1])})
			} else {
				p.error("Incorrect ground plane numbering '%1'", s)
			}
		default:
			f := strings.Fields(s)
			pos := f[0]
			tile := ""
			tileDef := len(f) > 1
			if tileDef {
				tile = f[1]
			}
			var items []string
			if len(f) > 2 {
				items = append(items, f[2:]...)
			}
			y1, x1 := p.getPos(pos, relPos)
			o := offXY[level]
			offX, offY = o.x, o.y
			planeType := o.typ
			if planeType == 0 {
				planeType = 3
			}
			if !tileDef {
				p.error("Position without further data")
				continue
			}
			if tile != "" && relPos {
				if strings.ContainsAny(tile, "=^") || strings.HasPrefix(tile, "E") || (len(tile) > 1 && tile[1] == 'B') {
					x1 += offXY[0].x
					y1 += offXY[0].y
				} else {
					x1 += offX
					y1 += offY
					if level != 0 {
						x1 -= planeType
						y1 -= planeType
						if perl.Mod(offX, 2) == 0 && perl.Mod(x1, 2) != 0 && planeType == 3 {
							y1++
						}
						if perl.Mod(offX, 2) != 0 && perl.Mod(x1, 2) == 0 && planeType == 2 {
							y1--
						}
					}
				}
			}
			if tile == "^" || tile == "=" {
				if !levelLineSeen {
					level++
					for planenum[level] != nil {
						level++
					}
				}
				planenum[level] = &planeInfo{x: x1, y: y1, set: true, typ: planeType, hasTyp: true}
				levelLineSeen = false
			}
			delta := planeType - 1
			if level != 0 && !strings.ContainsAny(tile, "=^BE") &&
				(abs(x1-offX) > delta || abs(y1-offY) > delta || abs(x1-offX)+abs(y1-offY) > delta+1) {
				p.error("Wrong tile position '%1'", pos)
			}
			z := 0
			elem, elemSet := "", false
			detail := u
			dir := u
			// wall lines
			if m := reWall.FindStringSubmatch(tile); m != nil {
				tile = tile[len(m[0]):]
				wd := 1
				if perl.True(m[1]) {
					wd, _ = strconv.Atoi(m[1])
				}
				elem, elemSet = m[2], true
				d := int(m[3][0]) - 97
				dir = v(strconv.Itoa(d))
				numWall++
				x2, y2, _ := p.railXY(elem, x1, y1, d, u)
				xw, yw = x1, y1
				numL = 0
				numLSet = true
				if wd-1 < len(posL) && wd-1 >= 0 {
					numL = posL[wd-1]
				}
				w := &item{x2: x2, y2: y2, sym: elem, dir: v(strconv.Itoa(d)), detail: v(strconv.Itoa(numWall + 100*wd)),
					target: v(strconv.Itoa(x1)), wx1: x1, wy1: y1, isWall: true}
				rules[numL].items = append(rules[numL].items, w)
				lastWall = w
			}
			// double balcony lines (2nd hole)
			if strings.HasPrefix(tile, "E") {
				tile = tile[1:]
				elem, elemSet = "E", true
				if !numESet || numE >= len(posE) {
					p.error("First position of double balcony not seen so far")
					tile = ""
					items = nil
				} else {
					first := rules[posE[numE]]
					oldLevel = level
					level = first.level
					d := hexgrid.FindDir(first.x, first.y, x1, y1)
					if d < 0 {
						p.error("Field (%1, %2) is not adjacent to (%3, %4)", x1, y1, first.x, first.y)
						d = 0
					}
					if m := reOrient.FindStringSubmatch(tile); m != nil {
						tile = tile[1:]
						d2 := int(m[1][0]) - 97
						if d != d2 {
							p.error("Wrong direction %1 for double balcony at %2, should be %3", m[1], p.num2pos(x1, y1), string(rune(d+97)))
						}
					}
					dir = v(strconv.Itoa(d))
					first.dir = dir
					z = first.z
					numE++
					push(&entry{id: tid, kind: elem, x: x1, y: y1, z: z, zSet: true, detail: v(strconv.Itoa(numE)), dir: dir, level: level, lvlSet: true})
					tid++
				}
			} else if m1, m2 := reBalcony1.FindStringSubmatch(tile), reBalcony2.FindStringSubmatch(tile); m1 != nil || (m1 == nil && m2 != nil) {
				hole := ""
				if m1 != nil {
					tile = tile[len(m1[0]):]
					hole = m1[1]
				} else {
					tile = tile[len(m2[0]):]
					hole = m2[1]
				}
				elem, elemSet = "B", true
				holeN := 0
				if hm := reHole.FindStringSubmatch(hole); perl.True(hole) && hm != nil {
					if perl.True(hm[1]) {
						holeN, _ = strconv.Atoi(hm[1])
					} else {
						c := hm[2]
						if c == "" {
							holeN = -87
						} else {
							holeN = int(c[0]) - 87
						}
					}
				} else {
					p.error("Wrong balcony height '%1'", hole)
					holeN = 0
				}
				d := 0
				if !numLSet {
					p.error("Wall for balcony not yet seen so far")
					tile = ""
					items = nil
				} else {
					o := 0
					if lastWall != nil {
						o = perl.Int(lastWall.dir.S)
					}
					d = findBalconyDir(xw, yw, o, x1, y1)
					if m := reOrient.FindStringSubmatch(tile); m != nil {
						tile = tile[1:]
						d2 := int(m[1][0]) - 97
						if d != d2 {
							p.error("Wrong direction %1 for balcony at %2, should be %3", d2, p.num2pos(x1, y1), d)
						}
						d = d2
					}
					z = 2 * holeN
					if rules[numL].zSet {
						z += rules[numL].z - 14
					}
					push(&entry{id: tid, kind: elem, x: x1, y: y1, z: z, zSet: true, detail: v(strconv.Itoa(numWall)), dir: v(strconv.Itoa(d)), level: level, lvlSet: true})
					tid++
				}
				dir = v(strconv.Itoa(d))
			}
			// other height elements
			skyTile := false
			for {
				m := reHeight.FindStringSubmatch(tile)
				if m == nil {
					break
				}
				tile = tile[len(m[0]):]
				elem, elemSet = m[1], true
				if strings.HasPrefix(elem, "k") {
					skyTile = elem != "k+"
				}
				if strings.HasPrefix(elem, "E") || strings.HasPrefix(elem, "L") || elem == "xL" || (len(elem) == 2 && elem[0] == 'k' && elem[1] >= 'A' && elem[1] <= 'Z') {
					if mo := reOrient.FindStringSubmatch(tile); mo != nil {
						tile = tile[1:]
						dir = v(strconv.Itoa(int(mo[1][0]) - 97))
					} else if elem == "xL" {
						p.error("Direction missing for element %1", elem)
						dir = v("0")
					}
				}
				switch {
				case regexp.MustCompile(`^[kz]?(\d)`).MatchString(elem):
					dd := regexp.MustCompile(`^[kz]?(\d)`).FindStringSubmatch(elem)[1]
					z += 2 * int(dd[0]-'0')
				case regexp.MustCompile(`^[kz]?\+`).MatchString(elem):
					z++
				case elem == "E":
					numE, numESet = 0, true
					xE, yE := 0, 0
					if len(posE) > 0 {
						xE, yE = rules[posE[len(posE)-1]].x, rules[posE[len(posE)-1]].y
					}
					if xE != x1 || yE != y1 {
						posE = nil
					}
					posE = append(posE, len(rules))
					z++
				case strings.HasPrefix(elem, "L") || strings.HasPrefix(elem, "xL"):
					xL, yL := 0, 0
					if len(posL) > 0 {
						xL, yL = rules[posL[len(posL)-1]].x, rules[posL[len(posL)-1]].y
					}
					if xL != x1 || yL != y1 {
						posL = nil
					}
					posL = append(posL, len(rules))
					z += 14
				}
				if regexp.MustCompile(`^[+\dL]`).MatchString(elem) {
					dir = u
				}
				push(&entry{id: tid, kind: elem, x: x1, y: y1, z: z, zSet: true, detail: detail, dir: dir, level: level, lvlSet: true})
				tid++
			}
			if tile == "" && !(elemSet && regexp.MustCompile(`[=^]|x[lms]`).MatchString(elem)) {
				planepos = append(planepos, &planePos{x1, y1, z, level})
			}
			if skyTile && !strings.HasPrefix(tile, "k") {
				if tile != "" {
					p.error("%1 must not follow a skytrax tile", tile)
				}
			}
			// tile special cases
			if m := reSwitch.FindStringSubmatch(tile); m != nil {
				tile = m[1] + tile[len(m[0]):]
				detail = v(m[2])
			} else if loc := reHelix.FindStringSubmatchIndex(tile); loc != nil {
				n := tile[loc[2]:loc[3]]
				tile = tile[:loc[0]] + "xH" + tile[loc[1]:]
				if perl.True(n) {
					detail = v(n)
				} else {
					detail = v("2")
				}
				if perl.Num(detail.S) < 2 {
					p.error("Helix must have at least 2 elements")
				}
			} else if loc := reSpaceTube.FindStringSubmatchIndex(tile); loc != nil {
				detail = v(tile[loc[2]:loc[3]])
				tile = tile[:loc[0]] + "yV" + tile[loc[1]:]
			} else if loc := reBridge.FindStringSubmatchIndex(tile); loc != nil {
				n := tile[loc[2]:loc[3]]
				c := tile[loc[4]:loc[5]]
				tile = tile[:loc[0]] + "xB" + c + tile[loc[1]:]
				if perl.True(n) {
					detail = v(n)
				} else {
					detail = v("4")
				}
				if perl.Int(detail.S)%2 != 0 {
					p.error("Even number of elements expected, not %1", detail)
				}
				items = append(items, "xb"+c)
			} else if loc := reLift.FindStringSubmatchIndex(tile); loc != nil {
				d1 := tile[loc[2]:loc[3]]
				c := tile[loc[4]:loc[5]]
				tile = tile[:loc[0]] + "xF" + c + tile[loc[1]:]
				opp := string("defabc"[c[0]-'a'])
				last1, last2 := d1, ""
				if perl.True(d1) {
					mm := reLiftDetail.FindStringSubmatch(d1)
					last1, last2 = mm[1], mm[2]
				} else {
					last1 = d1
				}
				n := "4"
				if perl.True(last1) {
					n = last1
				}
				if perl.True(d1) {
					detail = v(n + last2)
				} else {
					detail = v(n + opp)
				}
				dir = v(opp)
			} else if m := reTrampoline.FindStringSubmatch(tile); m != nil {
				tile = "R" + tile[len(m[0]):]
				ds := ""
				for _, c := range m[1] {
					ds += strconv.Itoa(int(c) - 97)
				}
				detail = v(ds)
			} else if loc := reMixer.FindStringSubmatchIndex(tile); loc != nil {
				s1 := tile[loc[2]:loc[3]]
				c2 := tile[loc[4]:loc[5]]
				c3 := tile[loc[6]:loc[7]]
				tile = tile[:loc[0]] + s1 + c3 + tile[loc[1]:]
				dt := int(c2[0]) - 97
				dr := int(c3[0]) - 97
				detail = v(strconv.Itoa(dt))
				dir = v(strconv.Itoa(dr))
				not := 0
				if dr+dt == 0 {
					not = 1
				}
				if (s1 == "xM" && not%2 != 0) || (s1 == "xN" && (dr+dt)%2 != 0) {
					p.error("For the mixer %1 with orientation %2 the direction %3 of the outgoing ball is not possible", s1, c2, c3)
				}
			} else if loc := reReleaser.FindStringSubmatchIndex(tile); loc != nil {
				c1 := tile[loc[2]:loc[3]]
				c2 := tile[loc[4]:loc[5]]
				tile = tile[:loc[0]] + "yR" + c2 + tile[loc[1]:]
				dt := int(c1[0]) - 97
				dr := int(c2[0]) - 97
				detail = v(strconv.Itoa(dt))
				dir = v(strconv.Itoa(dr))
				if perl.Mod(dt-dr, 6) > 3 {
					p.error("For the releaser with orientation %1 the direction %2 of the outgoing ball is not possible", c1, c2)
				}
			} else if strings.HasPrefix(tile, "O") {
				if z != 0 {
					p.error("Tile 'O' needs no height data")
				}
			}
			// tile symbol and orientation
			rest := tile
			tileName := ""
			if m := reNamedTile.FindStringSubmatch(rest); m != nil {
				rest = rest[len(m[0]):]
				name := m[1]
				found := ""
				for _, e := range catalog.Elements {
					if e.Name == name {
						found = e.Sym
						break
					}
				}
				if found != "" {
					tile = found
				} else {
					tile = "|" + name + "|"
				}
			} else if m := reTileSym.FindStringSubmatch(rest); m != nil {
				rest = rest[len(m[0]):]
				tile = m[1]
			}
			if m := reOrient.FindStringSubmatch(rest); m != nil {
				rest = rest[1:]
				dir = v(strconv.Itoa(int(m[1][0]) - 97))
				if len(rest) == 1 {
					p.error("1 Excessive char '%1'", rest)
				} else if len(rest) > 1 {
					p.error("%1 Excessive chars '%2'", len(rest), rest)
				}
			} else if perl.True(rest) {
				p.error("Wrong orientation char '%1'", rest)
			} else {
				dir = u
			}
			if name, ok := catalog.Name(tile); ok {
				tileName = name
				if reNotTile.MatchString(tile) && !reWallSym.MatchString(tile) {
					p.error("%1 '%2' is not a tile", tileName, tile)
				}
				if !dir.Def && !strings.ContainsAny(tile, "OR^=") {
					p.error("Missing tile orientation for '%1'", tile)
				}
				if dir.Def && tile == "O" {
					p.error("Tile '%1' needs no orientation", tile)
				}
			} else if perl.True(tile) {
				if !strings.HasPrefix(tile, "|") {
					p.error("Wrong tile char '%1'", tile)
				}
			}
			if !perl.True(dir.S) {
				dir = v("0")
			}
			fe := &entry{id: tid, kind: tile, x: x1, y: y1, z: z, zSet: true, detail: detail, dir: dir, level: level, lvlSet: true}
			tid++
			dirN := perl.Int(dir.S)
			items = p.checkMarbles(tile, dirN, detail, items)
			for _, it := range items {
				if !reMarbleItem.MatchString(it) {
					continue
				}
				m := reMarbleParse.FindStringSubmatch(it)
				if m == nil {
					continue
				}
				count, color, dc := m[1], m[2], m[3]
				if !reDirChar.MatchString(dc) {
					color, dc = dc, color
				}
				n := 1
				if perl.True(count) {
					n, _ = strconv.Atoi(count)
				}
				for k := 0; k < n; k++ {
					fe.items = append(fe.items, &item{marble: true, mdir: int(dc[0]) - 97, color: color})
				}
			}
			if len(items) > 0 && strings.ContainsAny(tile, "=^") {
				p.error("Unexpected data for %1: %2", tileName, strings.Join(items, " "))
				continue
			}
			rails := map[int]int{}
			railOrder := 0
			detailVar := detail
			for idx := range items {
				it := items[idx]
				if reMarbleItem.MatchString(it) {
					continue
				}
				m := reRailSym.FindStringSubmatch(it)
				if m == nil {
					p.error("Wrong rail data '%1'", it)
					continue
				}
				it = it[len(m[0]):]
				r := m[1]
				wDetail := u
				_, known := catalog.Name(r)
				if !reRailKnown.MatchString(r) || !known {
					p.error("Wrong rail char '%1'", r)
				} else if md := reRailDir.FindStringSubmatch(it); md != nil {
					it = it[len(md[0]):]
					dc := md[2]
					if r == "xt" {
						if mo := regexp.MustCompile(`(?i)^([a-f])`).FindStringSubmatch(it); mo == nil {
							p.error("Flextube needs two directions")
							wDetail = v("0")
						} else {
							it = it[1:]
							detailVar = v(mo[1])
							dc, detailVar = detailVar.S, v(dc)
							wDetail = v(strconv.Itoa(int(strings.ToLower(detailVar.S)[0]) - 97))
						}
					}
					if r == "xb" {
						wDetail = detailVar
					}
					d := int(strings.ToLower(dc)[0]) - 97
					x2, y2, _ := p.railXY(r, x1, y1, d, wDetail)
					if n, ok := rails[d]; ok {
						levels := 1
						switch tile {
						case "xM", "xN", "yH", "yT":
							levels = 2
						}
						if n >= levels {
							p.error("Rail %1%2: another rail in same direction already seen", r, string(rune(97+d)))
						}
					}
					ri := &item{x2: x2, y2: y2, sym: r, dir: v(strconv.Itoa(d)), detail: wDetail}
					if perl.True(tile) {
						fe.items = append(fe.items, ri)
					} else {
						rules[len(rules)-1].items = append(rules[len(rules)-1].items, ri)
					}
					if !perl.True(detailVar.S) {
						if _, ok := rails[d]; !ok {
							railOrder++
						}
						rails[d]++
					}
				} else if mc := reAnyChar.FindStringSubmatch(it); mc != nil {
					it = it[len(mc[0]):]
					p.error("Wrong rail direction '%1'", mc[1])
				} else if !perl.True(it) {
					p.error("Missing rail direction for '%1'", r)
				}
				if perl.True(it) && !strings.HasPrefix(it, "k") {
					if len(it) == 1 {
						p.error("1 Excessive char '%1'", it)
					} else if len(it) > 1 {
						p.error("%1 Excessive chars '%2'", len(it), it)
					}
				}
			}
			n := len(rails)
			nmax := 0
			if !perl.True(tile) {
				tile = elem
			}
			if c, ok := catalog.Conn0[tile]; ok {
				nmax = len(c)
			}
			if c, ok := catalog.Conn1[tile]; ok && len(c) > 0 {
				nmax += len(c[0].Dirs)
			}
			if n > nmax && !strings.HasPrefix(tile, "|") {
				p.error("%1 rail data seen, %2 is maximum for tile %3", n, nmax, tile)
			}
			_ = commentSet
			push(fe)
		}
	}
	if perl.True(comment) {
		push(&entry{kind: "comment", text: comment})
	}
	rules = append([]*entry{{kind: "name", text: runName, textU: !runNameSet}}, rules...)
	p.levelHeight(rules, planenum, planepos)
	p.line = 0
	return rules
}

// firstLineIsName mimics gravi's `$content =~ /^$_/` test for an unnamed first line.
func firstLineIsName(content, line string) bool {
	re, err := regexp.Compile("^" + line)
	if err != nil {
		return strings.HasPrefix(content, line)
	}
	return re.MatchString(content)
}

// findBalconyDir is gravi's find_balcony_dir.
func findBalconyDir(x1, y1, o, x2, y2 int) int {
	switch o {
	case 0, 3:
		if x1 < x2 {
			return 4
		}
		return 1
	case 1, 4:
		if 2*(y1-y2) < x2-x1 {
			return 5
		}
		return 2
	case 2, 5:
		if 2*(y2-y1) > x2-x1 {
			return 0
		}
		return 3
	}
	return 0
}

// railXY computes a rail end point (gravi's rail_xy).
func (p *parser) railXY(r string, x1, y1, dir int, detail Val) (int, int, bool) {
	if dir < 0 || dir > 5 {
		return 0, 0, false
	}
	length := catalog.Rails[r].Length
	if r == "xb" {
		length = int(perl.Num(detail.S)/2 + 1)
	}
	x2, y2 := hexgrid.ToPosition(x1, y1, dir, length)
	if r == "xt" || r == "c" || r == "d" {
		d := dir + 1
		if r == "xt" {
			d = perl.Int(detail.S)
		} else if r == "c" {
			d = dir - 1
		}
		x2, y2 = hexgrid.ToPosition(x2, y2, d, 1)
	}
	if x2 < 0 || y2 < 0 {
		p.error("Position (%1,%2) is outside of board", x2, y2)
	}
	return x2, y2, true
}
