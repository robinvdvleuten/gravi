// Package instructions writes step by step building instructions for a run.
//
// It is a port of the text part of display_run and initial_actions from
// Game::MarbleRun by Wolfgang Friebel (https://github.com/wofr06/marblerun,
// GPL-3.0); wording and order match gravi.
package instructions

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/notation"
)

// Options control the output.
type Options struct {
	Relative bool // coordinates relative to base plates (default for large runs)
	Verbose  bool // also print comments attached to tiles
	Draw     Drawer
}

// Drawer receives the drawing calls gravi makes while it writes the
// instructions, in the same order. The calls for the parts of a text line
// come before that line is written.
type Drawer interface {
	Board(by, bx int, excl []notation.Exclude, name string)
	Tile(sym string, x, y, z int, orient, detail catalog.Val)
	// Rail draws from (x1,y1), the end tile, to (x2,y2), the start tile.
	Rail(sym string, x1, y1, x2, y2, dir int, detail catalog.Val)
	// LevelDone is called after each level but the last, and with -1 at the end.
	LevelDone(level int)
}

// row is a tile row as fetched by gravi (finish lines are rows too).
type row struct {
	id     int
	elem   string
	x, y   int
	z      int
	orient catalog.Val
	detail catalog.Val
	level  int
}

// railRow is gravi's rail row: element, direction, tile1, level1, tile2, level2, detail.
type railRow struct {
	elem   string
	dir    int
	t1     int
	l1     int
	t2     int
	l2     int
	detail catalog.Val
}

// DirString formats an orientation or direction like "orientation ↑ (a)".
func DirString(dir int, direction bool) string {
	s := "orientation"
	if direction {
		s = "direction"
	}
	d := perl.Mod(dir, 6)
	return fmt.Sprintf("%s %s (%c)", s, catalog.DirChr[d], rune(d+97))
}

func name(sym string) string {
	n, _ := catalog.Name(sym)
	return n
}

// Translate normalizes a run name like gravi's translate (case of known words).
func Translate(s string) string {
	words := []string{"track", "run"}
	for _, set := range catalog.Sets {
		words = append(words, set.Name)
	}
	for _, w := range words {
		re, err := regexp.Compile("(?i)" + w)
		if err != nil {
			continue
		}
		if loc := re.FindStringIndex(s); loc != nil {
			s = s[:loc[0]] + w + s[loc[1]:]
		}
	}
	return s
}

type writer struct {
	w        io.Writer
	relative bool
}

func (o *writer) num2pos(x, y int) string { return hexgrid.Num2Pos(x, y, o.relative, false) }

func (o *writer) say(s string) { fmt.Fprintln(o.w, s) }

