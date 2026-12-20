// Package notation parses and checks marble runs written in gravi's notation.
//
// It is a port of Game::MarbleRun::Store by Wolfgang Friebel
// (https://github.com/wofr06/marblerun, GPL-3.0). Error and warning messages,
// the order in which they appear, and the resulting tiles, rails and marbles
// are kept identical to gravi so that both can be compared line by line.
package notation

import (
	"regexp"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
)

// Val is a Perl-like scalar that may be undefined.
type Val = catalog.Val

var (
	v = catalog.V
	u = catalog.U
)

// entry mirrors one element of gravi's intermediate "rules" array:
// [id, kind, x, y, z, detail, dir, level, items...]. Header entries have id 0.
type entry struct {
	id     int
	kind   string
	x, y   int
	z      int
	zSet   bool
	detail Val
	dir    Val
	level  int
	lvlSet bool
	// header data
	text  string
	textU bool // text undefined
	num   int  // line number for "line", level number for "level"
	items []*item
}

// item is a rail or a marble attached to a tile entry.
type item struct {
	marble bool
	// rail: [x2, y2, sym, dir, detail, target, x1, y1]
	x2, y2   int
	sym      string
	dir      Val
	detail   Val
	target   Val
	wx1, wy1 int
	isWall   bool
	// marble: ['o', dir, color]
	mdir  int
	color string
}

// perlSplit splits like Perl's split with a regexp: trailing empty fields are removed.
func perlSplit(s string, re *regexp.Regexp) []string {
	if s == "" {
		return nil
	}
	parts := re.Split(s, -1)
	for len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

var (
	reNL   = regexp.MustCompile(`\r?\n`)
	reSemi = regexp.MustCompile(`;`)
)

// fields splits on whitespace like Perl's bare split.
func fields(s string) []string { return strings.Fields(s) }
