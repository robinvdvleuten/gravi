// Package dump prints parse results in the canonical form used to compare
// this Go port with the Perl original (see testdata/ and tools/ref/).
package dump

import (
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/notation"
)

var reIntText = regexp.MustCompile(`^\s*[+-]?\d+\s*$`)

// affinity prints a value the way SQLite returns it from an INTEGER column.
func affinity(v notation.Val) string {
	if !v.Def {
		return "-"
	}
	if reIntText.MatchString(v.S) {
		n, err := strconv.Atoi(strings.TrimSpace(v.S))
		if err == nil {
			return strconv.Itoa(n)
		}
	}
	return v.S
}

// Run prints a run in the same canonical form as the reference dumper
// used to compare this Go port with the Perl original.
func Run(w io.Writer, res *notation.Result) {
	for _, d := range res.Diagnostics {
		if res.Died != "" && d == res.Died {
			continue
		}
		fmt.Fprintf(w, "W: %s\n", d)
	}
	if res.Died != "" {
		fmt.Fprintf(w, "DIE: %s\n", res.Died)
	}
	if r := res.Run; r != nil {
		marbles := "-"
		if len(r.Marbles) > 0 {
			marbles = strconv.Itoa(len(r.Marbles))
		}
		fmt.Fprintf(w, "RUN 1 %s %d %d %d %s\n", r.Name, r.SizeX, r.SizeY, r.Layers, marbles)
		for _, t := range r.Tiles {
			fmt.Fprintf(w, "T %d %s %d %d %d %s %s %d\n", t.ID, t.Elem, t.X, t.Y, t.Z, affinity(t.Detail), affinity(t.Orient), t.Level)
		}
		for _, rl := range r.Rails {
			fmt.Fprintf(w, "R %d %s %s %d %s\n", rl.From, affinity(rl.To), rl.Elem, rl.Dir, affinity(rl.Detail))
		}
		for _, m := range r.Marbles {
			fmt.Fprintf(w, "M %d %d %s\n", m.Tile, m.Dir, m.Color)
		}
		for _, x := range r.Excludes {
			fmt.Fprintf(w, "X %d %d\n", x.X, x.Y)
		}
	}
	fmt.Fprintf(w, "ERRORS %d\n", res.Errors)
}
