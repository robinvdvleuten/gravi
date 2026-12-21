package notation

import (
	"os"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/internal/perl"
)

// Tile is a placed element: a tile, height tile, pillar, balcony or level.
type Tile struct {
	ID     int
	Elem   string
	X, Y   int
	Z      int // height in half large-tile units (small tile = 1, large tile = 2)
	Detail Val // element specific detail (switch state, helix parts, ...)
	Orient Val // orientation 0..5 (a..f); undefined for height tiles
	Level  int
}

// Rail connects two tiles. To is undefined for a finish line.
type Rail struct {
	From   int
	To     Val
	Elem   string
	Dir    int
	Detail Val
}

// Marble is a marble placed on a tile at start.
type Marble struct {
	Tile  int
	Dir   int
	Color string
}

// Exclude marks a base plate position that is not used.
type Exclude struct{ X, Y int }

// Comment is a comment attached to a tile id (0 = before the first tile).
type Comment struct {
	Tile int
	Text string
}

// Run is a parsed and checked marble run.
type Run struct {
	Name, Date, Author, Source string
	Tiles                      []Tile
	Rails                      []Rail
	Marbles                    []Marble
	Excludes                   []Exclude
	Comments                   []Comment
	SizeX, SizeY, Layers       int // farthest tile and highest level; see Plates for the board
}

// Positions on one base plate.
const (
	PlateCols = 6
	PlateRows = 5
)

// Plates returns how many base plates the board is wide and high. The board
// always ends at the edge of a plate, not at the farthest tile.
func (r *Run) Plates() (x, y int) {
	return (r.SizeX + PlateCols - 1) / PlateCols, (r.SizeY + PlateRows - 1) / PlateRows
}

// Board returns the columns and rows of positions on all base plates.
func (r *Run) Board() (cols, rows int) {
	x, y := r.Plates()
	return x * PlateCols, y * PlateRows
}

// OnBoard tells which halves of position (x, y) lie on a base plate. The edge
// between two plates runs through the last position of the even columns: the
// plate above has its upper half and the plate below its lower half.
func (r *Run) OnBoard(x, y int) (upper, lower bool) {
	bx, by := r.Plates()
	plate := func(px, py int) bool {
		if px < 1 || py < 1 || px > bx || py > by {
			return false
		}
		for _, e := range r.Excludes {
			if e.X == px && e.Y == py {
				return false
			}
		}
		return true
	}
	px, py := (x+PlateCols-1)/PlateCols, (y+PlateRows-1)/PlateRows
	upper = plate(px, py)
	if x%2 == 0 && y%PlateRows == 0 {
		return upper, plate(px, py+1)
	}
	return upper, upper
}

// Result is the outcome of parsing a run.
type Result struct {
	Run         *Run     // nil when no valid data was found
	Diagnostics []string // errors and warnings in gravi's wording and order
	Info        []string // informational messages
	Errors      int      // number of errors
	Died        string   // set when gravi would have aborted
}

// ParseFile reads and parses a run file.
func ParseFile(name string) (*Result, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return Parse(string(b), name), nil
}

// Parse parses run notation; fname is used in messages like gravi does.
func Parse(content, fname string) (res *Result) {
	p := &parser{fname: fname}
	res = &Result{}
	defer func() {
		if r := recover(); r != nil {
			d, ok := r.(dieError)
			if !ok {
				panic(r)
			}
			res.Died = d.msg
			res.Diagnostics = p.out
			res.Errors = p.warn
		}
	}()
	if len(content) > 100000 {
		p.error("File size too large, exiting")
	}
	rules := p.parseRun(content)
	run := p.storeRun(rules)
	res.Run = run
	res.Diagnostics = p.out
	res.Info = p.stdout
	res.Errors = p.warn
	return res
}