// Write writes the building instructions of run to w.
func Write(w io.Writer, run *notation.Run, opts Options) error {
	o := &writer{w: w, relative: opts.Relative}
	bx := (run.SizeX + 5) / 6
	by := (run.SizeY + 4) / 5
	if bx == 0 || by == 0 {
		return fmt.Errorf("unknown board size")
	}
	if run.SizeX > 35 || run.SizeY > 35 {
		o.relative = true
	}
	// fetch rows like gravi: tiles ordered by x, y; finish lines appended
	var tiles []*row
	for _, t := range run.Tiles {
		tiles = append(tiles, &row{t.ID, t.Elem, t.X, t.Y, t.Z, t.Orient, t.Detail, t.Level})
	}
	sort.SliceStable(tiles, func(i, j int) bool {
		if tiles[i].x != tiles[j].x {
			return tiles[i].x < tiles[j].x
		}
		return tiles[i].y < tiles[j].y
	})
	byID := map[int]*row{}
	for _, t := range tiles {
		byID[t.id] = t
	}
	for i, r := range run.Rails {
		if r.Elem != "e" {
			continue
		}
		from := byID[r.From]
		if from == nil {
			continue
		}
		x, y := hexgrid.ToPosition(from.x, from.y, r.Dir, 1)
		tiles = append(tiles, &row{i + 1, "e", x, y, from.z, catalog.V(strconv.Itoa(r.Dir)), r.Detail, from.level})
	}
	var rails []*railRow
	for _, r := range run.Rails {
		if !r.To.Def {
			continue
		}
		t1, t2 := byID[r.From], byID[perl.Int(r.To.S)]
		if t1 == nil || t2 == nil {
			continue
		}
		rails = append(rails, &railRow{r.Elem, r.Dir, t1.id, t1.level, t2.id, t2.level, r.Detail})
	}
	comments := map[int]string{}
	for _, c := range run.Comments {
		comments[c.Tile] = c.Text
	}
	o.say(fmt.Sprintf("Instructions for %s, board size %dx%d", Translate(run.Name), by, bx))
	if opts.Draw != nil {
		opts.Draw.Board(by, bx, run.Excludes, run.Name)
	}
	if c, ok := comments[0]; ok {
		o.say(c)
	}
	if o.relative {
		sort.SliceStable(tiles, func(i, j int) bool {
			a, b := tiles[i], tiles[j]
			keys := [][2]int{{a.level, b.level}, {(a.x + 5) / 6, (b.x + 5) / 6}, {(a.y + 4) / 5, (b.y + 4) / 5},
				{a.x, b.x}, {a.y, b.y}, {a.z, b.z}}
			for _, k := range keys {
				if k[0] != k[1] {
					return k[0] < k[1]
				}
			}
			return false
		})
	} else {
		sort.SliceStable(tiles, func(i, j int) bool {
			a, b := tiles[i], tiles[j]
			keys := [][2]int{{a.level, b.level}, {a.x, b.x}, {a.y, b.y}, {a.z, b.z}}
			for _, k := range keys {
				if k[0] != k[1] {
					return k[0] < k[1]
				}
			}
			return false
		})
	}
	pos := map[int]*row{}
	dxy := map[int][2]int{0: {0, 0}}
	dx, dy := 0, 0
	for l := 0; l <= run.Layers; l++ {
		if l > 0 {
			var tp *row
			for _, t := range tiles {
				if strings.ContainsAny(t.elem, "=^") && t.level == l {
					tp = t
					break
				}
			}
			if tp == nil {
				// gravi reports this on stderr and skips the level
				continue
			}
			mid := 2
			if tp.elem == "^" {
				mid = 3
			}
			if o.relative {
				dx = tp.x - mid
				dy = tp.y - mid
				dxy[l] = [2]int{dx, dy}
			}
			n := name(tp.elem)
			if opts.Draw != nil {
				opts.Draw.Tile(tp.elem, tp.x, tp.y, tp.z, tp.orient, tp.detail)
			}
			o.say(fmt.Sprintf("\nPlace %s %d with center at %s", strings.ToLower(n[:1])+n[1:], l, o.num2pos(tp.x, tp.y)))
		}
		for pass := 1; pass <= 2; pass++ {
			str := ""
			num := 0
			balconyPos := ""
			for i := 0; i < len(tiles); i++ {
				t := tiles[i]
				id, sym, x, y, z, detail := t.id, t.elem, t.x, t.y, t.z, t.detail
				tdir := t.orient
				pos[id] = t
				if t.level != l {
					continue
				}
				if strings.HasPrefix(sym, "L") {
					tdir = catalog.U
				}
				if strings.ContainsAny(sym, "=^") || sym == "" {
					continue
				}
				p := "At " + o.num2pos(x, y)
				if l != 0 && o.relative {
					p = fmt.Sprintf("At Level %d pos %d%d", l, y-dy, x-dx)
				}
				if balconyPos != "" || sym == "B" {
					if sym == "B" || p == balconyPos {
						balconyPos = p
					} else {
						balconyPos = ""
					}
					if balconyPos != "" && pass == 1 {
						continue
					}
				} else if pass == 2 {
					str = ""
					continue
				}
				if sym == "E" && perl.True(detail.S) && pass == 1 {
					continue
				}
				if str != "" {
					if num == 0 {
						str += ", "
					}
				} else {
					str = p + " "
				}
				if opts.Verbose {
					if c, ok := comments[id]; ok {
						o.say(c)
					}
				}
				same := func(cond func(n *row) bool) bool {
					if i+1 >= len(tiles) {
						return false
					}
					n := tiles[i+1]
					return cond(n) && n.x == x && n.y == y && n.level == l
				}
				if regexp.MustCompile(`^[+L\d]`).MatchString(sym) {
					if pass == 2 && balconyPos == "" {
						continue
					}
					if sym[0] >= '0' && sym[0] <= '9' {
						num += perl.Int(sym)
						sym = "1"
						if same(func(n *row) bool { return regexp.MustCompile(`\d`).MatchString(n.elem) }) {
							continue
						}
					} else {
						num++
						s := sym
						if same(func(n *row) bool { return n.elem == s }) {
							continue
						}
					}
					if num > 1 {
						str += fmt.Sprintf("%d x ", num)
					}
					num = 0
				}
				elem, ok := catalog.Name(sym)
				if sym == "E" && perl.True(detail.S) {
					str += "On "
				}
				if ok {
					str += elem
				}
				if perl.True(detail.S) || regexp.MustCompile(`^x[BH]|^B`).MatchString(sym) {
					str += " "
					switch {
					case sym == "xB":
						d := detail.S
						if !perl.True(d) {
							d = "4"
						}
						str += fmt.Sprintf("with %s bridge elements", d)
					case sym == "xH":
						d := detail.S
						if !perl.True(d) {
							d = "2"
						}
						str += fmt.Sprintf("with %s green parts", d)
					case sym == "xF":
						n := 2
						if m := regexp.MustCompile(`(\d+)`).FindStringSubmatch(detail.S); m != nil {
							n, _ = strconv.Atoi(m[1])
						}
						d := perl.Int(tdir.S) + 3
						if m := regexp.MustCompile(`([a-f])`).FindStringSubmatch(detail.S); m != nil {
							d = int(m[1][0]) - 97
						}
						str += fmt.Sprintf("with %d transparent parts", n) + " "
						str += "outlet in " + DirString(d, true)
					case sym == "R":
						str = regexp.MustCompile(`\s*`+regexp.QuoteMeta(elem)+`\s*`).ReplaceAllStringFunc(str, oncer())
						for range detail.S {
							str += " " + name("r") + " " + DirString(perl.Int(detail.S), false) + ", "
						}
						str += elem
					case sym == "E":
						if perl.True(detail.S) {
							str += "(" + detail.S + ")"
						}
					case sym == "B":
						dn := perl.Int(detail.S)
						var wall *railRow
						for _, r := range rails {
							if perl.True(r.detail.S) && regexp.MustCompile(`^x[sml]`).MatchString(r.elem) {
								m := perl.Int(r.detail.S) % 100
								if m == 0 {
									m = -1
								}
								if m == dn {
									wall = r
									break
								}
							}
						}
						hole := 0.0
						if wall != nil {
							for _, tt := range tiles {
								if tt.id == wall.t1 {
									hole = float64(z-(tt.z-14)) / 2
									break
								}
							}
						} else {
							hole = float64(z+14) / 2
						}
						str += fmt.Sprintf("in wall %d hole %s", dn%100, perl.FmtNum(hole))
						detail = catalog.V("")
					}
				}
				if sym == "+" {
					tdir = catalog.U
				}
				if tdir.Def {
					str += " " + DirString(perl.Int(tdir.S), false)
				}
				if opts.Draw != nil && !(sym == "E" && perl.True(detail.S)) {
					opts.Draw.Tile(sym, x, y, z, tdir, detail)
				}
				if i+1 >= len(tiles) || tiles[i+1].x != x || tiles[i+1].y != y || tiles[i+1].elem == "B" ||
					tiles[i+1].level != l || (tiles[i+1].elem == "E" && perl.True(tiles[i+1].detail.S)) {
					o.say(str)
					str = ""
					num = 0
				}
			}
			o.writeRails(rails, pos, tiles, l, pass, dx, dy, opts.Draw)
		}
		if l != run.Layers && opts.Draw != nil {
			opts.Draw.LevelDone(l)
		}
	}
	if opts.Draw != nil {
		opts.Draw.LevelDone(-1)
	}
	o.initialActions(tiles, run, dxy)
	return nil
}

