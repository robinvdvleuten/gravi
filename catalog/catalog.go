// Package catalog holds the GraviTrax element, set, tile rule and rail tables.
//
// The tables are generated from gravi's Game::MarbleRun by Wolfgang Friebel
// (https://github.com/wofr06/marblerun) and keep its order and semantics.
package catalog

// Val is a Perl-like scalar: a string that may be undefined.
type Val struct {
	S   string
	Def bool
}

// V returns a defined value.
func V(s string) Val { return Val{S: s, Def: true} }

// U is the undefined value.
var U = Val{}

// Element is an element symbol with its English name.
type Element struct {
	Sym  string
	Name string
}

// Count is a number of elements of one symbol.
type Count struct {
	Sym string
	N   int
}

// Set is a GraviTrax construction set.
type Set struct {
	ID       int
	Name     string
	Contents []Count
}

// Rule is a tile rule: symbol, direction in, direction out, z in, z out,
// condition, result and speed, as in gravi's features() table.
type Rule [8]Val

// Field accessors for readability.
func (r Rule) Sym() Val    { return r[0] }
func (r Rule) DirIn() Val  { return r[1] }
func (r Rule) DirOut() Val { return r[2] }
func (r Rule) ZIn() Val    { return r[3] }
func (r Rule) ZOut() Val   { return r[4] }
func (r Rule) Cond() Val   { return r[5] }
func (r Rule) Result() Val { return r[6] }

// RailSpec describes a rail: integer length, z range and special property.
type RailSpec struct {
	Sym     string
	Length  int
	ZMin    int
	ZMax    int
	Special string
}

// Conn1Entry lists rail directions available at a z offset (a Perl expression key).
type Conn1Entry struct {
	Z    string
	Dirs []string
}

var elemName map[string]string

func init() {
	elemName = make(map[string]string, len(Elements))
	for _, e := range Elements {
		elemName[e.Sym] = e.Name
	}
}

// Name returns the English element name and whether the symbol is known.
func Name(sym string) (string, bool) {
	n, ok := elemName[sym]
	return n, ok
}

// Label returns the English element name, or the symbol itself when it is
// not known.
func Label(sym string) string {
	if n, ok := elemName[sym]; ok {
		return n
	}
	return sym
}

// SetByName returns the set with the given (English) name.
func SetByName(name string) (Set, bool) {
	for _, s := range Sets {
		if s.Name == name {
			return s, true
		}
	}
	return Set{}, false
}

// SetByID returns the set with the given id.
func SetByID(id int) (Set, bool) {
	for _, s := range Sets {
		if s.ID == id {
			return s, true
		}
	}
	return Set{}, false
}

// DirChr are the arrows for directions a..f.
var DirChr = []string{"↑", "↗", "↘", "↓", "↙", "↖"}

// Colors maps marble color letters to English names.
var Colors = map[string]string{"R": "red", "G": "green", "B": "blue", "S": "silver", "A": "gold"}

// SRGB maps marble color letters to SVG colors.
var SRGB = map[string]string{"S": "#d5d5d5", "R": "#d54545", "G": "#45d545", "B": "#45d5d5", "A": "#ffd700"}

// RBall is the marble radius as fraction of a tile. It is a variable on
// purpose: Go evaluates constant expressions exactly, Perl in float64, and
// expressions like 3*RBall must give the same result as in gravi.
var RBall = 0.1

// TwoBy3 is the fraction of a tile used for the green hexagon (a variable
// for the same reason as RBall).
var TwoBy3 = 2.0 / 3.0

// Time0 is the initial time to move a marble across one tile.
const Time0 = 10