// storeRun turns the checked rules into a Run (gravi's store_run).
func (p *parser) storeRun(data []*entry) *Run {
	p.verifyRailEndpoints(data)
	p.line = 0
	if p.warn > 0 {
		if p.warn == 1 {
			p.error("1 Error) found in input!")
		} else {
			p.error("%1 Errors found in input!", p.warn)
		}
		p.warn--
	}
	var run *Run
	hdr := map[string]string{}
	hdrSet := false
	level := 0
	comment, commentSet := "", false
	lastID := 0
	type pending struct {
		line int
		from *entry
		r    *item
	}
	var rails []pending
	for _, d := range data {
		switch d.kind {
		case "line":
			p.line = d.num
			continue
		case "name", "date", "author", "source":
			if !d.textU {
				hdr[d.kind] = strings.TrimLeft(d.text, " \t\n\r\f")
				hdrSet = true
			}
			level = 0
			run = nil
			continue
		case "comment":
			comment = strings.TrimLeft(d.text, " \t\n\r\f")
			commentSet = true
			continue
		}
		if hdrSet {
			run = &Run{Name: hdr["name"], Date: hdr["date"], Author: hdr["author"], Source: hdr["source"]}
			hdr = map[string]string{}
			hdrSet = false
		}
		if d.kind == "level" {
			level = d.num
			continue
		}
		_ = level
		if d.kind == "exclude" {
			if run != nil {
				run.Excludes = append(run.Excludes, Exclude{d.x, d.y})
			}
			continue
		}
		if run != nil && d.kind != "" {
			run.Tiles = append(run.Tiles, Tile{ID: d.id, Elem: d.kind, X: d.x, Y: d.y, Z: d.z, Detail: d.detail, Orient: d.dir, Level: d.level})
		}
		if noRailConnection(d.kind) && !commentSet {
			continue
		}
		if commentSet && run != nil {
			id := 0
			if lastID != 0 {
				id = d.id
			}
			run.Comments = append(run.Comments, Comment{id, comment})
		}
		lastID = d.id
		comment, commentSet = "", false
		if noRailConnection(d.kind) {
			continue
		}
		for _, it := range d.items {
			if it.marble {
				if run != nil {
					run.Marbles = append(run.Marbles, Marble{Tile: d.id, Dir: it.mdir, Color: it.color})
				}
			} else {
				rails = append(rails, pending{p.line, d, it})
			}
		}
	}
	for _, pr := range rails {
		p.line = pr.line
		r := pr.r
		if run == nil {
			break
		}
		target := r.target
		if perl.True(target.S) || r.sym == "e" {
			dup := false
			if target.Def {
				for _, ex := range run.Rails {
					if ex.From == perl.Int(target.S) && ex.To.Def && ex.To.S == strconv.Itoa(pr.from.id) {
						dup = true
					}
				}
			}
			if dup {
				name, _ := catalog.Name(r.sym)
				p.error("%1 already registered from %2 to %3", name, p.num2pos(r.x2, r.y2), p.num2pos(pr.from.x, pr.from.y))
			} else {
				run.Rails = append(run.Rails, Rail{From: pr.from.id, To: target, Elem: r.sym, Dir: perl.Int(r.dir.S), Detail: r.detail})
			}
		}
	}
	if commentSet && run != nil {
		run.Comments = append(run.Comments, Comment{lastID, comment})
	}
	if run == nil {
		p.error("No valid data found")
		return nil
	}
	for _, t := range run.Tiles {
		if t.X > run.SizeX {
			run.SizeX = t.X
		}
		if t.Y > run.SizeY {
			run.SizeY = t.Y
		}
		if t.Level > run.Layers {
			run.Layers = t.Level
		}
	}
	return run
}

// IsHeight reports whether sym is a height element (height tile, pillar, ...).
func IsHeight(sym string) bool {
	switch sym {
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "+", "L", "xL", "E", "B", "k+", "k2", "z+", "z1", "z2":
		return true
	}
	return false
}

// HeightOf returns how many height units a height element adds.
func HeightOf(sym string) float64 {
	switch sym {
	case "+", "k+", "z+", "E":
		return 1
	case "L", "xL":
		return 14
	case "B":
		return 1
	}
	if len(sym) == 1 && sym[0] >= '1' && sym[0] <= '9' {
		return 2 * float64(sym[0]-'0')
	}
	if len(sym) == 2 && (sym[0] == 'k' || sym[0] == 'z') && sym[1] >= '1' && sym[1] <= '9' {
		return 2 * float64(sym[1]-'0')
	}
	return 2
}