func (o *writer) writeRails(rails []*railRow, pos map[int]*row, tiles []*row, l, pass, dx, dy int, d Drawer) {
	sorted := append([]*railRow(nil), rails...)
	if o.relative {
		sort.SliceStable(sorted, func(i, j int) bool {
			a, b := pos[sorted[i].t1], pos[sorted[j].t1]
			keys := [][2]int{{sorted[i].l1, sorted[j].l1}, {(a.x + 5) / 6, (b.x + 5) / 6}, {(a.y + 4) / 5, (b.y + 4) / 5}, {a.x, b.x}, {a.y, b.y}}
			for _, k := range keys {
				if k[0] != k[1] {
					return k[0] < k[1]
				}
			}
			return false
		})
	} else {
		sort.SliceStable(sorted, func(i, j int) bool {
			a, b := pos[sorted[i].t1], pos[sorted[j].t1]
			if a.x != b.x {
				return a.x < b.x
			}
			return a.y < b.y
		})
	}
	reWall := regexp.MustCompile(`x[sml]`)
	for _, r := range sorted {
		sym := r.elem
		if reWall.MatchString(sym) {
			if pass == 2 || (r.l1 > l && r.l2 > l) || r.l1 < l || r.l2 < l {
				continue
			}
		} else {
			if pass == 1 || r.l1 > l || r.l2 > l || (r.l1 < l && r.l2 < l) {
				continue
			}
		}
		x1, y1 := pos[r.t1].x, pos[r.t1].y
		x2, y2 := pos[r.t2].x, pos[r.t2].y
		if reWall.MatchString(sym) {
			n := 4
			if sym == "xs" {
				n = 2
			} else if sym == "xm" {
				n = 3
			}
			x1, y1 = hexgrid.ToPosition(x2, y2, (r.dir+3)%6, n)
		}
		if d != nil {
			d.Rail(sym, x2, y2, x1, y1, r.dir, r.detail)
		}
		pos1, pos2 := o.num2pos(x1, y1), o.num2pos(x2, y2)
		if o.relative {
			if r.l1 != 0 {
				pos1 = fmt.Sprintf("Level %d pos %d%d", l, y1-dy, x1-dx)
			}
			if r.l2 != 0 {
				pos2 = fmt.Sprintf("Level %d pos %d%d", l, y2-dy, x2-dx)
			}
		}
		n := name(sym)
		if strings.HasPrefix(sym, "x") && reWall.MatchString(sym) {
			d := perl.Int(r.detail.S)
			pillar := d / 100
			if pillar == 0 {
				pillar = 1
			}
			n = strings.Replace(n, " ", " "+strconv.Itoa(d%100)+" ", 1)
			o.say(fmt.Sprintf("From pillar %d at %s to %s %s", pillar, pos1, pos2, n))
		} else if sym != "xb" {
			var t1n, t2n string
			for _, t := range tiles {
				if t.id == r.t1 && t1n == "" {
					t1n = name(t.elem)
				}
				if t.id == r.t2 && t2n == "" {
					t2n = name(t.elem)
				}
			}
			o.say(fmt.Sprintf("From %s (%s) to %s (%s) %s %s", pos1, t1n, pos2, t2n, n, DirString(r.dir, true)))
		}
	}
}

