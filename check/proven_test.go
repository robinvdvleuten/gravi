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

// The proven combinations are exactly those in the booklet runs.
func TestProven(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/t_*_*")
	if len(files) == 0 {
		t.Fatal("no booklet runs")
	}
	want := map[combo]bool{}
	for _, f := range files {
		res, err := notation.ParseFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := sim.New(res.Run)
		s.Run()
		for _, p := range s.Paths {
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
