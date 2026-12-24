package check

import (
	"fmt"
	"maps"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// The proven combinations are exactly those in the booklet runs and in the
// runs in testdata/built. There, the marbles from cannons do not count: they
// flew out.
func TestProven(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/t_*_*")
	if len(files) == 0 {
		t.Fatal("no booklet runs")
	}
	built, _ := filepath.Glob("../testdata/built/*.txt")
	files = append(files, built...)
	want := map[combo]bool{}
	for _, f := range files {
		res, err := notation.ParseFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := sim.New(res.Run)
		s.Run()
		for _, p := range s.Paths {
			if len(p) > 0 && p[0].Sym == "M" && strings.Contains(f, "built") {
				continue
			}
			combos(p, func(c combo, _ sim.Point) { want[c] = true })
		}
	}
	if maps.Equal(want, proven) {
		return
	}
	var lines []string
	for c := range want {
		lines = append(lines, fmt.Sprintf("\t{%q, %q, %q}: true,", c.from, c.how, c.to))
	}
	sort.Strings(lines)
	t.Errorf("proven should be:\n%s", strings.Join(lines, "\n"))
}