var reInitial = regexp.MustCompile(`^[ASUMFHJKNP]$|^x[FKBASTMR]$|^y[ST]$`)

func (o *writer) initialActions(tiles []*row, run *notation.Run, dxy map[int][2]int) {
	type mb struct {
		dir   int
		color string
	}
	m := map[int][]mb{}
	for _, x := range run.Marbles {
		m[x.Tile] = append(m[x.Tile], mb{x.Dir, x.Color})
	}
	o.say("")
	for _, t := range tiles {
		if !reInitial.MatchString(t.elem) {
			continue
		}
		sym := t.elem
		if sym == "xB" && perl.Int(t.detail.S) != 2 {
			continue
		}
		p := "At " + o.num2pos(t.x, t.y)
		if t.level != 0 && o.relative {
			d := dxy[t.level]
			p = fmt.Sprintf("At Level %d pos %d%d", t.level, t.y-d[1], t.x-d[0])
		}
		p += " (" + name(sym) + ") "
		switch {
		case regexp.MustCompile(`^[AMNP]$|x[AFST]`).MatchString(sym):
			list, ok := m[t.id]
			if !ok {
				continue
			}
			count := 0
			marbles := ""
			m0 := list[0]
			for _, x := range list {
				if x == m0 {
					count++
				}
				if count > 1 {
					continue
				}
				if marbles != "" {
					marbles += ", "
				}
				c := x.color
				if !perl.True(c) {
					c = "S"
				}
				marbles += catalog.Colors[c] + " Ball"
				marbles += " " + DirString(x.dir, false)
			}
			if count > 0 {
				p += strconv.Itoa(count) + " x "
			}
			p += marbles
		case sym == "S" || sym == "U":
			if !perl.True(t.detail.S) {
				continue
			}
			p += "Switch state " + t.detail.S
		case regexp.MustCompile(`^[FHJKN]$|x[KBR]`).MatchString(sym):
			p += "prepare for start"
		case sym == "yS":
			p += "flap in " + DirString(perl.Int(t.orient.S), true)
		case sym == "xM" || sym == "xN":
			if !t.detail.Def {
				continue
			}
			p += name("o") + " should leave tile in " + DirString(perl.Int(t.detail.S), true)
		case sym == "yT":
			if !perl.True(t.detail.S) {
				continue
			}
			p += "Turntable rotor position " + t.detail.S
		}
		o.say(p)
	}
}

// oncer returns a replacement func that removes only the first match.
func oncer() func(string) string {
	done := false
	return func(m string) string {
		if done {
			return m
		}
		done = true
		return ""
	}
}
