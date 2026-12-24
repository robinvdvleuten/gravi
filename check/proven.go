package check

import (
	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/sim"
)

// combo is a marble passing from one tile to the next: the symbols of both
// tiles and how it gets there.
type combo struct{ from, how, to string }

var howName = map[string]string{
	"beside": "straight into",
	"falls":  "falling into",
	"down":   "down a rail into",
	"level":  "over a level rail into",
	"up":     "up a rail into",
}

// combos calls f for each step from tile to tile on a marble's path.
func combos(p []sim.Point, f func(c combo, at sim.Point)) {
	if len(p) == 0 {
		return
	}
	prev, rail := p[0], false
	for _, q := range p[1:] {
		if _, ok := catalog.Rails[q.Sym]; ok {
			rail = true
			continue
		}
		same := q.X == prev.X && q.Y == prev.Y
		if same && q.Sym == prev.Sym { // it stops here
			continue
		}
		how := "beside"
		switch {
		case same:
			how = "falls"
		case rail && q.Z < prev.Z:
			how = "down"
		case rail && q.Z == prev.Z:
			how = "level"
		case rail:
			how = "up"
		}
		f(combo{prev.Sym, how, q.Sym}, q)
		prev, rail = q, false
	}
}

// unproven finds combinations of two tiles that neither Ravensburger's booklet
// plans nor the test runs in testdata/built use. Many of them work, but nobody
// has shown it: a switch next to a catcher was one, and it stopped the marble
// (De Grote Tocht).
func (c *checker) unproven(s *sim.Sim) {
	type spot struct {
		combo
		x, y int
	}
	seen := map[spot]bool{}
	for _, p := range s.Paths {
		combos(p, func(k combo, at sim.Point) {
			sp := spot{k, at.X, at.Y}
			if proven[k] || seen[sp] {
				return
			}
			seen[sp] = true
			c.add(Hint, "unproven", at.X, at.Y, "%s %s %s at %s: not in the booklet plans of Ravensburger and not tested yet; try this spot first when you build",
				catalog.Label(k.from), howName[k.how], catalog.Label(k.to), c.pos(at.X, at.Y))
		})
	}
}

// proven holds the combinations in Ravensburger's construction plan booklets
// (testdata/runs/t_*_*) and in the test runs that were built
// (testdata/built); TestProven prints the list when it is out of date.
var proven = map[combo]bool{
	{"A", "beside", "C"}: true,
	{"A", "beside", "D"}: true,
	{"A", "down", "C"}:   true,
	{"A", "down", "D"}:   true,
	{"A", "down", "M"}:   true,
	{"A", "down", "S"}:   true,
	{"A", "down", "X"}:   true,
	{"A", "level", "D"}:  true,
	{"C", "beside", "C"}: true,
	{"C", "beside", "D"}: true,
	{"C", "beside", "M"}: true,
	{"C", "beside", "S"}: true,
	{"C", "beside", "V"}: true,
	{"C", "beside", "W"}: true,
	{"C", "beside", "X"}: true,
	{"C", "beside", "Y"}: true,
	{"C", "beside", "Z"}: true,
	{"C", "down", "C"}:   true,
	{"C", "down", "D"}:   true,
	{"C", "down", "M"}:   true,
	{"C", "down", "S"}:   true,
	{"C", "down", "V"}:   true,
	{"C", "down", "W"}:   true,
	{"C", "down", "X"}:   true,
	{"C", "down", "Y"}:   true,
	{"C", "down", "Z"}:   true,
	{"C", "level", "C"}:  true,
	{"C", "level", "W"}:  true,
	{"C", "level", "X"}:  true,
	{"C", "level", "Z"}:  true,
	{"C", "up", "C"}:     true,
	{"D", "falls", "G"}:  true,
	{"D", "falls", "P"}:  true,
	{"G", "beside", "C"}: true,
	{"G", "down", "C"}:   true,
	{"G", "down", "S"}:   true,
	{"G", "down", "W"}:   true,
	{"G", "down", "X"}:   true,
	{"G", "level", "M"}:  true,
	{"M", "up", "C"}:     true,
	{"P", "down", "C"}:   true,
	{"P", "down", "X"}:   true,
	{"P", "down", "Y"}:   true,
	{"S", "beside", "C"}: true,
	{"S", "beside", "M"}: true,
	{"S", "beside", "W"}: true,
	{"S", "beside", "X"}: true,
	{"S", "beside", "Z"}: true,
	{"S", "down", "C"}:   true,
	{"S", "level", "C"}:  true,
	{"S", "up", "C"}:     true,
	{"V", "falls", "G"}:  true,
	{"W", "beside", "C"}: true,
	{"W", "beside", "Z"}: true,
	{"W", "down", "S"}:   true,
	{"X", "beside", "C"}: true,
	{"X", "beside", "V"}: true,
	{"X", "beside", "W"}: true,
	{"X", "beside", "X"}: true,
	{"X", "beside", "Z"}: true,
	{"X", "down", "C"}:   true,
	{"X", "down", "Z"}:   true,
	{"X", "level", "C"}:  true,
	{"X", "level", "Z"}:  true,
	{"Y", "beside", "C"}: true,
	{"Y", "beside", "V"}: true,
}
